package api

import (
	"fmt"
	"strconv"
	"strings"
)

// GPUModel is a GPU model that GPU pods are offered on (spec 13 §1.2, D9).
type GPUModel string

// The offered GPU models (spec 13 §1.2). Nodes with any other GPU are left
// out of offers.
const (
	GPUModelA40  GPUModel = "A40"
	GPUModelH100 GPUModel = "H100"
	GPUModelH200 GPUModel = "H200"
	GPUModelB200 GPUModel = "B200"
	// The RTX 6000 family (workstation/server cards; one model per
	// generation, since memory and CUDA needs differ).
	GPUModelRTXA6000   GPUModel = "RTXA6000"   // RTX A6000, Ampere, 48 GB: NVIDIA-RTX-A6000
	GPUModelRTX6000Ada GPUModel = "RTX6000Ada" // RTX 6000 Ada Generation, 48 GB: NVIDIA-RTX-6000-Ada-Generation
	GPUModelRTXPRO6000 GPUModel = "RTXPRO6000" // RTX PRO 6000 Blackwell, 96 GB: NVIDIA-RTX-PRO-6000-Blackwell-*
)

// OfferedGPUModels returns the offered models, in the order offers list them.
// The slice is a fresh copy.
func OfferedGPUModels() []GPUModel {
	return []GPUModel{GPUModelA40, GPUModelH100, GPUModelH200, GPUModelB200,
		GPUModelRTXA6000, GPUModelRTX6000Ada, GPUModelRTXPRO6000}
}

// Valid reports whether m is an offered model (exact, as the API spells it).
func (m GPUModel) Valid() bool {
	switch m {
	case GPUModelA40, GPUModelH100, GPUModelH200, GPUModelB200,
		GPUModelRTXA6000, GPUModelRTX6000Ada, GPUModelRTXPRO6000:
		return true
	}
	return false
}

// ModelMinCUDA is the lowest CUDA version (the most the node's driver
// supports) a node of model m needs to be offered (spec 13 §1.2): 12.8 for
// Blackwell (B200, RTX PRO 6000), 12.4 for the others; 0.0 for a model not offered.
// CUDAVersion{major, minor} compares it with AtLeast.
func ModelMinCUDA(m GPUModel) (major, minor int) {
	switch m {
	case GPUModelB200, GPUModelRTXPRO6000:
		return 12, 8
	case GPUModelA40, GPUModelH100, GPUModelH200, GPUModelRTXA6000, GPUModelRTX6000Ada:
		return 12, 4
	}
	return 0, 0
}

// ModelForProduct maps a GFD nvidia.com/gpu.product label value to an
// offered model (spec 13 §1.2): strip a leading "NVIDIA-" and a trailing
// "-SHARED"; refuse MIG slices (any "-MIG-"); split on "-"; the first token
// must equal a model, ignoring case. Not a substring match: NVIDIA-RTX-A4000
// and NVIDIA-GH200-480GB are not offered. variant is the remaining non-empty
// tokens joined with spaces ("80GB HBM3", "PCIe", "NVL"; "" for none).
func ModelForProduct(product string) (m GPUModel, variant string, ok bool) {
	p := product
	if len(p) >= len("NVIDIA-") && strings.EqualFold(p[:len("NVIDIA-")], "NVIDIA-") {
		p = p[len("NVIDIA-"):]
	}
	if n := len(p) - len("-SHARED"); n >= 0 && strings.EqualFold(p[n:], "-SHARED") {
		p = p[:n]
	}
	if strings.Contains(strings.ToUpper(p), "-MIG-") {
		return "", "", false
	}
	if m, variant, ok := rtx6000ForProduct(p); ok {
		return m, variant, true
	}
	first, rest, _ := strings.Cut(p, "-")
	for _, model := range OfferedGPUModels() {
		if strings.EqualFold(first, string(model)) {
			// Empty tokens ("H100--PCIe") don't add spaces to the variant.
			return model, strings.Join(strings.FieldsFunc(rest, func(r rune) bool { return r == '-' }), " "), true
		}
	}
	return "", "", false
}

// rtx6000ForProduct matches the RTX 6000 family, whose product names start
// with "RTX" (p has no "NVIDIA-" or "-SHARED"): RTX-A6000, RTX-6000-Ada-Generation
// and RTX-PRO-6000-Blackwell-*. Other RTX cards (RTX-A4000, ...) don't match.
func rtx6000ForProduct(p string) (GPUModel, string, bool) {
	if p == "" || p[0] == '-' {
		return "", "", false
	}
	toks := strings.FieldsFunc(p, func(r rune) bool { return r == '-' })
	is := func(i int, w string) bool { return len(toks) > i && strings.EqualFold(toks[i], w) }
	rest := func(i int) string {
		if i >= len(toks) {
			return ""
		}
		return strings.Join(toks[i:], " ")
	}
	switch {
	case is(0, "RTX") && is(1, "PRO") && is(2, "6000"):
		return GPUModelRTXPRO6000, rest(3), true
	case is(0, "RTX") && is(1, "6000") && is(2, "Ada"):
		if is(3, "Generation") {
			return GPUModelRTX6000Ada, rest(4), true
		}
		return GPUModelRTX6000Ada, rest(3), true
	case is(0, "RTX") && is(1, "A6000"):
		return GPUModelRTXA6000, rest(2), true
	}
	return "", "", false
}

// CUDAVersion is a CUDA major.minor version. Compare with AtLeast: 12.10 is
// later than 12.4.
type CUDAVersion struct {
	Major int `json:"major"`
	Minor int `json:"minor"`
}

// ParseCUDAVersion parses "major.minor" ("12.4", "12.10"). Both parts are
// required, decimal and at most 3 digits.
func ParseCUDAVersion(s string) (CUDAVersion, error) {
	maj, min, ok := strings.Cut(s, ".")
	if !ok {
		return CUDAVersion{}, fmt.Errorf("CUDA version %q: want major.minor, e.g. 12.4", s)
	}
	a, errA := parseSmallUint(maj)
	b, errB := parseSmallUint(min)
	if errA != nil || errB != nil {
		return CUDAVersion{}, fmt.Errorf("CUDA version %q: want major.minor, e.g. 12.4", s)
	}
	return CUDAVersion{a, b}, nil
}

// parseSmallUint parses 1 to 3 decimal digits.
func parseSmallUint(s string) (int, error) {
	if len(s) == 0 || len(s) > 3 {
		return 0, strconv.ErrSyntax
	}
	for _, c := range s {
		if c < '0' || c > '9' {
			return 0, strconv.ErrSyntax
		}
	}
	return strconv.Atoi(s)
}

// String returns "major.minor".
func (v CUDAVersion) String() string { return fmt.Sprintf("%d.%d", v.Major, v.Minor) }

// IsZero reports whether v is unset ({0, 0}).
func (v CUDAVersion) IsZero() bool { return v == CUDAVersion{} }

// AtLeast reports whether v ≥ o, comparing major then minor as integers.
func (v CUDAVersion) AtLeast(o CUDAVersion) bool {
	if v.Major != o.Major {
		return v.Major > o.Major
	}
	return v.Minor >= o.Minor
}
