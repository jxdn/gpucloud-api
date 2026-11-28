package tunnel

import (
	"net"
	"net/http"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/hashicorp/yamux"
)

// pipeSession returns a hub-side Session over an in-memory pipe, with an
// agent side that answers /healthz.
func pipeSession(t *testing.T) *Session {
	t.Helper()
	a, b := net.Pipe()
	cfg := yamuxConfig(orDiscard(nil))
	client, err := yamux.Client(a, cfg)
	if err != nil {
		t.Fatal(err)
	}
	server, err := yamux.Server(b, cfg)
	if err != nil {
		t.Fatal(err)
	}
	go func() {
		_ = http.Serve(server, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte("ok")) }))
	}()
	s := newSession(client)
	t.Cleanup(func() { _ = s.Close(); _ = server.Close() })
	return s
}

func waitDone(t *testing.T, s *Session) {
	t.Helper()
	select {
	case <-s.Done():
	case <-time.After(2 * time.Second):
		t.Fatal("session not closed")
	}
}

func TestRegistryPutGetTransport(t *testing.T) {
	r := NewRegistry()
	if _, ok := r.Transport("c-1"); ok {
		t.Fatal("empty registry has a transport")
	}
	s := pipeSession(t)
	var calls []string
	r.Put("c-1", s, func() { calls = append(calls, "put") })
	got, ok := r.Get("c-1")
	if !ok || got != s {
		t.Fatal("Get after Put")
	}
	tr, ok := r.Transport("c-1")
	if !ok {
		t.Fatal("no transport")
	}
	resp, err := (&http.Client{Transport: tr}).Get("http://agent/healthz")
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	if r.Len() != 1 || !slices.Equal(calls, []string{"put"}) {
		t.Fatalf("len %d, calls %v", r.Len(), calls)
	}

	// A closed but not yet removed session is not handed out.
	_ = s.Close()
	if _, ok := r.Get("c-1"); ok {
		t.Fatal("closed session returned")
	}
	if !r.Remove("c-1", s, func() { calls = append(calls, "remove") }) {
		t.Fatal("Remove of the current session")
	}
	if r.Len() != 0 || !slices.Equal(calls, []string{"put", "remove"}) {
		t.Fatalf("len %d, calls %v", r.Len(), calls)
	}
	if r.Remove("c-1", s, func() { t.Fatal("callback for a session that is gone") }) {
		t.Fatal("second Remove")
	}
}

// A duplicate connection closes the old session, and the old session's end
// doesn't remove the new one.
func TestRegistryDuplicate(t *testing.T) {
	r := NewRegistry()
	old, cur := pipeSession(t), pipeSession(t)
	r.Put("c-1", old, nil)
	r.Put("c-1", cur, nil)
	waitDone(t, old)
	if r.Remove("c-1", old, func() { t.Fatal("stale session's callback ran") }) {
		t.Fatal("stale session removed the current one")
	}
	if got, ok := r.Get("c-1"); !ok || got != cur {
		t.Fatal("current session lost")
	}
	r.Put("c-1", cur, nil) // putting the same session again doesn't close it
	if cur.Closed() {
		t.Fatal("re-put closed the session")
	}
}

func TestRegistryClose(t *testing.T) {
	r := NewRegistry()
	a, b := pipeSession(t), pipeSession(t)
	r.Put("c-a", a, nil)
	r.Put("c-b", b, nil)
	r.Close("c-a")
	r.Close("c-missing")
	waitDone(t, a)
	if b.Closed() {
		t.Fatal("Close closed another cluster's session")
	}
	r.CloseAll()
	waitDone(t, b)
	if r.Len() != 2 {
		t.Fatal("Close and CloseAll leave removal to the session's handler")
	}
	if err := a.Close(); err != nil {
		t.Fatalf("second Close: %v", err)
	}
}

// Callbacks never overlap, so status writes keep the order of the changes.
func TestRegistryCallbacksAreSerialised(t *testing.T) {
	r := NewRegistry()
	var mu sync.Mutex
	inside, maxInside := 0, 0
	cb := func() {
		mu.Lock()
		inside++
		maxInside = max(maxInside, inside)
		mu.Unlock()
		time.Sleep(time.Millisecond)
		mu.Lock()
		inside--
		mu.Unlock()
	}
	var wg sync.WaitGroup
	for range 10 {
		s := pipeSession(t)
		wg.Add(1)
		go func() {
			defer wg.Done()
			r.Put("c-1", s, cb)
			r.Remove("c-1", s, cb)
		}()
	}
	wg.Wait()
	if maxInside != 1 {
		t.Fatalf("%d callbacks ran at once", maxInside)
	}
}
