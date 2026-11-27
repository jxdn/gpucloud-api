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
	PrefixUser     = "u-" // doc 10 §10
	PrefixAPIToken = "t-" // doc 10 §10; the ID of an API token row, not its secret
)

const (
	randLen     = 10 // base32 characters after the prefix (50 bits)
	tokenBytes  = 32
	tokenHexLen = tokenBytes * 2
)

var (
	randRe  = regexp.MustCompile(`^[a-z2-7]{10}$`)
	tokenRe = regexp.MustCompile(`^[0-9a-f]{64}$`)
)

// NewClusterID returns a new cluster ID, "c-" + 10 base32 characters.
func NewClusterID() string { return newID(PrefixCluster) }

// NewEndpointID returns a new inference endpoint ID, "ep-" + 10 base32 characters.
func NewEndpointID() string { return newID(PrefixEndpoint) }

// NewUserID returns a new user ID, "u-" + 10 base32 characters.
func NewUserID() string { return newID(PrefixUser) }

// NewAPITokenID returns a new API token ID, "t-" + 10 base32 characters.
func NewAPITokenID() string { return newID(PrefixAPIToken) }

// IsClusterID reports whether s has the shape of a cluster ID.
func IsClusterID(s string) bool { return hasShape(s, PrefixCluster) }

// IsEndpointID reports whether s has the shape of an endpoint ID.
func IsEndpointID(s string) bool { return hasShape(s, PrefixEndpoint) }

// IsUserID reports whether s has the shape of a user ID.
func IsUserID(s string) bool { return hasShape(s, PrefixUser) }

// IsAPITokenID reports whether s has the shape of an API token ID.
func IsAPITokenID(s string) bool { return hasShape(s, PrefixAPIToken) }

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
