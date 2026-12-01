package api

import (
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/jxdn/gpucloud-api/ids"
)

// ---------- Usage (spec 12 §4) ----------

// UsageGroupBy is one dimension GET /api/v1/usage can group rows by.
type UsageGroupBy string

// Usage group-by dimensions. A query groups by day, by one of the others,
// or by day and one of the others.
const (
	UsageByDay      UsageGroupBy = "day"
	UsageByEndpoint UsageGroupBy = "endpoint"
	UsageByModel    UsageGroupBy = "model"
	UsageByUser     UsageGroupBy = "user"
	UsageByToken    UsageGroupBy = "token"
)

// UsageGroupBys lists every group-by dimension, in the order rows are sorted.
var UsageGroupBys = []UsageGroupBy{UsageByDay, UsageByEndpoint, UsageByModel, UsageByUser, UsageByToken}

// Usage query limits and defaults. Usage is counted per UTC day.
const (
	DefaultUsageRange = 7 * 24 * time.Hour   // when from and/or to are missing: today and the 6 days before
	MaxUsageRange     = 400 * 24 * time.Hour // to - from, after rounding to whole days
)

// UsageDayFormat is the layout of UsageRow.Day and of date-only from/to (UTC).
const UsageDayFormat = "2006-01-02"

// UsageCounters are the counters of one usage row, or of all rows.
type UsageCounters struct {
	Requests         int64 `json:"requests"`         // calls that reached the model server through the meter
	Errors           int64 `json:"errors"`           // of those, failed calls
	PromptTokens     int64 `json:"promptTokens"`     // input tokens
	CompletionTokens int64 `json:"completionTokens"` // output tokens
	TotalTokens      int64 `json:"totalTokens"`      // promptTokens + completionTokens
}

// UsageRow is one group of GET /api/v1/usage. Only the fields of the
// requested group-by dimensions are set.
type UsageRow struct {
	Day          string `json:"day,omitempty"`          // groupBy day: UTC, UsageDayFormat
	EndpointID   string `json:"endpointId,omitempty"`   // groupBy endpoint
	EndpointName string `json:"endpointName,omitempty"` // with endpointId, when the endpoint still exists
	ClusterID    string `json:"clusterId,omitempty"`    // with endpointId, when the endpoint still exists
	ClusterName  string `json:"clusterName,omitempty"`  // with clusterId, when the cluster still exists
	Model        string `json:"model,omitempty"`        // groupBy model: the served model name
	UserID       string `json:"userId,omitempty"`       // groupBy user or token
	Username     string `json:"username,omitempty"`     // with userId: "<provider>:<username>", when the user still exists
	TokenID      string `json:"tokenId,omitempty"`      // groupBy token; empty for portal (session) calls
	TokenName    string `json:"tokenName,omitempty"`    // with tokenId, when the token still exists

	UsageCounters `tstype:",extends"` // flattened in JSON; tygo emits "extends UsageCounters"
}

// UsageResponse is the body of GET /api/v1/usage.
type UsageResponse struct {
	From    time.Time      `json:"from"` // inclusive, midnight UTC
	To      time.Time      `json:"to"`   // exclusive, midnight UTC
	GroupBy []UsageGroupBy `json:"groupBy"`
	Rows    []UsageRow     `json:"rows"` // sorted by the group-by fields, in UsageGroupBys order
	Totals  UsageCounters  `json:"totals"`
}

// UsageQuery is the query of GET /api/v1/usage and /api/v1/usage/export.csv.
// The JSON names are the query parameter names. Build one from a request with
// ParseUsageQuery, or fill it in and encode it with Values.
type UsageQuery struct {
	From       time.Time      `json:"from,omitzero" tstype:",optional"` // zero: To - DefaultUsageRange; rounded down to midnight UTC
	To         time.Time      `json:"to,omitzero" tstype:",optional"`   // zero: now; rounded up to midnight UTC (exclusive)
	GroupBy    []UsageGroupBy `json:"groupBy,omitempty"`                // comma list in the query; empty: [day]
	EndpointID string         `json:"endpointId,omitempty"`
	UserID     string         `json:"userId,omitempty"`
	Model      string         `json:"model,omitempty"` // served model name
}

// Has reports whether q groups by g.
func (q UsageQuery) Has(g UsageGroupBy) bool {
	return slices.Contains(q.GroupBy, g)
}

// Dimension returns the group-by dimension other than day, or "" when q
// groups by day only.
func (q UsageQuery) Dimension() UsageGroupBy {
	for _, g := range q.GroupBy {
		if g != UsageByDay {
			return g
		}
	}
	return ""
}

// Values encodes q as query parameters. Zero times and empty filters are left out.
func (q UsageQuery) Values() url.Values {
	v := url.Values{}
	if !q.From.IsZero() {
		v.Set("from", q.From.UTC().Format(time.RFC3339))
	}
	if !q.To.IsZero() {
		v.Set("to", q.To.UTC().Format(time.RFC3339))
	}
	if len(q.GroupBy) > 0 {
		parts := make([]string, len(q.GroupBy))
		for i, g := range q.GroupBy {
			parts[i] = string(g)
		}
		v.Set("groupBy", strings.Join(parts, ","))
	}
	for _, p := range []struct{ k, v string }{
		{"endpointId", q.EndpointID}, {"userId", q.UserID}, {"model", q.Model},
	} {
		if p.v != "" {
			v.Set(p.k, p.v)
		}
	}
	return v
}

// usageParams are the query parameters ParseUsageQuery reads.
var usageParams = []string{"from", "to", "groupBy", "endpointId", "userId", "model"}

// ParseUsageQuery reads and normalizes the usage query parameters (see
// Normalize). from and to are RFC 3339 times or UTC dates (2026-11-29).
// Other parameters are ignored. Errors are a *ValidationError.
func ParseUsageQuery(values url.Values, now time.Time) (UsageQuery, error) {
	var v ValidationError
	for _, k := range usageParams {
		if len(values[k]) > 1 {
			v.add(k, "must be given at most once")
		}
	}
	q := UsageQuery{
		EndpointID: values.Get("endpointId"),
		UserID:     values.Get("userId"),
		Model:      values.Get("model"),
	}
	q.From = parseUsageTime(&v, "from", values.Get("from"))
	q.To = parseUsageTime(&v, "to", values.Get("to"))
	if s := strings.TrimSpace(values.Get("groupBy")); s != "" {
		for p := range strings.SplitSeq(s, ",") {
			q.GroupBy = append(q.GroupBy, UsageGroupBy(strings.TrimSpace(p)))
		}
	}
	if err := v.result(); err != nil {
		return UsageQuery{}, err
	}
	return q.Normalize(now)
}

func parseUsageTime(v *ValidationError, field, s string) time.Time {
	if s == "" {
		return time.Time{}
	}
	if t, err := time.Parse(time.RFC3339, s); err == nil {
		return t
	}
	if t, err := time.Parse(UsageDayFormat, s); err == nil {
		return t
	}
	v.add(field, "%q is not an RFC 3339 time or a date (examples: 2026-11-29T00:00:00Z, 2026-11-29)", s)
	return time.Time{}
}

// Normalize checks q and fills in the defaults (spec 12 §4):
//   - To defaults to now and is rounded up to midnight UTC, so today is
//     included; From defaults to To - DefaultUsageRange and is rounded down.
//     Both become UTC. From must be before To, at most MaxUsageRange apart.
//   - GroupBy defaults to [day]. It is day, one of endpoint, model, user and
//     token, or day and one of them; each value at most once.
//   - endpointId and userId must be IDs of their kind; model at most
//     MaxModelLen characters with no control characters.
//
// Errors are a *ValidationError.
func (q UsageQuery) Normalize(now time.Time) (UsageQuery, error) {
	var v ValidationError
	if q.To.IsZero() {
		q.To = now
	}
	q.To = ceilDay(q.To.UTC())
	if q.From.IsZero() {
		q.From = q.To.Add(-DefaultUsageRange)
	}
	q.From = floorDay(q.From.UTC())
	switch {
	case !q.From.Before(q.To):
		v.add("from", "must be before to")
	case q.To.Sub(q.From) > MaxUsageRange:
		v.add("to", "must be at most 400 days after from")
	}

	if len(q.GroupBy) == 0 {
		q.GroupBy = []UsageGroupBy{UsageByDay}
	} else {
		q.GroupBy = slices.Clone(q.GroupBy)
	}
	seen := map[UsageGroupBy]bool{}
	others := 0
	for _, g := range q.GroupBy {
		switch {
		case !slices.Contains(UsageGroupBys, g):
			v.add("groupBy", "%q is not one of day, endpoint, model, user, token", g)
		case seen[g]:
			v.add("groupBy", "%q is given twice", g)
		case g != UsageByDay:
			others++
		}
		seen[g] = true
	}
	if others > 1 {
		v.add("groupBy", "use day plus at most one of endpoint, model, user, token")
	}

	if q.EndpointID != "" && !ids.IsEndpointID(q.EndpointID) {
		v.add("endpointId", "must be an endpoint ID (ep-...)")
	}
	if q.UserID != "" && !ids.IsUserID(q.UserID) {
		v.add("userId", "must be a user ID (u-...)")
	}
	validateText(&v, "model", q.Model, MaxModelLen)

	if err := v.result(); err != nil {
		return UsageQuery{}, err
	}
	return q, nil
}

// floorDay returns midnight UTC of t's day; t must be UTC.
func floorDay(t time.Time) time.Time {
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC)
}

// ceilDay rounds t up to the next midnight UTC; a midnight stays. t must be UTC.
func ceilDay(t time.Time) time.Time {
	d := floorDay(t)
	if d.Equal(t) {
		return d
	}
	return d.AddDate(0, 0, 1)
}

// ---------- System status ----------

// SystemStatus is the body of GET /api/v1/system/status: which add-ons the
// hub has and whether they work (spec 12 §2, §5).
type SystemStatus struct {
	LiteLLM LiteLLMStatus `json:"litellm"`
	Pods    PodsStatus    `json:"pods"`
}

// PodsStatus is which pod access features the hub has (spec 13 §10.5), so
// clients can hide what is off instead of waiting for an error.
type PodsStatus struct {
	LinksEnabled bool   `json:"linksEnabled"`           // HUB_PODS_PUBLIC_URL is set: browser links work
	LinksBaseURL string `json:"linksBaseUrl,omitempty"` // that URL, when set
	SSHEnabled   bool   `json:"sshEnabled"`             // HUB_POD_TOOLS_IMAGE is set: pods run an SSH server on SSHPort
}

// LiteLLMStatus is the state of the LiteLLM metering add-on (spec 12).
type LiteLLMStatus struct {
	Enabled bool   `json:"enabled"`           // HUB_LITELLM_URL is set: metered calls go through LiteLLM
	Healthy bool   `json:"healthy"`           // LiteLLM answered its readiness check; when false, metered calls get 503 metering_unavailable
	Message string `json:"message,omitempty"` // why it is unhealthy
}

// CodeMeteringUnavailable is the OpenAI-format error code of a metered
// /ep call while the LiteLLM add-on is on but unreachable (503, spec 12 §2).
const CodeMeteringUnavailable = "metering_unavailable"
