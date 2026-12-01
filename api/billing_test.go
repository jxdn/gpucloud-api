package api

import (
	"errors"
	"net/url"
	"testing"
	"time"
)

func fieldsOf(t *testing.T, err error) []string {
	t.Helper()
	if err == nil {
		return nil
	}
	var ve *ValidationError
	if !errors.As(err, &ve) {
		t.Fatalf("not a ValidationError: %v", err)
	}
	var out []string
	for _, f := range ve.Fields {
		out = append(out, f.Field)
	}
	return out
}

func TestSetPriceRequestValidate(t *testing.T) {
	now := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	past, future := now.Add(-time.Hour), now.Add(time.Hour)
	for _, tt := range []struct {
		name string
		req  SetPriceRequest
		want []string
	}{
		{"gpu", SetPriceRequest{Kind: PriceKindGPU, Model: GPUModelH100, PriceMicros: 2_500_000}, nil},
		{"disk later", SetPriceRequest{Kind: PriceKindDisk, PriceMicros: 100_000, EffectiveFrom: &future}, nil},
		{"free", SetPriceRequest{Kind: PriceKindDisk}, nil},
		{"gpu no model", SetPriceRequest{Kind: PriceKindGPU, PriceMicros: 1}, []string{"model"}},
		{"disk with model", SetPriceRequest{Kind: PriceKindDisk, Model: GPUModelA40}, []string{"model"}},
		{"bad kind", SetPriceRequest{Kind: "cpu"}, []string{"kind"}},
		{"negative", SetPriceRequest{Kind: PriceKindDisk, PriceMicros: -1}, []string{"priceMicros"}},
		{"too much", SetPriceRequest{Kind: PriceKindDisk, PriceMicros: MaxPriceMicros + 1}, []string{"priceMicros"}},
		{"past", SetPriceRequest{Kind: PriceKindDisk, EffectiveFrom: &past}, []string{"effectiveFrom"}},
	} {
		got := fieldsOf(t, tt.req.Validate(now))
		if len(got) != len(tt.want) || (len(got) > 0 && got[0] != tt.want[0]) {
			t.Errorf("%s: fields %v, want %v", tt.name, got, tt.want)
		}
	}
}

func TestParseBillingUsageQuery(t *testing.T) {
	sg, err := time.LoadLocation("Asia/Singapore")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 12, 1, 3, 0, 0, 0, time.UTC) // 11:00 in Singapore
	q, err := ParseBillingUsageQuery(url.Values{}, now, sg)
	if err != nil {
		t.Fatal(err)
	}
	if want := time.Date(2026, 12, 1, 0, 0, 0, 0, sg); !q.From.Equal(want) || !q.To.Equal(now) || len(q.By) != 1 || q.By[0] != BillingByMonth {
		t.Fatalf("defaults: %+v", q)
	}
	q, err = ParseBillingUsageQuery(url.Values{"from": {"2026-11-01"}, "to": {"2026-12-01T00:00:00Z"}, "by": {"day, user"},
		"kind": {"gpu"}, "user": {"u-abcdefghij"}}, now, sg)
	if err != nil {
		t.Fatal(err)
	}
	if !q.From.Equal(time.Date(2026, 10, 31, 16, 0, 0, 0, time.UTC)) || !q.Has(BillingByDay) || !q.Has(BillingByUser) || q.Kind != PriceKindGPU {
		t.Fatalf("parsed: %+v", q)
	}
	back, err := ParseBillingUsageQuery(q.Values(), now, sg)
	if err != nil || !back.From.Equal(q.From) || !back.To.Equal(q.To) || len(back.By) != 2 || back.UserID != q.UserID {
		t.Fatalf("round trip: %+v %v", back, err)
	}
	for _, bad := range []url.Values{
		{"by": {"day,month"}}, {"by": {"node"}}, {"by": {"user,user"}}, {"kind": {"cpu"}}, {"user": {"alice"}},
		{"from": {"yesterday"}}, {"from": {"2026-12-02"}}, {"from": {"2024-01-01"}}, {"kind": {"gpu", "disk"}},
	} {
		if _, err := ParseBillingUsageQuery(bad, now, sg); err == nil {
			t.Errorf("%v: want an error", bad)
		}
	}
}

func TestMoney(t *testing.T) {
	for in, want := range map[string]int64{"2.50": 2_500_000, "0.1": 100_000, "3": 3_000_000, ".5": 500_000, "0.000001": 1, "1000000": MaxPriceMicros} {
		if got, err := ParseMoneyMicros(in); err != nil || got != want {
			t.Errorf("ParseMoneyMicros(%q) = %d, %v; want %d", in, got, err, want)
		}
	}
	for _, in := range []string{"", ".", "-1", "1.2.3", "1e3", "0.0000001", "1,5", "1000001", "99999999999999999999"} {
		if _, err := ParseMoneyMicros(in); err == nil {
			t.Errorf("ParseMoneyMicros(%q): want an error", in)
		}
	}
	for in, want := range map[int64]string{2_500_000: "2.50", 123: "0.000123", 0: "0.00", -1_250_000: "-1.25", 12_345_678: "12.345678"} {
		if got := FormatMicros(in); got != want {
			t.Errorf("FormatMicros(%d) = %q, want %q", in, got, want)
		}
	}
	for in, want := range map[int64]int64{4_999: 0, 5_000: 1, 14_999: 1, 15_000: 2, -5_000: -1, 0: 0} {
		if got := RoundMicrosToCents(in); got != want {
			t.Errorf("RoundMicrosToCents(%d) = %d, want %d", in, got, want)
		}
	}
	if FormatCents(1234) != "12.34" || FormatCents(5) != "0.05" || FormatCents(-150) != "-1.50" {
		t.Error("FormatCents")
	}
}

func TestBillingCode(t *testing.T) {
	long := make([]byte, MaxBillingCodeLen+1)
	for i := range long {
		long[i] = 'a'
	}
	for s, want := range map[string]bool{"": true, "CS-2026/ABC 01": true, string(long[:MaxBillingCodeLen]): true, string(long): false, "tab\t": false, "é": false} {
		if ValidBillingCode(s) != want {
			t.Errorf("ValidBillingCode(%q) != %v", s, want)
		}
	}
	code, bad := "CS-1", "x\n"
	if err := (UpdateUserRequest{BillingCode: &code}).Validate(); err != nil {
		t.Error(err)
	}
	if got := fieldsOf(t, UpdateUserRequest{BillingCode: &bad}.Validate()); len(got) != 1 || got[0] != "billingCode" {
		t.Errorf("bad code: %v", got)
	}
}

func TestBillingJSON(t *testing.T) {
	at := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	roundTrip(t, BillingPrice{ID: 1, Kind: PriceKindGPU, Model: GPUModelH100, PriceMicros: 2_500_000, EffectiveFrom: at, CreatedBy: "local:admin", CreatedAt: at},
		`{"id":1,"kind":"gpu","model":"H100","priceMicros":2500000,"effectiveFrom":"2026-12-01T00:00:00Z","createdBy":"local:admin","createdAt":"2026-12-01T00:00:00Z"}`)
	roundTrip(t, StatementLine{UserID: "u-abcdefghij", UserName: "local:alice", GPUCents: 250, DiskCents: 3, TotalCents: 253, Unpriced: true},
		`{"userId":"u-abcdefghij","userName":"local:alice","gpuCents":250,"diskCents":3,"totalCents":253,"unpriced":true}`)
	roundTrip(t, BillingUsageRow{Period: "2026-12", Kind: PriceKindDisk, Quantity: 0.5, CostMicros: 50_000},
		`{"period":"2026-12","kind":"disk","quantity":0.5,"costMicros":50000}`)
}
