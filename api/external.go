package api

import (
	"net/netip"
	"net/url"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

// External endpoints (spec 12 §8): OpenAI-compatible servers outside the
// platform's clusters, registered by an admin and called through the hub's
// /ep/{id}/v1 URL, metered by the LiteLLM add-on.

// Limits of an external endpoint's fields.
const (
	MaxUpstreamURLLen = 2048
	MaxAPIKeyLen      = 4096
)

// ExternalHealth is the result of the hub's periodic GET {upstreamURL}/models.
type ExternalHealth string

// External endpoint health states.
const (
	ExternalHealthUnknown     ExternalHealth = "unknown" // not checked yet since the hub started
	ExternalHealthReachable   ExternalHealth = "reachable"
	ExternalHealthUnreachable ExternalHealth = "unreachable"
)

// ExternalEndpoint is an external endpoint as admins see it. The API key is
// write-only: HasAPIKey says whether one is set.
type ExternalEndpoint struct {
	ID            string         `json:"id"` // "ext-" + 10 base32 characters
	Name          string         `json:"name"`
	DisplayName   string         `json:"displayName,omitempty"`
	UpstreamURL   string         `json:"upstreamURL"` // base URL, up to and including /v1
	Model         string         `json:"model"`       // the upstream model ID
	HasAPIKey     bool           `json:"hasAPIKey"`
	URL           string         `json:"url"` // {public}/ep/{id}/v1, what clients use
	Health        ExternalHealth `json:"health"`
	HealthMessage string         `json:"healthMessage,omitempty"`
	CheckedAt     *time.Time     `json:"checkedAt,omitempty"`
	CreatedAt     time.Time      `json:"createdAt"`
}

// ExternalEndpointSummary is what everyone who may call inference sees of
// an external endpoint: no upstream URL.
type ExternalEndpointSummary struct {
	ID          string         `json:"id"`
	Name        string         `json:"name"`
	DisplayName string         `json:"displayName,omitempty"`
	Model       string         `json:"model"`
	URL         string         `json:"url"`
	Health      ExternalHealth `json:"health"`
}

// Summary returns the endpoint's ExternalEndpointSummary.
func (e ExternalEndpoint) Summary() ExternalEndpointSummary {
	return ExternalEndpointSummary{ID: e.ID, Name: e.Name, DisplayName: e.DisplayName, Model: e.Model, URL: e.URL, Health: e.Health}
}

// CreateExternalEndpointRequest is the body of POST /api/v1/external-endpoints.
type CreateExternalEndpointRequest struct {
	Name        string `json:"name"`
	DisplayName string `json:"displayName,omitempty"`
	UpstreamURL string `json:"upstreamURL"`
	Model       string `json:"model"`
	APIKey      string `json:"apiKey,omitempty"` // optional; never returned
}

// BlockedUpstreamHosts are host names an external endpoint may never point
// at: the platform's own compose services (spec 12 §8.5). The hub adds the
// hosts of HUB_LITELLM_URL and HUB_UPSTREAM_URL.
var BlockedUpstreamHosts = []string{"localhost", "hub", "litellm", "litellm-db", "gateway", "portal"}

// awsIPv6Metadata is the IPv6 address of the EC2 instance metadata service.
var awsIPv6Metadata = netip.MustParseAddr("fd00:ec2::254")

// BlockedUpstreamIP reports why ip may not be an external endpoint's
// address, or "" if it may: loopback, unspecified, link-local (cloud
// metadata included) and multicast are refused. Private ranges are allowed;
// they are the use case.
func BlockedUpstreamIP(ip netip.Addr) string {
	ip = ip.Unmap()
	switch {
	case !ip.IsValid():
		return "is not a valid IP address"
	case ip.IsLoopback():
		return "is a loopback address"
	case ip.IsUnspecified():
		return "is an unspecified address"
	case ip.IsLinkLocalUnicast(), ip.IsLinkLocalMulticast():
		return "is a link-local address (cloud metadata lives there)"
	case ip.IsMulticast(), ip.IsInterfaceLocalMulticast():
		return "is a multicast address"
	case ip == awsIPv6Metadata:
		return "is a cloud metadata address"
	}
	return ""
}

// blockedHostName reports whether host (lowercase) is one of blocked or a
// *.localhost name.
func blockedHostName(host string, blocked []string) bool {
	host = strings.TrimSuffix(host, ".")
	if host == "localhost" || strings.HasSuffix(host, ".localhost") {
		return true
	}
	for _, b := range blocked {
		if host == strings.ToLower(b) {
			return true
		}
	}
	return false
}

// CheckUpstreamURL checks an external endpoint's base URL without
// resolving names (spec 12 §8.5): http or https, a host, no user info,
// query or fragment, not a blocked host name (BlockedUpstreamHosts plus
// extra), and a literal IP that BlockedUpstreamIP allows. It returns the
// problem, or "".
func CheckUpstreamURL(raw string, extra ...string) string {
	if raw == "" {
		return "is required"
	}
	if len(raw) > MaxUpstreamURLLen {
		return "is too long"
	}
	u, err := url.Parse(raw)
	if err != nil {
		return "is not a valid URL"
	}
	switch {
	case u.Scheme != "http" && u.Scheme != "https":
		return "must be an http or https URL"
	case u.Host == "" || u.Hostname() == "":
		return "must have a host"
	case u.User != nil:
		return "must not contain user info; send a key as the API key"
	case u.RawQuery != "" || u.ForceQuery || u.Fragment != "" || strings.Contains(raw, "#"):
		return "must not have a query or fragment"
	}
	if p := u.Port(); p != "" {
		if n, err := strconv.Atoi(p); err != nil || n < 1 || n > 65535 {
			return "has an invalid port"
		}
	}
	host := strings.ToLower(u.Hostname())
	if blockedHostName(host, append(append([]string(nil), BlockedUpstreamHosts...), extra...)) {
		return "must not point at the hub, its add-ons or localhost"
	}
	if ip, err := netip.ParseAddr(host); err == nil {
		if why := BlockedUpstreamIP(ip); why != "" {
			return "host " + why
		}
	}
	return ""
}

// Validate checks the request (every field error at once). extraBlocked
// are more host names to refuse, such as the hub's LiteLLM host.
func (r CreateExternalEndpointRequest) Validate(extraBlocked ...string) error {
	var v ValidationError
	if !ValidName(r.Name) {
		v.add("name", "must be 1-%d lowercase letters, digits or '-', starting and ending with a letter or digit", MaxNameLen)
	}
	if utf8.RuneCountInString(r.DisplayName) > MaxDisplayNameLen || !utf8.ValidString(r.DisplayName) || hasControl(r.DisplayName) {
		v.add("displayName", "must be at most %d printable characters", MaxDisplayNameLen)
	}
	if why := CheckUpstreamURL(r.UpstreamURL, extraBlocked...); why != "" {
		v.add("upstreamURL", "%s", why)
	}
	switch {
	case strings.TrimSpace(r.Model) == "":
		v.add("model", "is required")
	case len(r.Model) > MaxModelLen || hasControl(r.Model) || strings.TrimSpace(r.Model) != r.Model:
		v.add("model", "must be at most %d printable characters without surrounding spaces", MaxModelLen)
	}
	if len(r.APIKey) > MaxAPIKeyLen || hasControl(r.APIKey) || strings.ContainsAny(r.APIKey, " \t") {
		v.add("apiKey", "must be at most %d printable characters without spaces", MaxAPIKeyLen)
	}
	return v.result()
}

// hasControl reports whether s contains a control character.
func hasControl(s string) bool {
	for _, c := range s {
		if c < 0x20 || c == 0x7f {
			return true
		}
	}
	return false
}
