package tunnel

import (
	"net/http"
	"sync"
)

// Registry holds the current Session of each cluster (spec 09 §9.1, hub
// steps 2-4). It is safe for concurrent use. The hub creates one and
// injects it; there is no global registry.
type Registry struct {
	mu       sync.RWMutex
	sessions map[string]*Session

	// changeMu orders Put and Remove with their callbacks, so status updates
	// for a cluster happen in the order the sessions changed: a stale
	// session's "disconnected" can never land after a newer "connected".
	changeMu sync.Mutex
}

// NewRegistry returns an empty registry.
func NewRegistry() *Registry {
	return &Registry{sessions: make(map[string]*Session)}
}

// Put makes s the cluster's session and closes the previous one, if any
// (a duplicate agent connection replaces the old one). then, if not nil,
// runs after the swap, ordered with every other Put and Remove callback.
func (r *Registry) Put(clusterID string, s *Session, then func()) {
	r.changeMu.Lock()
	defer r.changeMu.Unlock()

	r.mu.Lock()
	old := r.sessions[clusterID]
	r.sessions[clusterID] = s
	r.mu.Unlock()

	if old != nil && old != s {
		_ = old.Close()
	}
	if then != nil {
		then()
	}
}

// Remove drops s if it is still the cluster's session and reports whether it
// was. then runs only in that case, ordered like Put's callback. A session
// replaced by a newer one is not removed, so its end changes nothing.
func (r *Registry) Remove(clusterID string, s *Session, then func()) bool {
	r.changeMu.Lock()
	defer r.changeMu.Unlock()

	r.mu.Lock()
	current := r.sessions[clusterID] == s
	if current {
		delete(r.sessions, clusterID)
	}
	r.mu.Unlock()

	if current && then != nil {
		then()
	}
	return current
}

// Get returns the cluster's open session.
func (r *Registry) Get(clusterID string) (*Session, bool) {
	r.mu.RLock()
	s, ok := r.sessions[clusterID]
	r.mu.RUnlock()
	if !ok || s.Closed() {
		return nil, false
	}
	return s, true
}

// Transport returns the round tripper of the cluster's open session, or
// false when the cluster is not connected (answer 503 cluster_not_connected).
// Call it per request: the transport belongs to one session.
func (r *Registry) Transport(clusterID string) (http.RoundTripper, bool) {
	s, ok := r.Get(clusterID)
	if !ok {
		return nil, false
	}
	return s.Transport(), true
}

// Close closes the cluster's session, if any. The handler serving it then
// removes it.
func (r *Registry) Close(clusterID string) {
	r.mu.RLock()
	s := r.sessions[clusterID]
	r.mu.RUnlock()
	if s != nil {
		_ = s.Close()
	}
}

// CloseAll closes every session (hub shutdown).
func (r *Registry) CloseAll() {
	r.mu.RLock()
	all := make([]*Session, 0, len(r.sessions))
	for _, s := range r.sessions {
		all = append(all, s)
	}
	r.mu.RUnlock()
	for _, s := range all {
		_ = s.Close()
	}
}

// Len returns the number of registered sessions.
func (r *Registry) Len() int {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return len(r.sessions)
}
