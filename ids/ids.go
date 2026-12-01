// Package ids generates resource IDs and secret tokens (spec 09 §4).
//
// IDs are a short prefix plus 10 lowercase base32 characters (a-z, 2-7), e.g.
// "c-k3jax2m4pq". Tokens are 32 random bytes as 64 hex characters; only their
// SHA-256 hash is ever stored.
package ids

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"regexp"
	"strings"
)

// ID prefixes.
const (
	PrefixCluster  = "c-"
	PrefixEndpoint = "ep-"
	PrefixUser     = "u-"   // doc 10 §10
	PrefixAPIToken = "t-"   // doc 10 §10; the ID of an API token row, not its secret
	PrefixPod      = "pod-" // spec 13 §3.1; also the StatefulSet's name, as is
	PrefixExternal = "ext-" // spec 12 §8: an external (OpenAI-compatible) endpoint
)

// PodNamespacePrefix starts every per-user pods namespace (spec 13 D1).
const PodNamespacePrefix = "hub-"

const (
	randLen     = 10 // base32 characters after the prefix (50 bits)
	tokenBytes  = 32
	tokenHexLen = tokenBytes * 2
)

var (
	randRe  = regexp.MustCompile(`^[a-z2-7]{10}$`)
	podNsRe = regexp.MustCompile(`^hub-u-[a-z2-7]{10}$`)
	tokenRe = regexp.MustCompile(`^[0-9a-f]{64}$`)
)

// NewClusterID returns a new cluster ID, "c-" + 10 base32 characters.
func NewClusterID() string { return newID(PrefixCluster) }

// NewEndpointID returns a new inference endpoint ID, "ep-" + 10 base32 characters.
func NewEndpointID() string { return newID(PrefixEndpoint) }

// NewExternalEndpointID returns a new external endpoint ID, "ext-" + 10 base32 characters.
func NewExternalEndpointID() string { return newID(PrefixExternal) }

// NewUserID returns a new user ID, "u-" + 10 base32 characters.
func NewUserID() string { return newID(PrefixUser) }

// NewAPITokenID returns a new API token ID, "t-" + 10 base32 characters.
func NewAPITokenID() string { return newID(PrefixAPIToken) }

// NewPodID returns a new GPU pod ID, "pod-" + 10 base32 characters (spec 13 §3.1).
func NewPodID() string { return newID(PrefixPod) }

// IsClusterID reports whether s has the shape of a cluster ID.
func IsClusterID(s string) bool { return hasShape(s, PrefixCluster) }

// IsEndpointID reports whether s has the shape of an endpoint ID.
func IsEndpointID(s string) bool { return hasShape(s, PrefixEndpoint) }

// IsUserID reports whether s has the shape of a user ID.
func IsUserID(s string) bool { return hasShape(s, PrefixUser) }

// IsAPITokenID reports whether s has the shape of an API token ID.
func IsAPITokenID(s string) bool { return hasShape(s, PrefixAPIToken) }

// IsPodID reports whether s has the shape of a GPU pod ID.
func IsPodID(s string) bool { return hasShape(s, PrefixPod) }

// IsExternalEndpointID reports whether s has the shape of an external endpoint ID.
func IsExternalEndpointID(s string) bool { return hasShape(s, PrefixExternal) }

// PodNamespace returns the namespace of a user's GPU pods on every cluster:
// "hub-" + the user ID, e.g. "hub-u-abcdefghij" (spec 13 §3.1, D1). It
// returns "" when userID isn't a user ID.
func PodNamespace(userID string) string {
	if !IsUserID(userID) {
		return ""
	}
	return PodNamespacePrefix + userID
}

// IsPodNamespace reports whether ns is a per-user pods namespace,
// ^hub-u-[a-z2-7]{10}$ (spec 13 §4.2: the agent's namespace guard).
func IsPodNamespace(ns string) bool { return podNsRe.MatchString(ns) }

// NewToken returns a new secret token: 32 random bytes as 64 lowercase hex characters.
func NewToken() string {
	b := make([]byte, tokenBytes)
	// crypto/rand.Read never returns an error (Go 1.24+); it aborts the program instead.
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

// IsToken reports whether s has the shape of a token from NewToken.
func IsToken(s string) bool {
	return len(s) == tokenHexLen && tokenRe.MatchString(s)
}

// HashToken returns the SHA-256 of token as 64 lowercase hex characters.
// Store this, never the token. Compare hashes with crypto/subtle.ConstantTimeCompare.
func HashToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

func newID(prefix string) string {
	// rand.Text returns 26 uniformly random base32 characters (A-Z, 2-7).
	return prefix + strings.ToLower(rand.Text()[:randLen])
}

func hasShape(s, prefix string) bool {
	rest, ok := strings.CutPrefix(s, prefix)
	return ok && randRe.MatchString(rest)
}
