package tunnel

import (
	"bufio"
	"bytes"
	"context"
	"crypto/rand"
	"crypto/x509"
	"errors"
	"fmt"
	"io"
	"log"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/coder/websocket"
)

// testToken is a generated stand-in for an agent token.
var testToken = rand.Text()

// fakeHub accepts tunnels at Path for requests carrying testToken and hands
// each session to the test.
type fakeHub struct {
	srv      *httptest.Server
	sessions chan *Session
	headers  chan http.Header
	attempts atomic.Int32
}

func newFakeHub(t *testing.T, useTLS bool) *fakeHub {
	t.Helper()
	h := &fakeHub{sessions: make(chan *Session, 10), headers: make(chan http.Header, 10)}
	h.srv = httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != Path {
			http.NotFound(w, r)
			return
		}
		h.attempts.Add(1)
		if r.Header.Get("Authorization") != "Bearer "+testToken {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		s, err := Serve(w, r, ServeOptions{})
		if err != nil {
			return
		}
		h.headers <- r.Header.Clone()
		h.sessions <- s
		<-s.Done() // keep the handler (and the connection's context) alive
	}))
	h.srv.Config.ErrorLog = log.New(io.Discard, "", 0) // failed handshakes are expected in some tests
	if useTLS {
		h.srv.StartTLS()
	} else {
		h.srv.Start()
	}
	t.Cleanup(h.srv.Close)
	return h
}

func (h *fakeHub) pool() *x509.CertPool {
	p := x509.NewCertPool()
	p.AddCert(h.srv.Certificate())
	return p
}

// next waits for the next session.
func (h *fakeHub) next(t *testing.T) *Session {
	t.Helper()
	select {
	case s := <-h.sessions:
		t.Cleanup(func() { _ = s.Close() })
		return s
	case <-time.After(5 * time.Second):
		t.Fatal("no tunnel session")
		return nil
	}
}

func agentHeader() http.Header {
	h := http.Header{}
	h.Set("Authorization", "Bearer "+testToken)
	h.Set(HeaderClusterID, "c-testtestte")
	h.Set(HeaderAgentVersion, "v0.3.0-test")
	return h
}

// startAgent runs the reconnect loop with fast retries until the test ends.
// It returns a function that stops the agent and waits for it.
func startAgent(t *testing.T, url string, header http.Header, handler http.Handler, opts DialOptions) func() {
	t.Helper()
	d, err := newDialer(url, header, handler, opts)
	if err != nil {
		t.Fatal(err)
	}
	d.minBackoff, d.maxBackoff, d.rejectedRetry = 5*time.Millisecond, 20*time.Millisecond, 10*time.Millisecond
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		defer close(done)
		d.run(ctx)
	}()
	var once sync.Once
	stop := func() {
		once.Do(func() {
			cancel()
			select {
			case <-done:
			case <-time.After(5 * time.Second):
				t.Error("agent did not stop")
			}
		})
	}
	t.Cleanup(stop)
	return stop
}

// stubAgent is the handler a test agent serves: /healthz, an echo, SSE and
// a WebSocket echo.
func stubAgent(sseLastWrite chan<- time.Time, cancelled chan<- struct{}) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(w, "ok") })
	mux.HandleFunc("POST /echo", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Path", r.URL.RequestURI())
		_, _ = io.Copy(w, r.Body)
	})
	mux.HandleFunc("GET /sse", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		rc := http.NewResponseController(w)
		for i := range 5 {
			if i > 0 {
				time.Sleep(100 * time.Millisecond)
			}
			if i == 4 && sseLastWrite != nil {
				sseLastWrite <- time.Now()
			}
			_, _ = fmt.Fprintf(w, "data: chunk %d\n\n", i)
			_ = rc.Flush()
		}
	})
	mux.HandleFunc("GET /hang", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_ = http.NewResponseController(w).Flush()
		<-r.Context().Done()
		if cancelled != nil {
			cancelled <- struct{}{}
		}
	})
	mux.HandleFunc("GET /ws", func(w http.ResponseWriter, r *http.Request) {
		c, err := websocket.Accept(w, r, nil)
		if err != nil {
			return
		}
		defer func() { _ = c.CloseNow() }()
		for {
			typ, msg, err := c.Read(r.Context())
			if err != nil {
				return
			}
			if err := c.Write(r.Context(), typ, append([]byte("echo: "), msg...)); err != nil {
				return
			}
		}
	})
	return mux
}

func get(t *testing.T, s *Session, path string) (*http.Response, string) {
	t.Helper()
	resp, err := (&http.Client{Transport: s.Transport()}).Get("http://agent" + path)
	if err != nil {
		t.Fatalf("GET %s: %v", path, err)
	}
	defer func() { _ = resp.Body.Close() }()
	b, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	return resp, string(b)
}

// The agent connects over TLS trusting only the test CA, and the hub can
// call the agent's handler through the session.
func TestConnectOverTLS(t *testing.T) {
	hub := newFakeHub(t, true)
	var connects atomic.Int32
	startAgent(t, hub.srv.URL, agentHeader(), stubAgent(nil, nil), DialOptions{
		RootCAs: hub.pool(), OnConnect: func() { connects.Add(1) },
	})
	s := hub.next(t)

	hdr := <-hub.headers
	if hdr.Get(HeaderClusterID) != "c-testtestte" || hdr.Get(HeaderAgentVersion) != "v0.3.0-test" {
		t.Fatalf("handshake headers not sent: %v", hdr)
	}
	resp, body := get(t, s, "/healthz")
	if resp.StatusCode != http.StatusOK || body != "ok" {
		t.Fatalf("healthz: %d %q", resp.StatusCode, body)
	}
	if connects.Load() != 1 {
		t.Fatalf("OnConnect called %d times", connects.Load())
	}
}

func TestDialNeedsTheCA(t *testing.T) {
	hub := newFakeHub(t, true)
	d, err := newDialer(hub.srv.URL, agentHeader(), stubAgent(nil, nil), DialOptions{}) // system pool only
	if err != nil {
		t.Fatal(err)
	}
	_, err = d.connect(context.Background())
	var unknown x509.UnknownAuthorityError
	if err == nil || (!errors.As(err, &unknown) && !strings.Contains(err.Error(), "certificate")) {
		t.Fatalf("want a certificate error, got %v", err)
	}
	if hub.attempts.Load() != 0 {
		t.Fatal("the request reached the hub")
	}
}

func TestTunnelURL(t *testing.T) {
	tests := []struct {
		in       string
		insecure bool
		want     string // "" = error
	}{
		{"https://hub.example.test", false, "wss://hub.example.test" + Path},
		{"https://hub.example.test/", false, "wss://hub.example.test" + Path},
		{"https://hub.example.test:8443", false, "wss://hub.example.test:8443" + Path},
		{"wss://hub.example.test/custom", false, "wss://hub.example.test/custom"},
		{"http://hub.example.test", false, ""},
		{"ws://hub.example.test", false, ""},
		{"http://127.0.0.1:8080", true, "ws://127.0.0.1:8080" + Path},
		{"ws://127.0.0.1:8080", true, "ws://127.0.0.1:8080" + Path},
		{"ftp://hub.example.test", true, ""},
		{"hub.example.test", false, ""},
		{"https://hub.example.test?x=1", false, ""},
		{"https://u:p@hub.example.test", false, ""},
	}
	for _, tt := range tests {
		got, err := tunnelURL(tt.in, tt.insecure)
		if tt.want == "" {
			if err == nil {
				t.Errorf("%s: want an error, got %s", tt.in, got)
			}
			continue
		}
		if err != nil || got != tt.want {
			t.Errorf("%s: got %q, %v; want %q", tt.in, got, err, tt.want)
		}
	}
}

func TestPlainHTTPNeedsOptIn(t *testing.T) {
	hub := newFakeHub(t, false)
	for _, u := range []string{hub.srv.URL, strings.Replace(hub.srv.URL, "http://", "ws://", 1)} {
		err := Dial(context.Background(), u, agentHeader(), stubAgent(nil, nil), DialOptions{})
		if err == nil || !strings.Contains(err.Error(), "https://") {
			t.Fatalf("%s: want a refusal, got %v", u, err)
		}
	}
	if err := Dial(context.Background(), "https://hub.example.test", nil, nil, DialOptions{}); err == nil {
		t.Fatal("a nil handler must be refused")
	}

	startAgent(t, hub.srv.URL, agentHeader(), stubAgent(nil, nil), DialOptions{AllowInsecure: true})
	s := hub.next(t)
	if resp, _ := get(t, s, "/healthz"); resp.StatusCode != http.StatusOK {
		t.Fatalf("healthz: %d", resp.StatusCode)
	}
}

// Bodies far above the WebSocket library's 32 KiB message default make it
// through both ways, and the query survives.
func TestLargeBodiesAndConcurrency(t *testing.T) {
	hub := newFakeHub(t, true)
	startAgent(t, hub.srv.URL, agentHeader(), stubAgent(nil, nil), DialOptions{RootCAs: hub.pool()})
	s := hub.next(t)
	client := &http.Client{Transport: s.Transport()}

	big := make([]byte, 3<<20)
	_, _ = rand.Read(big)
	var wg sync.WaitGroup
	errs := make(chan error, 8)
	for i := range 8 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			resp, err := client.Post(fmt.Sprintf("http://agent/echo?n=%d&x=a%%2Fb", i), "application/octet-stream", bytes.NewReader(big))
			if err != nil {
				errs <- err
				return
			}
			defer func() { _ = resp.Body.Close() }()
			got, err := io.ReadAll(resp.Body)
			switch {
			case err != nil:
				errs <- err
			case !bytes.Equal(got, big):
				errs <- fmt.Errorf("request %d: body changed (%d bytes back)", i, len(got))
			case resp.Header.Get("X-Path") != fmt.Sprintf("/echo?n=%d&x=a%%2Fb", i):
				errs <- fmt.Errorf("request %d: path %q", i, resp.Header.Get("X-Path"))
			}
		}()
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Error(err)
	}
}

// SSE is not buffered: the first chunk arrives before the last is written.
func TestSSENotBuffered(t *testing.T) {
	hub := newFakeHub(t, true)
	lastWrite := make(chan time.Time, 1)
	startAgent(t, hub.srv.URL, agentHeader(), stubAgent(lastWrite, nil), DialOptions{RootCAs: hub.pool()})
	s := hub.next(t)

	resp, err := (&http.Client{Transport: s.Transport()}).Get("http://agent/sse")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	br := bufio.NewReader(resp.Body)
	line, err := br.ReadString('\n')
	if err != nil || line != "data: chunk 0\n" {
		t.Fatalf("first line %q, %v", line, err)
	}
	firstAt := time.Now()
	rest, err := io.ReadAll(br)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(rest), "data: chunk 4") {
		t.Fatalf("missing chunks: %q", rest)
	}
	if last := <-lastWrite; !firstAt.Before(last) {
		t.Fatalf("first chunk read at %v, after the last was written at %v: the stream was buffered", firstAt, last)
	}
}

// A client that goes away cancels the agent's request (no leaked streams).
func TestClientCancelReachesAgent(t *testing.T) {
	hub := newFakeHub(t, true)
	cancelled := make(chan struct{}, 1)
	startAgent(t, hub.srv.URL, agentHeader(), stubAgent(nil, cancelled), DialOptions{RootCAs: hub.pool()})
	s := hub.next(t)

	ctx, cancel := context.WithCancel(context.Background())
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, "http://agent/hang", nil)
	resp, err := (&http.Client{Transport: s.Transport()}).Do(req)
	if err != nil {
		t.Fatal(err)
	}
	cancel()
	_ = resp.Body.Close()
	select {
	case <-cancelled:
	case <-time.After(5 * time.Second):
		t.Fatal("the agent's request context was not cancelled")
	}
}

// HTTP upgrades (101) work through the tunnel: a WebSocket echo.
func TestUpgradeThroughTunnel(t *testing.T) {
	hub := newFakeHub(t, true)
	startAgent(t, hub.srv.URL, agentHeader(), stubAgent(nil, nil), DialOptions{RootCAs: hub.pool()})
	s := hub.next(t)

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	c, _, err := websocket.Dial(ctx, "ws://agent/ws", &websocket.DialOptions{HTTPClient: &http.Client{Transport: s.Transport()}})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = c.CloseNow() }()
	for _, msg := range []string{"hello", "again"} {
		if err := c.Write(ctx, websocket.MessageText, []byte(msg)); err != nil {
			t.Fatal(err)
		}
		_, got, err := c.Read(ctx)
		if err != nil || string(got) != "echo: "+msg {
			t.Fatalf("got %q, %v", got, err)
		}
	}
	_ = c.Close(websocket.StatusNormalClosure, "")
}

// Stopping the agent ends the hub's session quickly; the hub closing the
// session makes the agent reconnect.
func TestCloseAndReconnect(t *testing.T) {
	hub := newFakeHub(t, true)
	var connects atomic.Int32
	stop := startAgent(t, hub.srv.URL, agentHeader(), stubAgent(nil, nil), DialOptions{
		RootCAs: hub.pool(), OnConnect: func() { connects.Add(1) },
	})

	first := hub.next(t)
	_ = first.Close() // hub side
	second := hub.next(t)
	if resp, _ := get(t, second, "/healthz"); resp.StatusCode != http.StatusOK {
		t.Fatalf("healthz after reconnect: %d", resp.StatusCode)
	}
	if connects.Load() != 2 {
		t.Fatalf("OnConnect called %d times, want 2", connects.Load())
	}
	if _, err := (&http.Client{Transport: first.Transport()}).Get("http://agent/healthz"); err == nil {
		t.Fatal("a closed session's transport must fail")
	}

	start := time.Now()
	stop()
	select {
	case <-second.Done():
	case <-time.After(2 * time.Second):
		t.Fatal("the hub did not see the agent go within 2 s")
	}
	if !second.Closed() {
		t.Fatal("Closed() is false after Done")
	}
	t.Logf("hub saw the close after %v", time.Since(start))
}

func TestTokenRejectedRetriesSlowly(t *testing.T) {
	hub := newFakeHub(t, true)
	var logs syncBuffer
	hdr := agentHeader()
	hdr.Set("Authorization", "Bearer "+rand.Text())
	startAgent(t, hub.srv.URL, hdr, stubAgent(nil, nil), DialOptions{
		RootCAs: hub.pool(), Logger: slog.New(slog.NewTextHandler(&logs, nil)),
	})
	deadline := time.Now().Add(5 * time.Second)
	for hub.attempts.Load() < 3 && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	if hub.attempts.Load() < 3 {
		t.Fatalf("agent tried %d times", hub.attempts.Load())
	}
	select {
	case <-hub.sessions:
		t.Fatal("a rejected agent got a session")
	default:
	}
	out := logs.String()
	if !strings.Contains(out, "token rejected: re-install the agent from the portal") {
		t.Fatalf("no loud log: %s", out)
	}
	if strings.Contains(out, hdr.Get("Authorization")[len("Bearer "):]) {
		t.Fatal("the token was logged")
	}
}

func TestBackoff(t *testing.T) {
	var got []time.Duration
	var d time.Duration
	for range 7 {
		d = nextBackoff(d, minBackoff, maxBackoff)
		got = append(got, d)
	}
	want := []time.Duration{1, 2, 4, 8, 16, 30, 30}
	for i := range want {
		if got[i] != want[i]*time.Second {
			t.Fatalf("backoff %v, want %v (seconds)", got, want)
		}
	}
	for range 1000 {
		if j := jitter(10 * time.Second); j < 8*time.Second || j > 12*time.Second {
			t.Fatalf("jitter %v outside ±20 %%", j)
		}
	}
}

// syncBuffer is a goroutine-safe log sink.
type syncBuffer struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (s *syncBuffer) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.Write(p)
}

func (s *syncBuffer) String() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.String()
}
