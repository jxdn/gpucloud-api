package api

import (
	"encoding/json"
	"errors"
	"net/url"
	"reflect"
	"strings"
	"testing"
	"time"
)

var usageNow = time.Date(2026, 11, 29, 10, 25, 0, 0, time.UTC)

func mustTime(t *testing.T, s string) time.Time {
	t.Helper()
	v, err := time.Parse(time.RFC3339, s)
	if err != nil {
		t.Fatal(err)
	}
	return v
}

func TestParseUsageQueryDefaults(t *testing.T) {
	q, err := ParseUsageQuery(url.Values{}, usageNow)
	if err != nil {
		t.Fatal(err)
	}
	if want := mustTime(t, "2026-11-30T00:00:00Z"); !q.To.Equal(want) {
		t.Errorf("To = %v, want %v (today included)", q.To, want)
	}
	if want := mustTime(t, "2026-11-23T00:00:00Z"); !q.From.Equal(want) {
		t.Errorf("From = %v, want %v", q.From, want)
	}
	if !reflect.DeepEqual(q.GroupBy, []UsageGroupBy{UsageByDay}) {
		t.Errorf("GroupBy = %v, want [day]", q.GroupBy)
	}
	if q.Dimension() != "" {
		t.Errorf("Dimension = %q, want none", q.Dimension())
	}
	if q.From.Location() != time.UTC || q.To.Location() != time.UTC {
		t.Error("times must be UTC")
	}
}

func TestParseUsageQueryRounding(t *testing.T) {
	tests := []struct {
		name             string
		from, to         string
		wantFrom, wantTo string
	}{
		{"inside days", "2026-11-01T08:59:59Z", "2026-11-02T10:00:01Z", "2026-11-01T00:00:00Z", "2026-11-03T00:00:00Z"},
		{"at midnight", "2026-11-01T00:00:00Z", "2026-11-02T00:00:00Z", "2026-11-01T00:00:00Z", "2026-11-02T00:00:00Z"},
		{"dates", "2026-11-01", "2026-11-03", "2026-11-01T00:00:00Z", "2026-11-03T00:00:00Z"},
		{"offset to UTC", "2026-11-02T06:00:00+08:00", "2026-11-02T01:00:00-05:00", "2026-11-01T00:00:00Z", "2026-11-03T00:00:00Z"},
		{"only from", "2026-11-28T00:00:00Z", "", "2026-11-28T00:00:00Z", "2026-11-30T00:00:00Z"},
		{"only to", "", "2026-11-10", "2026-11-03T00:00:00Z", "2026-11-10T00:00:00Z"},
		{"one day", "2026-11-01T08:10:00Z", "2026-11-01T08:20:00Z", "2026-11-01T00:00:00Z", "2026-11-02T00:00:00Z"},
		{"exactly 400 days", "2025-10-25", "2026-11-29", "2025-10-25T00:00:00Z", "2026-11-29T00:00:00Z"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			v := url.Values{}
			if tt.from != "" {
				v.Set("from", tt.from)
			}
			if tt.to != "" {
				v.Set("to", tt.to)
			}
			q, err := ParseUsageQuery(v, usageNow)
			if err != nil {
				t.Fatal(err)
			}
			if !q.From.Equal(mustTime(t, tt.wantFrom)) || !q.To.Equal(mustTime(t, tt.wantTo)) {
				t.Errorf("got [%v, %v), want [%s, %s)", q.From, q.To, tt.wantFrom, tt.wantTo)
			}
		})
	}
}

func TestParseUsageQueryGroupByAndFilters(t *testing.T) {
	v := url.Values{
		"groupBy":    {" token, day "},
		"endpointId": {"ep-k3jax2m4pq"},
		"userId":     {"u-k3jax2m4pq"},
		"model":      {"Qwen/Qwen3-0.6B"},
		"unknown":    {"ignored", "twice"},
	}
	q, err := ParseUsageQuery(v, usageNow)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(q.GroupBy, []UsageGroupBy{UsageByToken, UsageByDay}) {
		t.Errorf("GroupBy = %v", q.GroupBy)
	}
	if !q.Has(UsageByDay) || q.Has(UsageByUser) || q.Dimension() != UsageByToken {
		t.Error("Has or Dimension is wrong")
	}
	if q.EndpointID != "ep-k3jax2m4pq" || q.UserID != "u-k3jax2m4pq" || q.Model != "Qwen/Qwen3-0.6B" {
		t.Errorf("filters = %+v", q)
	}
	for _, g := range []string{"endpoint", "model", "user", "token", "day,endpoint", "model,day"} {
		if _, err := ParseUsageQuery(url.Values{"groupBy": {g}}, usageNow); err != nil {
			t.Errorf("groupBy=%s: %v", g, err)
		}
	}
}

func TestParseUsageQueryErrors(t *testing.T) {
	tests := []struct {
		name  string
		v     url.Values
		field string
		msg   string
	}{
		{"bad from", url.Values{"from": {"2026-11"}}, "from", "RFC 3339"},
		{"bad to", url.Values{"to": {"yesterday"}}, "to", "RFC 3339"},
		{"from after to", url.Values{"from": {"2026-11-02T00:00:00Z"}, "to": {"2026-11-01T00:00:00Z"}}, "from", "before to"},
		{"from equals to", url.Values{"from": {"2026-11-01"}, "to": {"2026-11-01"}}, "from", "before to"},
		{"over 400 days", url.Values{"from": {"2025-10-24"}, "to": {"2026-11-29"}}, "to", "400 days"},
		{"over 400 days by rounding", url.Values{"from": {"2025-10-25T00:00:00Z"}, "to": {"2026-11-29T00:00:01Z"}}, "to", "400 days"},
		{"unknown groupBy", url.Values{"groupBy": {"day,week"}}, "groupBy", `"week"`},
		{"hour is gone", url.Values{"groupBy": {"hour"}}, "groupBy", `"hour"`},
		{"cluster is gone", url.Values{"groupBy": {"cluster"}}, "groupBy", `"cluster"`},
		{"empty groupBy item", url.Values{"groupBy": {"day,"}}, "groupBy", `""`},
		{"duplicate groupBy", url.Values{"groupBy": {"model,model"}}, "groupBy", "twice"},
		{"two dimensions", url.Values{"groupBy": {"day,endpoint,user"}}, "groupBy", "at most one"},
		{"bad endpointId", url.Values{"endpointId": {"c-k3jax2m4pq"}}, "endpointId", "endpoint ID"},
		{"bad userId", url.Values{"userId": {"local:admin"}}, "userId", "user ID"},
		{"long model", url.Values{"model": {strings.Repeat("m", MaxModelLen+1)}}, "model", "at most"},
		{"control in model", url.Values{"model": {"a\nb"}}, "model", "control"},
		{"repeated param", url.Values{"userId": {"u-k3jax2m4pq", "u-k3jax2m4pr"}}, "userId", "at most once"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := ParseUsageQuery(tt.v, usageNow)
			var ve *ValidationError
			if !errors.As(err, &ve) {
				t.Fatalf("err = %v, want *ValidationError", err)
			}
			for _, f := range ve.Fields {
				if f.Field == tt.field && strings.Contains(f.Message, tt.msg) {
					return
				}
			}
			t.Errorf("err = %q, want %s: ...%s...", err, tt.field, tt.msg)
		})
	}
}

func TestUsageQueryValuesRoundTrip(t *testing.T) {
	in := UsageQuery{
		From:       mustTime(t, "2026-11-01T00:00:00+08:00"),
		To:         mustTime(t, "2026-11-08T00:00:00Z"),
		GroupBy:    []UsageGroupBy{UsageByModel, UsageByDay},
		EndpointID: "ep-k3jax2m4pq",
		Model:      "m",
	}
	v := in.Values()
	if got := v.Get("from"); got != "2026-10-31T16:00:00Z" {
		t.Errorf("from = %q, want UTC", got)
	}
	if got := v.Get("groupBy"); got != "model,day" {
		t.Errorf("groupBy = %q", got)
	}
	if v.Has("userId") {
		t.Errorf("empty filters encoded: %v", v)
	}
	out, err := ParseUsageQuery(v, usageNow)
	if err != nil {
		t.Fatal(err)
	}
	want, err := in.Normalize(usageNow)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(out, want) {
		t.Errorf("round trip = %+v, want %+v", out, want)
	}
	if len(UsageQuery{}.Values()) != 0 {
		t.Error("zero query must encode to no parameters")
	}
}

func TestNormalizeDoesNotAlias(t *testing.T) {
	g := []UsageGroupBy{UsageByModel}
	q, err := UsageQuery{GroupBy: g}.Normalize(usageNow)
	if err != nil {
		t.Fatal(err)
	}
	q.GroupBy[0] = UsageByUser
	if g[0] != UsageByModel {
		t.Error("Normalize must copy GroupBy")
	}
}

func TestUsageRowJSON(t *testing.T) {
	row := UsageRow{
		Day:           "2026-11-29",
		EndpointID:    "ep-k3jax2m4pq",
		EndpointName:  "qwen",
		UsageCounters: UsageCounters{Requests: 10, Errors: 1, PromptTokens: 120, CompletionTokens: 900, TotalTokens: 1020},
	}
	b, err := json.Marshal(row)
	if err != nil {
		t.Fatal(err)
	}
	want := `{"day":"2026-11-29","endpointId":"ep-k3jax2m4pq","endpointName":"qwen","requests":10,"errors":1,"promptTokens":120,"completionTokens":900,"totalTokens":1020}`
	if string(b) != want {
		t.Errorf("JSON =\n%s\nwant\n%s", b, want)
	}
}

func TestSystemStatusJSON(t *testing.T) {
	b, err := json.Marshal(SystemStatus{LiteLLM: LiteLLMStatus{Enabled: true}})
	if err != nil {
		t.Fatal(err)
	}
	if want := `{"litellm":{"enabled":true,"healthy":false},"pods":{"linksEnabled":false,"sshEnabled":false}}`; string(b) != want {
		t.Errorf("JSON = %s, want %s", b, want)
	}
	in := SystemStatus{Pods: PodsStatus{LinksEnabled: true, LinksBaseURL: "https://hub.example:8444", SSHEnabled: true}}
	b, err = json.Marshal(in)
	if err != nil {
		t.Fatal(err)
	}
	if want := `"pods":{"linksEnabled":true,"linksBaseUrl":"https://hub.example:8444","sshEnabled":true}`; !strings.Contains(string(b), want) {
		t.Errorf("JSON = %s, want it to contain %s", b, want)
	}
	var out SystemStatus
	if err := json.Unmarshal(b, &out); err != nil {
		t.Fatal(err)
	}
	if out != in {
		t.Errorf("round trip = %+v, want %+v", out, in)
	}
}
