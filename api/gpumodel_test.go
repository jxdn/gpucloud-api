package api

import (
	"slices"
	"testing"
)

// Spec 13 §1.2: the first token after NVIDIA- is the model. Not a
// substring match, no MIG slices.
func TestModelForProduct(t *testing.T) {
	tests := []struct {
		in      string
		model   GPUModel
		variant string
		ok      bool
	}{
		{"NVIDIA-A40", GPUModelA40, "", true},
		{"NVIDIA-H100-80GB-HBM3", GPUModelH100, "80GB HBM3", true},
		{"NVIDIA-H100-PCIe", GPUModelH100, "PCIe", true},
		{"NVIDIA-H100-NVL", GPUModelH100, "NVL", true},
		{"NVIDIA-H200", GPUModelH200, "", true},
		{"NVIDIA-H200-NVL", GPUModelH200, "NVL", true},
		{"NVIDIA-B200", GPUModelB200, "", true},
		{"NVIDIA-H100-80GB-HBM3-SHARED", GPUModelH100, "80GB HBM3", true},
		{"nvidia-h100-pcie", GPUModelH100, "pcie", true},
		{"A40", GPUModelA40, "", true},
		{"NVIDIA-A40-SHARED", GPUModelA40, "", true},
		{"H100--PCIe", GPUModelH100, "PCIe", true},
		{"NVIDIA-H100--80GB---HBM3-", GPUModelH100, "80GB HBM3", true},
		{"NVIDIA-H100-", GPUModelH100, "", true},
		{"-H100", "", "", false}, // the first token is empty, not H100
		{"NVIDIA--H100", "", "", false},

		{"NVIDIA-RTX-A6000", GPUModelRTXA6000, "", true},
		{"NVIDIA-RTX-A6000-SHARED", GPUModelRTXA6000, "", true},
		{"NVIDIA-RTX-6000-Ada-Generation", GPUModelRTX6000Ada, "", true},
		{"nvidia-rtx-6000-ada-generation", GPUModelRTX6000Ada, "", true},
		{"NVIDIA-RTX-PRO-6000-Blackwell-Server-Edition", GPUModelRTXPRO6000, "Blackwell Server Edition", true},
		{"NVIDIA-RTX-PRO-6000-Blackwell-Workstation-Edition", GPUModelRTXPRO6000, "Blackwell Workstation Edition", true},
		{"NVIDIA-RTX-PRO-6000-Blackwell-Max-Q-Workstation-Edition", GPUModelRTXPRO6000, "Blackwell Max Q Workstation Edition", true},
		{"Quadro-RTX-6000", "", "", false}, // Turing, not offered
		{"NVIDIA-RTX-A5000", "", "", false},
		{"NVIDIA-RTX-4000-Ada-Generation", "", "", false},
		{"NVIDIA-RTX-A4000", "", "", false},
		{"NVIDIA-GH200-480GB", "", "", false},
		{"NVIDIA-H100-80GB-HBM3-MIG-1g.10gb", "", "", false},
		{"NVIDIA-H100-MIG-1g.10gb-SHARED", "", "", false},
		{"NVIDIA-A100-SXM4-80GB", "", "", false},
		{"Tesla-T4", "", "", false},
		{"", "", "", false},
		{"NVIDIA-", "", "", false},
		{"-SHARED", "", "", false},
		{"NVIDIA-A400", "", "", false},
		{"NVIDIA-H1000", "", "", false},
		{"NVIDIA A40", "", "", false},
	}
	for _, tt := range tests {
		m, variant, ok := ModelForProduct(tt.in)
		if ok != tt.ok || m != tt.model || variant != tt.variant {
			t.Errorf("ModelForProduct(%q) = %q, %q, %v; want %q, %q, %v", tt.in, m, variant, ok, tt.model, tt.variant, tt.ok)
		}
	}
}

func TestOfferedGPUModels(t *testing.T) {
	want := []GPUModel{GPUModelA40, GPUModelH100, GPUModelH200, GPUModelB200,
		GPUModelRTXA6000, GPUModelRTX6000Ada, GPUModelRTXPRO6000}
	got := OfferedGPUModels()
	if !slices.Equal(got, want) {
		t.Fatalf("OfferedGPUModels() = %v", got)
	}
	got[0] = "X"
	if OfferedGPUModels()[0] != GPUModelA40 {
		t.Fatal("must return a copy")
	}
	for _, m := range want {
		if !m.Valid() {
			t.Errorf("%s should be valid", m)
		}
	}
	for _, m := range []GPUModel{"", "a40", "A100", "GH200"} {
		if m.Valid() {
			t.Errorf("%q should be invalid", m)
		}
	}
}

func TestModelMinCUDA(t *testing.T) {
	for m, want := range map[GPUModel]CUDAVersion{
		GPUModelA40: {12, 4}, GPUModelH100: {12, 4}, GPUModelH200: {12, 4}, GPUModelB200: {12, 8}, "A100": {},
		GPUModelRTXA6000: {12, 4}, GPUModelRTX6000Ada: {12, 4}, GPUModelRTXPRO6000: {12, 8},
	} {
		maj, min := ModelMinCUDA(m)
		if (CUDAVersion{maj, min}) != want {
			t.Errorf("ModelMinCUDA(%s) = %d.%d, want %s", m, maj, min, want)
		}
	}
}

func TestCUDAVersion(t *testing.T) {
	for in, want := range map[string]CUDAVersion{"12.4": {12, 4}, "12.10": {12, 10}, "11.8": {11, 8}, "0.0": {}, "13.0": {13, 0}} {
		got, err := ParseCUDAVersion(in)
		if err != nil || got != want {
			t.Errorf("ParseCUDAVersion(%q) = %v, %v; want %v", in, got, err, want)
		}
		if got.String() != in {
			t.Errorf("%v.String() = %q, want %q", got, got.String(), in)
		}
	}
	for _, in := range []string{"", "12", "12.", ".4", "12.4.1", "v12.4", "12.x", "-1.2", "12.+4", " 12.4", "1234.1", "12.4 "} {
		if _, err := ParseCUDAVersion(in); err == nil {
			t.Errorf("ParseCUDAVersion(%q) should fail", in)
		}
	}

	v := func(maj, min int) CUDAVersion { return CUDAVersion{maj, min} }
	tests := []struct {
		a, b CUDAVersion
		want bool
	}{
		{v(12, 10), v(12, 4), true}, // integers, not strings
		{v(12, 4), v(12, 10), false},
		{v(12, 4), v(12, 4), true},
		{v(13, 0), v(12, 8), true},
		{v(12, 8), v(13, 0), false},
		{v(11, 9), v(12, 0), false},
		{v(12, 0), CUDAVersion{}, true},
	}
	for _, tt := range tests {
		if got := tt.a.AtLeast(tt.b); got != tt.want {
			t.Errorf("%s.AtLeast(%s) = %v", tt.a, tt.b, got)
		}
	}
	if !(CUDAVersion{}).IsZero() || v(0, 1).IsZero() {
		t.Error("IsZero")
	}
}
