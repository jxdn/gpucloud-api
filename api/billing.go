package api

import (
	"fmt"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/jxdn/gpucloud-api/ids"
)

// ---------- Billing v1: GPU and disk (spec 13 §10.1) ----------
//
// Money is in micros of the hub's one currency (1 USD = 1_000_000 micros),
// as int64; statement lines are rounded half up to cents.

// PriceKind is what a price is for.
type PriceKind string

// Price kinds: per GPU-hour of a model, or per GiB-month of disk.
const (
	PriceKindGPU  PriceKind = "gpu"
	PriceKindDisk PriceKind = "disk"
)

// Valid reports whether k is a known kind.
func (k PriceKind) Valid() bool { return k == PriceKindGPU || k == PriceKindDisk }

// Billing constants.
const (
	MicrosPerUnit            = 1_000_000 // micros in one currency unit
	MicrosPerCent            = 10_000
	DiskMonthHours           = 730 // the fixed disk month: price per GiB-hour = price per GiB-month / 730
	MaxPriceMicros           = 1_000_000 * MicrosPerUnit
	MaxBillingCodeLen        = 64
	BillingMonthFormat       = "2006-01"    // Statement.Month, BillingUsageRow.Period by month
	BillingDayFormat         = "2006-01-02" // BillingUsageRow.Period by day
	MaxBillingRange          = 400 * 24 * time.Hour
	EventBillingPriceChanged = "billing.price_changed" // event type of POST /api/v1/billing/prices
)

// BillingPrice is one row of the append-only price list. A price is in
// effect from EffectiveFrom until the next row of the same kind and model.
type BillingPrice struct {
	ID            int64     `json:"id"`
	Kind          PriceKind `json:"kind"`
	Model         GPUModel  `json:"model,omitempty"` // gpu only
	PriceMicros   int64     `json:"priceMicros"`     // per GPU-hour (gpu) or per GiB-month (disk)
	EffectiveFrom time.Time `json:"effectiveFrom"`
	CreatedBy     string    `json:"createdBy,omitempty"` // actor, e.g. "local:admin"
	CreatedAt     time.Time `json:"createdAt"`
}

// SetPriceRequest is the body of POST /api/v1/billing/prices.
type SetPriceRequest struct {
	Kind          PriceKind  `json:"kind"`
	Model         GPUModel   `json:"model,omitempty"` // required for gpu, empty for disk
	PriceMicros   int64      `json:"priceMicros"`
	EffectiveFrom *time.Time `json:"effectiveFrom,omitempty"` // nil: now
}

// Validate checks r against now (the hub's clock): a model for gpu and
// none for disk, 0 ≤ price ≤ MaxPriceMicros, and EffectiveFrom not in the
// past. Errors are a *ValidationError.
func (r SetPriceRequest) Validate(now time.Time) error {
	var v ValidationError
	switch r.Kind {
	case PriceKindGPU:
		if !r.Model.Valid() {
			v.add("model", "must be one of A40, H100, H200, B200 for a gpu price")
		}
	case PriceKindDisk:
		if r.Model != "" {
			v.add("model", "must be empty for a disk price")
		}
	default:
		v.add("kind", `must be "gpu" or "disk"`)
	}
	if r.PriceMicros < 0 || r.PriceMicros > MaxPriceMicros {
		v.add("priceMicros", "must be between 0 and %d", int64(MaxPriceMicros))
	}
	if r.EffectiveFrom != nil && r.EffectiveFrom.Before(now.Add(-time.Minute)) {
		v.add("effectiveFrom", "may not be in the past")
	}
	return v.result()
}

// BillingPricesResponse is the body of GET /api/v1/billing/prices. History
// (every row, newest first) is for admins only.
type BillingPricesResponse struct {
	Currency string         `json:"currency"`
	Current  []BillingPrice `json:"current"`            // in effect now, per kind and model
	Upcoming []BillingPrice `json:"upcoming,omitempty"` // effective later
	History  []BillingPrice `json:"history,omitempty"`  // admins only
}

// BillingGroupBy is one dimension GET /api/v1/billing/usage groups rows by.
type BillingGroupBy string

// Billing group-by dimensions. At most one of day and month.
const (
	BillingByDay     BillingGroupBy = "day"
	BillingByMonth   BillingGroupBy = "month"
	BillingByUser    BillingGroupBy = "user"
	BillingByModel   BillingGroupBy = "model"
	BillingByCluster BillingGroupBy = "cluster"
	BillingByPod     BillingGroupBy = "pod"
)

// BillingGroupBys lists every dimension, in the order rows are sorted.
var BillingGroupBys = []BillingGroupBy{BillingByDay, BillingByMonth, BillingByUser, BillingByModel, BillingByCluster, BillingByPod}

// BillingUsageQuery is the query of GET /api/v1/billing/usage (and
// /usage/export.csv). Build one with ParseBillingUsageQuery or fill it in
// and encode it with Values.
type BillingUsageQuery struct {
	From   time.Time        `json:"from,omitzero" tstype:",optional"` // zero: the start of this month (billing time zone)
	To     time.Time        `json:"to,omitzero" tstype:",optional"`   // zero: now; exclusive
	By     []BillingGroupBy `json:"by,omitempty"`                     // comma list; empty: [month]
	Kind   PriceKind        `json:"kind,omitempty"`                   // empty: both
	UserID string           `json:"user,omitempty"`                   // admins only
}

// Has reports whether q groups by g.
func (q BillingUsageQuery) Has(g BillingGroupBy) bool { return slices.Contains(q.By, g) }

// Values encodes q as query parameters, leaving out zero fields.
func (q BillingUsageQuery) Values() url.Values {
	v := url.Values{}
	if !q.From.IsZero() {
		v.Set("from", q.From.Format(time.RFC3339))
	}
	if !q.To.IsZero() {
		v.Set("to", q.To.Format(time.RFC3339))
	}
	if len(q.By) > 0 {
		parts := make([]string, len(q.By))
		for i, g := range q.By {
			parts[i] = string(g)
		}
		v.Set("by", strings.Join(parts, ","))
	}
	if q.Kind != "" {
		v.Set("kind", string(q.Kind))
	}
	if q.UserID != "" {
		v.Set("user", q.UserID)
	}
	return v
}

// ParseBillingUsageQuery reads the billing usage query. from and to are RFC
// 3339 times or dates (2026-11-29, midnight in loc, the billing time zone).
// Defaults: to = now, from = the start of to's month in loc, by = [month].
// Errors are a *ValidationError.
func ParseBillingUsageQuery(values url.Values, now time.Time, loc *time.Location) (BillingUsageQuery, error) {
	var v ValidationError
	for _, k := range []string{"from", "to", "by", "kind", "user"} {
		if len(values[k]) > 1 {
			v.add(k, "must be given at most once")
		}
	}
	q := BillingUsageQuery{Kind: PriceKind(values.Get("kind")), UserID: values.Get("user")}
	q.From = parseBillingTime(&v, "from", values.Get("from"), loc)
	q.To = parseBillingTime(&v, "to", values.Get("to"), loc)
	if q.To.IsZero() {
		q.To = now
	}
	if q.From.IsZero() {
		t := q.To.In(loc)
		q.From = time.Date(t.Year(), t.Month(), 1, 0, 0, 0, 0, loc)
	}
	switch {
	case !q.From.Before(q.To):
		v.add("from", "must be before to")
	case q.To.Sub(q.From) > MaxBillingRange:
		v.add("to", "must be at most 400 days after from")
	}
	if s := strings.TrimSpace(values.Get("by")); s != "" {
		for p := range strings.SplitSeq(s, ",") {
			g := BillingGroupBy(strings.TrimSpace(p))
			switch {
			case !slices.Contains(BillingGroupBys, g):
				v.add("by", "%q is not one of day, month, user, model, cluster, pod", truncateField(string(g)))
			case slices.Contains(q.By, g):
				v.add("by", "%q is given twice", g)
			default:
				q.By = append(q.By, g)
			}
		}
	}
	if q.Has(BillingByDay) && q.Has(BillingByMonth) {
		v.add("by", "use day or month, not both")
	}
	if len(q.By) == 0 {
		q.By = []BillingGroupBy{BillingByMonth}
	}
	if q.Kind != "" && !q.Kind.Valid() {
		v.add("kind", `must be "gpu" or "disk"`)
	}
	if q.UserID != "" && !ids.IsUserID(q.UserID) {
		v.add("user", "must be a user ID (u-...)")
	}
	if err := v.result(); err != nil {
		return BillingUsageQuery{}, err
	}
	return q, nil
}

func parseBillingTime(v *ValidationError, field, s string, loc *time.Location) time.Time {
	if s == "" {
		return time.Time{}
	}
	if t, err := time.Parse(time.RFC3339, s); err == nil {
		return t
	}
	if t, err := time.ParseInLocation(BillingDayFormat, s, loc); err == nil {
		return t
	}
	v.add(field, "%q is not an RFC 3339 time or a date (examples: 2026-11-29T00:00:00Z, 2026-11-29)", truncateField(s))
	return time.Time{}
}

func truncateField(s string) string {
	if len(s) > 40 {
		return s[:40]
	}
	return s
}

// BillingUsageRow is one group of GET /api/v1/billing/usage. Rows are always
// split by kind; the other fields are set for the requested dimensions.
type BillingUsageRow struct {
	Period      string    `json:"period,omitempty"` // by day or month, in the billing time zone
	UserID      string    `json:"userId,omitempty"`
	UserName    string    `json:"userName,omitempty"`
	BillingCode string    `json:"billingCode,omitempty"`
	PodID       string    `json:"podId,omitempty"`
	PodName     string    `json:"podName,omitempty"`
	ClusterID   string    `json:"clusterId,omitempty"`
	ClusterName string    `json:"clusterName,omitempty"`
	Kind        PriceKind `json:"kind"`
	Model       GPUModel  `json:"model,omitempty"`
	Quantity    float64   `json:"quantity"` // GPU-hours (gpu) or GiB-months (disk)
	CostMicros  int64     `json:"costMicros"`
	Unpriced    bool      `json:"unpriced,omitempty"` // part of it had no price in effect (cost 0)
}

// BillingUsageResponse is the body of GET /api/v1/billing/usage.
type BillingUsageResponse struct {
	Currency        string            `json:"currency"`
	TimeZone        string            `json:"timeZone"`
	From            time.Time         `json:"from"`
	To              time.Time         `json:"to"`
	By              []BillingGroupBy  `json:"by"`
	Rows            []BillingUsageRow `json:"rows"`
	TotalCostMicros int64             `json:"totalCostMicros"`
}

// StatementLine is one user's month on a statement, in cents rounded half up.
type StatementLine struct {
	UserID      string `json:"userId"`
	UserName    string `json:"userName"`
	BillingCode string `json:"billingCode,omitempty"`
	GPUCents    int64  `json:"gpuCents"`
	DiskCents   int64  `json:"diskCents"`
	TotalCents  int64  `json:"totalCents"` // gpuCents + diskCents
	Unpriced    bool   `json:"unpriced,omitempty"`
}

// Statement is the body of GET /api/v1/billing/statements?month=YYYY-MM.
type Statement struct {
	Month      string          `json:"month"` // BillingMonthFormat, in the billing time zone
	Currency   string          `json:"currency"`
	TimeZone   string          `json:"timeZone"`
	Final      bool            `json:"final"` // the month has ended
	Users      []StatementLine `json:"users"`
	TotalCents int64           `json:"totalCents"`
}

// RoundMicrosToCents rounds micros half up (away from zero) to cents.
func RoundMicrosToCents(micros int64) int64 {
	if micros < 0 {
		return -RoundMicrosToCents(-micros)
	}
	return (micros + MicrosPerCent/2) / MicrosPerCent
}

// ParseMoneyMicros parses a non-negative decimal amount ("2.50", "0.1",
// "3") into micros exactly, without floating point. At most 6 decimals.
func ParseMoneyMicros(s string) (int64, error) {
	whole, frac, _ := strings.Cut(strings.TrimSpace(s), ".")
	if whole == "" && frac == "" {
		return 0, fmt.Errorf("%q is not an amount", s)
	}
	if len(frac) > 6 {
		return 0, fmt.Errorf("%q has more than 6 decimals", s)
	}
	for _, part := range []string{whole, frac} {
		for _, c := range part {
			if c < '0' || c > '9' {
				return 0, fmt.Errorf("%q is not an amount (digits and one dot only)", s)
			}
		}
	}
	if whole == "" {
		whole = "0"
	}
	w, err := strconv.ParseInt(whole, 10, 64)
	if err != nil || w > MaxPriceMicros/MicrosPerUnit {
		return 0, fmt.Errorf("%q is too large", s)
	}
	f := int64(0)
	if frac != "" {
		f, _ = strconv.ParseInt(frac+strings.Repeat("0", 6-len(frac)), 10, 64)
	}
	return w*MicrosPerUnit + f, nil
}

// FormatMicros formats micros as a decimal amount with at least 2 and at
// most 6 decimals: 2500000 → "2.50", 123 → "0.000123".
func FormatMicros(micros int64) string {
	sign := ""
	if micros < 0 {
		sign, micros = "-", -micros
	}
	s := strings.TrimRight(fmt.Sprintf("%06d", micros%MicrosPerUnit), "0")
	for len(s) < 2 {
		s += "0"
	}
	return fmt.Sprintf("%s%d.%s", sign, micros/MicrosPerUnit, s)
}

// FormatCents formats cents as a decimal amount: 1234 → "12.34".
func FormatCents(cents int64) string {
	sign := ""
	if cents < 0 {
		sign, cents = "-", -cents
	}
	return fmt.Sprintf("%s%d.%02d", sign, cents/100, cents%100)
}

// ValidBillingCode reports whether s is a valid billing code: at most
// MaxBillingCodeLen printable ASCII characters (empty clears it).
func ValidBillingCode(s string) bool {
	if len(s) > MaxBillingCodeLen {
		return false
	}
	for i := 0; i < len(s); i++ {
		if s[i] < 0x20 || s[i] > 0x7e {
			return false
		}
	}
	return true
}
