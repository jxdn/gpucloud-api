package ids

import (
	"strings"
	"testing"
)

func TestNewIDs(t *testing.T) {
	tests := []struct {
		name   string
		gen    func() string
		check  func(string) bool
		prefix string
	}{
		{"cluster", NewClusterID, IsClusterID, "c-"},
		{"endpoint", NewEndpointID, IsEndpointID, "ep-"},
		{"user", NewUserID, IsUserID, "u-"},
		{"api token", NewAPITokenID, IsAPITokenID, "t-"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			seen := make(map[string]bool)
			for range 1000 {
				id := tt.gen()
				if !strings.HasPrefix(id, tt.prefix) || len(id) != len(tt.prefix)+10 {
					t.Fatalf("bad id %q", id)
				}
				if !tt.check(id) {
					t.Fatalf("generated id %q fails its own shape check", id)
				}
				if seen[id] {
					t.Fatalf("duplicate id %q", id)
				}
				seen[id] = true
			}
		})
	}
}

func TestIDShape(t *testing.T) {
	tests := []struct {
		in       string
		cluster  bool
		endpoint bool
	}{
		{"c-k3j9x2m4pq", false, false}, // '9' is not base32
		{"c-k3jax2m4pq", true, false},
		{"ep-k3jax2m4pq", false, true},
		{"c-K3JAX2M4PQ", false, false},  // uppercase
		{"c-k3jax2m4p", false, false},   // too short
		{"c-k3jax2m4pqq", false, false}, // too long
		{"k3jax2m4pq", false, false},    // no prefix
		{"", false, false},
	}
	for _, tt := range tests {
		if got := IsClusterID(tt.in); got != tt.cluster {
			t.Errorf("IsClusterID(%q) = %v, want %v", tt.in, got, tt.cluster)
		}
		if got := IsEndpointID(tt.in); got != tt.endpoint {
			t.Errorf("IsEndpointID(%q) = %v, want %v", tt.in, got, tt.endpoint)
		}
	}
	for in, want := range map[string]bool{"u-k3jax2m4pq": true, "t-k3jax2m4pq": false, "u-k3jax2m4p": false} {
		if got := IsUserID(in); got != want {
			t.Errorf("IsUserID(%q) = %v, want %v", in, got, want)
		}
	}
	for in, want := range map[string]bool{"ext-k3jax2m4pq": true, "ep-k3jax2m4pq": false, "ext-k3jax2m4p": false} {
		if got := IsExternalEndpointID(in); got != want {
			t.Errorf("IsExternalEndpointID(%q) = %v, want %v", in, got, want)
		}
	}
	if id := NewExternalEndpointID(); !IsExternalEndpointID(id) {
		t.Errorf("NewExternalEndpointID() = %q", id)
	}
	for in, want := range map[string]bool{"t-k3jax2m4pq": true, "u-k3jax2m4pq": false, "hub_pat_k3jax2m4pq": false} {
		if got := IsAPITokenID(in); got != want {
			t.Errorf("IsAPITokenID(%q) = %v, want %v", in, got, want)
		}
	}
}

func TestNewToken(t *testing.T) {
	seen := make(map[string]bool)
	for range 100 {
		tok := NewToken()
		if len(tok) != 64 || !IsToken(tok) {
			t.Fatalf("bad token %q", tok)
		}
		if seen[tok] {
			t.Fatal("duplicate token")
		}
		seen[tok] = true
	}
	if IsToken(strings.Repeat("G", 64)) || IsToken("abc") {
		t.Fatal("IsToken accepted a malformed token")
	}
}

func TestHashToken(t *testing.T) {
	// Known SHA-256 test vector.
	const want = "ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad"
	if got := HashToken("abc"); got != want {
		t.Fatalf("HashToken(abc) = %s, want %s", got, want)
	}
	tok := NewToken()
	if HashToken(tok) == tok || len(HashToken(tok)) != 64 {
		t.Fatal("hash must differ from token and be 64 hex chars")
	}
}
