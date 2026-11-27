package api

import (
	"errors"
	"fmt"
	"strings"
	"testing"
)

// Catalog used by the tests, mirroring spec 09 §8.1.
var testRuntimes = []Runtime{
	{ID: RuntimeVLLM, RequiresGPU: true, DefaultGPUs: 1},
	{ID: RuntimeLlamaCPP, RequiresGPU: false, DefaultGPUs: 0},
	{ID: RuntimeMock, RequiresGPU: false, DefaultGPUs: 0},
}

func intp(i int) *int { return &i }

func validInference() CreateInferenceRequest {
	return CreateInferenceRequest{
		ClusterID: "c-k3jax2m4pq",
		Name:      "qwen-small",
		Runtime:   RuntimeMock,
		Model:     "anything",
	}
}

func TestValidName(t *testing.T) {
	tests := []struct {
		in   string
		want bool
	}{
		{"a", true},
		{"edge-1", true},
		{"0", true},
		{"a" + strings.Repeat("b", 30) + "c", true},  // 32 chars
		{"a" + strings.Repeat("b", 31) + "c", false}, // 33 chars
		{"", false},
		{"-edge", false},
		{"edge-", false},
		{"Edge", false},
		{"edge_1", false},
		{"edge.1", false},
		{"edge 1", false},
	}
	for _, tt := range tests {
		if got := ValidName(tt.in); got != tt.want {
			t.Errorf("ValidName(%q) = %v, want %v", tt.in, got, tt.want)
		}
	}
}

func TestCreateClusterRequestValidate(t *testing.T) {
	if err := (CreateClusterRequest{Name: "edge-1"}).Validate(); err != nil {
		t.Fatalf("valid name rejected: %v", err)
	}
	err := (CreateClusterRequest{Name: "Edge_1"}).Validate()
	assertFieldErrors(t, err, "name")
}

func TestCreateInferenceRequestValidate(t *testing.T) {
	tests := []struct {
		name       string
		mutate     func(r *CreateInferenceRequest)
		wantFields []string // empty = valid
	}{
		{"minimal valid", func(*CreateInferenceRequest) {}, nil},

		// clusterId (existence is checked by the hub)
		{"clusterId missing", func(r *CreateInferenceRequest) { r.ClusterID = "" }, []string{"clusterId"}},

		// name
		{"name invalid", func(r *CreateInferenceRequest) { r.Name = "Bad_Name" }, []string{"name"}},
		{"name too long", func(r *CreateInferenceRequest) { r.Name = strings.Repeat("a", 33) }, []string{"name"}},
		{"name max length", func(r *CreateInferenceRequest) { r.Name = strings.Repeat("a", 32) }, nil},

		// runtime
		{"runtime unknown", func(r *CreateInferenceRequest) { r.Runtime = "tgi" }, []string{"runtime"}},
		{"runtime empty", func(r *CreateInferenceRequest) { r.Runtime = "" }, []string{"runtime"}},

		// model
		{"model empty", func(r *CreateInferenceRequest) { r.Model = "" }, []string{"model"}},
		{"model too long", func(r *CreateInferenceRequest) { r.Model = strings.Repeat("m", 257) }, []string{"model"}},
		{"model max length", func(r *CreateInferenceRequest) { r.Model = strings.Repeat("m", 256) }, nil},
		{"model whitespace", func(r *CreateInferenceRequest) { r.Model = "Qwen/Qwen 2.5" }, []string{"model"}},
		{"model tab", func(r *CreateInferenceRequest) { r.Model = "a\tb" }, []string{"model"}},
		{"llamacpp model valid", func(r *CreateInferenceRequest) {
			r.Runtime = RuntimeLlamaCPP
			r.Model = "Qwen/Qwen2.5-0.5B-Instruct-GGUF:qwen2.5-0.5b-instruct-q4_k_m.gguf"
		}, nil},
		{"llamacpp model missing file", func(r *CreateInferenceRequest) {
			r.Runtime = RuntimeLlamaCPP
			r.Model = "Qwen/Qwen2.5-0.5B-Instruct-GGUF"
		}, []string{"model"}},
		{"llamacpp model not gguf", func(r *CreateInferenceRequest) {
			r.Runtime = RuntimeLlamaCPP
			r.Model = "Qwen/Qwen2.5-0.5B-Instruct-GGUF:model.bin"
		}, []string{"model"}},
		{"llamacpp model no owner", func(r *CreateInferenceRequest) {
			r.Runtime = RuntimeLlamaCPP
			r.Model = "Qwen2.5-GGUF:model.gguf"
		}, []string{"model"}},
		{"vllm model has no format rule", func(r *CreateInferenceRequest) {
			r.Runtime = RuntimeVLLM
			r.Model = "Qwen/Qwen2.5-1.5B-Instruct"
		}, nil},

		// gpus
		{"gpus zero on cpu runtime", func(r *CreateInferenceRequest) { r.GPUs = intp(0) }, nil},
		{"gpus max", func(r *CreateInferenceRequest) { r.GPUs = intp(8) }, nil},
		{"gpus negative", func(r *CreateInferenceRequest) { r.GPUs = intp(-1) }, []string{"gpus"}},
		{"gpus too many", func(r *CreateInferenceRequest) { r.GPUs = intp(9) }, []string{"gpus"}},
		{"vllm default gpus ok", func(r *CreateInferenceRequest) { r.Runtime = RuntimeVLLM }, nil},
		{"vllm zero gpus", func(r *CreateInferenceRequest) {
			r.Runtime = RuntimeVLLM
			r.GPUs = intp(0)
		}, []string{"gpus"}},

		// replicas
		{"replicas min", func(r *CreateInferenceRequest) { r.Replicas = intp(1) }, nil},
		{"replicas max", func(r *CreateInferenceRequest) { r.Replicas = intp(4) }, nil},
		{"replicas zero", func(r *CreateInferenceRequest) { r.Replicas = intp(0) }, []string{"replicas"}},
		{"replicas too many", func(r *CreateInferenceRequest) { r.Replicas = intp(5) }, []string{"replicas"}},

		// cpu / memory
		{"cpu and memory valid", func(r *CreateInferenceRequest) {
			r.CPU = "500m"
			r.Memory = "16Gi"
		}, nil},
		{"cpu invalid", func(r *CreateInferenceRequest) { r.CPU = "four" }, []string{"cpu"}},
		{"memory invalid", func(r *CreateInferenceRequest) { r.Memory = "16 GB" }, []string{"memory"}},

		// extraArgs
		{"extraArgs max items", func(r *CreateInferenceRequest) { r.ExtraArgs = make([]string, 32) }, nil},
		{"extraArgs too many", func(r *CreateInferenceRequest) { r.ExtraArgs = make([]string, 33) }, []string{"extraArgs"}},
		{"extraArg too long", func(r *CreateInferenceRequest) {
			r.ExtraArgs = []string{"--ok", strings.Repeat("x", 257)}
		}, []string{"extraArgs[1]"}},

		// env
		{"env valid", func(r *CreateInferenceRequest) {
			r.Env = map[string]string{"HF_TOKEN": "x", "_DEBUG": "1", "a1": strings.Repeat("v", 4096)}
		}, nil},
		{"env key starts with digit", func(r *CreateInferenceRequest) { r.Env = map[string]string{"1BAD": "x"} }, []string{"env"}},
		{"env key with dash", func(r *CreateInferenceRequest) { r.Env = map[string]string{"BAD-KEY": "x"} }, []string{"env"}},
		{"env value too long", func(r *CreateInferenceRequest) {
			r.Env = map[string]string{"BIG": strings.Repeat("v", 4097)}
		}, []string{"env.BIG"}},
		{"env too many entries", func(r *CreateInferenceRequest) {
			r.Env = map[string]string{}
			for i := range 33 {
				r.Env[fmt.Sprintf("K%d", i)] = "v"
			}
		}, []string{"env"}},

		// all errors reported at once
		{"several errors at once", func(r *CreateInferenceRequest) {
			r.ClusterID = ""
			r.Name = "-"
			r.Model = ""
			r.Replicas = intp(9)
		}, []string{"clusterId", "name", "model", "replicas"}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := validInference()
			tt.mutate(&r)
			err := r.Validate(testRuntimes)
			if len(tt.wantFields) == 0 {
				if err != nil {
					t.Fatalf("expected valid, got: %v", err)
				}
				return
			}
			assertFieldErrors(t, err, tt.wantFields...)
		})
	}
}

func TestMockOnlyWhenCatalogHasIt(t *testing.T) {
	r := validInference() // runtime mock
	withoutMock := testRuntimes[:2]
	err := r.Validate(withoutMock)
	assertFieldErrors(t, err, "runtime")
	if !strings.Contains(err.Error(), "available: vllm, llamacpp") {
		t.Fatalf("error should list the available runtimes, got %q", err)
	}
}

func TestErrorMessageJoinsWithSemicolon(t *testing.T) {
	r := validInference()
	r.Name = ""
	r.Model = ""
	err := r.Validate(testRuntimes)
	if err == nil || !strings.Contains(err.Error(), "; ") {
		t.Fatalf("expected joined errors, got %v", err)
	}
	if !strings.HasPrefix(err.Error(), "name: ") {
		t.Fatalf("errors should be in field order, got %q", err)
	}
}

func TestEffectiveDefaults(t *testing.T) {
	r := validInference()
	vllm := testRuntimes[0]
	if got := r.EffectiveGPUs(vllm); got != 1 {
		t.Fatalf("EffectiveGPUs default = %d, want 1", got)
	}
	if got := r.EffectiveReplicas(); got != 1 {
		t.Fatalf("EffectiveReplicas default = %d, want 1", got)
	}
	r.GPUs, r.Replicas = intp(4), intp(3)
	if r.EffectiveGPUs(vllm) != 4 || r.EffectiveReplicas() != 3 {
		t.Fatal("explicit values must win over defaults")
	}
}

func TestSplitLlamaCPPModel(t *testing.T) {
	repo, file, ok := SplitLlamaCPPModel("Qwen/Qwen2.5-0.5B-Instruct-GGUF:qwen2.5-0.5b-instruct-q4_k_m.gguf")
	if !ok || repo != "Qwen/Qwen2.5-0.5B-Instruct-GGUF" || file != "qwen2.5-0.5b-instruct-q4_k_m.gguf" {
		t.Fatalf("got %q %q %v", repo, file, ok)
	}
	for _, bad := range []string{"", ":", "a/b:", "a/b:.gguf", "/b:x.gguf", "a/:x.gguf", "a/b/c:x.gguf", "a/b:dir/x.gguf"} {
		if _, _, ok := SplitLlamaCPPModel(bad); ok {
			t.Errorf("SplitLlamaCPPModel(%q) accepted", bad)
		}
	}
}

// assertFieldErrors checks err is a *ValidationError with exactly these fields, in order.
func assertFieldErrors(t *testing.T, err error, fields ...string) {
	t.Helper()
	var ve *ValidationError
	if !errors.As(err, &ve) {
		t.Fatalf("expected *ValidationError for %v, got %v", fields, err)
	}
	got := make([]string, len(ve.Fields))
	for i, f := range ve.Fields {
		got[i] = f.Field
	}
	if strings.Join(got, ",") != strings.Join(fields, ",") {
		t.Fatalf("field errors = %v, want %v (message: %s)", got, fields, err)
	}
}
