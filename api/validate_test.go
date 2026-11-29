package api

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/jxdn/gpucloud-api/ids"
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
		{"model leading dash", func(r *CreateInferenceRequest) { r.Model = "--help" }, []string{"model"}},
		{"model single dash", func(r *CreateInferenceRequest) { r.Model = "-" }, []string{"model"}},
		{"vllm model leading dash", func(r *CreateInferenceRequest) {
			r.Runtime = RuntimeVLLM
			r.Model = "-Qwen/Qwen2.5-1.5B-Instruct"
		}, []string{"model"}},
		{"model inner dash ok", func(r *CreateInferenceRequest) { r.Model = "a-b--c" }, nil},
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

// ---------- Auth ----------

func rolep(r Role) *Role { return &r }
func boolp(b bool) *bool { return &b }

func TestRoleValid(t *testing.T) {
	for _, r := range Roles {
		if !r.Valid() {
			t.Errorf("%q should be valid", r)
		}
	}
	if len(Roles) != 4 || !RoleUser.Valid() {
		t.Errorf("Roles = %v, want admin, operator, user, viewer", Roles)
	}
	for _, r := range []Role{"", "Admin", "root", "admins", " viewer", "User", "users"} {
		if r.Valid() {
			t.Errorf("%q should be invalid", r)
		}
	}
}

func TestValidUsername(t *testing.T) {
	tests := []struct {
		in   string
		want bool
	}{
		{"admin", true},
		{"a", true},
		{"0", true},
		{"alice.tan", true},
		{"bob_2", true},
		{"e0123456", true},
		{"x-y", true},
		{strings.Repeat("a", 64), true},
		{strings.Repeat("a", 65), false},
		{"", false},
		{"Admin", false},
		{".alice", false},
		{"alice.", false},
		{"-bob", false},
		{"bob_", false},
		{"al ice", false},
		{"alice@example.com", false},
		{"hub:admins", false},
		{"*", false},
		{"alice\x00", false},
		{"ålice", false},
	}
	for _, tt := range tests {
		if got := ValidUsername(tt.in); got != tt.want {
			t.Errorf("ValidUsername(%q) = %v, want %v", tt.in, got, tt.want)
		}
	}
}

func TestNormalizeUsername(t *testing.T) {
	for in, want := range map[string]string{"Admin": "admin", "  Alice.Tan ": "alice.tan", "bob": "bob", "": ""} {
		if got := NormalizeUsername(in); got != want {
			t.Errorf("NormalizeUsername(%q) = %q, want %q", in, got, want)
		}
	}
	if !ValidUsername(NormalizeUsername(" Admin ")) {
		t.Error("a normalised mixed-case username should validate")
	}
}

func TestCreateUserRequestValidate(t *testing.T) {
	valid := func() CreateUserRequest {
		return CreateUserRequest{Username: "operator1", Role: RoleOperator}
	}
	tests := []struct {
		name       string
		mutate     func(r *CreateUserRequest)
		wantFields []string
	}{
		{"minimal valid", func(*CreateUserRequest) {}, nil},
		{"all fields", func(r *CreateUserRequest) {
			r.DisplayName = "Operator One"
			r.Email = "op1@example.com"
			r.TemporaryPassword = "anything, policy is the hub's job"
		}, nil},
		{"username empty", func(r *CreateUserRequest) { r.Username = "" }, []string{"username"}},
		{"username uppercase", func(r *CreateUserRequest) { r.Username = "Operator1" }, []string{"username"}},
		{"username too long", func(r *CreateUserRequest) { r.Username = strings.Repeat("a", 65) }, []string{"username"}},
		{"role empty", func(r *CreateUserRequest) { r.Role = "" }, []string{"role"}},
		{"role unknown", func(r *CreateUserRequest) { r.Role = "superuser" }, []string{"role"}},
		{"role user", func(r *CreateUserRequest) { r.Role = RoleUser }, nil},
		{"displayName max", func(r *CreateUserRequest) { r.DisplayName = strings.Repeat("d", 128) }, nil},
		{"displayName too long", func(r *CreateUserRequest) { r.DisplayName = strings.Repeat("d", 129) }, []string{"displayName"}},
		{"displayName control char", func(r *CreateUserRequest) { r.DisplayName = "a\nb" }, []string{"displayName"}},
		{"email invalid", func(r *CreateUserRequest) { r.Email = "not-an-email" }, []string{"email"}},
		{"email with display name", func(r *CreateUserRequest) { r.Email = "Op <op@example.com>" }, []string{"email"}},
		{"email too long", func(r *CreateUserRequest) { r.Email = strings.Repeat("e", 250) + "@x.io" }, []string{"email"}},
		{"several errors at once", func(r *CreateUserRequest) {
			r.Username = "-"
			r.Email = "x"
			r.Role = "root"
		}, []string{"username", "email", "role"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := valid()
			tt.mutate(&r)
			err := r.Validate()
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

func TestUpdateUserRequestValidate(t *testing.T) {
	tests := []struct {
		name       string
		req        UpdateUserRequest
		wantFields []string
	}{
		{"role only", UpdateUserRequest{Role: rolep(RoleViewer)}, nil},
		{"role user", UpdateUserRequest{Role: rolep(RoleUser)}, nil},
		{"disabled only", UpdateUserRequest{Disabled: boolp(true)}, nil},
		{"enable", UpdateUserRequest{Disabled: boolp(false)}, nil},
		{"both", UpdateUserRequest{Role: rolep(RoleAdmin), Disabled: boolp(false)}, nil},
		{"empty", UpdateUserRequest{}, []string{"role"}},
		{"role invalid", UpdateUserRequest{Role: rolep("owner")}, []string{"role"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := tt.req.Validate()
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

func TestCreateTokenRequestValidate(t *testing.T) {
	tests := []struct {
		name       string
		req        CreateTokenRequest
		wantFields []string
	}{
		{"name only", CreateTokenRequest{Name: "ci"}, nil},
		{"hubctl style name", CreateTokenRequest{Name: "hubctl@my-laptop.local", ExpiresIn: "720h"}, nil},
		{"name with inner space", CreateTokenRequest{Name: "my token"}, nil},
		{"name max", CreateTokenRequest{Name: strings.Repeat("n", 64)}, nil},
		{"name missing", CreateTokenRequest{}, []string{"name"}},
		{"name blank", CreateTokenRequest{Name: "   "}, []string{"name"}},
		{"name padded", CreateTokenRequest{Name: " ci"}, []string{"name"}},
		{"name too long", CreateTokenRequest{Name: strings.Repeat("n", 65)}, []string{"name"}},
		{"name control char", CreateTokenRequest{Name: "c\ti"}, []string{"name"}},
		{"expiresIn minutes", CreateTokenRequest{Name: "ci", ExpiresIn: "90m"}, nil},
		{"expiresIn not a duration", CreateTokenRequest{Name: "ci", ExpiresIn: "30d"}, []string{"expiresIn"}},
		{"expiresIn zero means no expiry", CreateTokenRequest{Name: "ci", ExpiresIn: "0"}, nil},
		{"expiresIn one year", CreateTokenRequest{Name: "ci", ExpiresIn: "8760h"}, nil},
		{"expiresIn over a year", CreateTokenRequest{Name: "ci", ExpiresIn: "8761h"}, []string{"expiresIn"}},
		{"expiresIn negative", CreateTokenRequest{Name: "ci", ExpiresIn: "-1h"}, []string{"expiresIn"}},
		{"both bad", CreateTokenRequest{ExpiresIn: "soon"}, []string{"name", "expiresIn"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := tt.req.Validate()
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

func TestCreateTokenWithPasswordRequestValidate(t *testing.T) {
	// Credentials are never validation errors: an empty password must reach the
	// login code and come back as 401 invalid_credentials.
	r := CreateTokenWithPasswordRequest{TokenName: "hubctl@host"}
	if err := r.Validate(); err != nil {
		t.Fatalf("empty credentials must not fail validation: %v", err)
	}
	r = CreateTokenWithPasswordRequest{ExpiresIn: "1y"}
	assertFieldErrors(t, r.Validate(), "tokenName", "expiresIn")
}

func TestAgentStatusValidate(t *testing.T) {
	long := strings.Repeat("v", MaxAgentVersionLen+1)
	tests := []struct {
		name string
		in   AgentStatus
		want string // "" = valid
	}{
		{"zero", AgentStatus{}, ""},
		{"typical", AgentStatus{AgentVersion: "v0.3.0", KubernetesVersion: "v1.34.2", NodeCount: 3, GPUAllocatable: 8, AppliedRevision: 7, ApplyError: strings.Repeat("x", 10000)}, ""},
		{"limits", AgentStatus{AgentVersion: long[1:], KubernetesVersion: long[1:], NodeCount: MaxReportedCount, GPUAllocatable: MaxReportedCount, AppliedRevision: 1 << 40}, ""},
		{"long agent version", AgentStatus{AgentVersion: long}, "agentVersion: at most 128 characters"},
		{"long k8s version", AgentStatus{KubernetesVersion: long}, "kubernetesVersion: at most 128 characters"},
		{"negative nodes", AgentStatus{NodeCount: -1}, "nodeCount: must be between 0 and 1000000"},
		{"too many nodes", AgentStatus{NodeCount: MaxReportedCount + 1}, "nodeCount: must be between 0 and 1000000"},
		{"negative gpus", AgentStatus{GPUAllocatable: -1}, "gpuAllocatable: must be between 0 and 1000000"},
		{"too many gpus", AgentStatus{GPUAllocatable: MaxReportedCount + 1}, "gpuAllocatable: must be between 0 and 1000000"},
		{"negative revision", AgentStatus{AppliedRevision: -1}, "appliedRevision: must not be negative"},
		{"all at once", AgentStatus{AgentVersion: long, KubernetesVersion: long, NodeCount: -1, GPUAllocatable: -1, AppliedRevision: -1},
			"agentVersion: at most 128 characters; kubernetesVersion: at most 128 characters; nodeCount: must be between 0 and 1000000; gpuAllocatable: must be between 0 and 1000000; appliedRevision: must not be negative"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := tt.in.Validate()
			if tt.want == "" {
				if err != nil {
					t.Fatalf("want valid, got %v", err)
				}
				return
			}
			var ve *ValidationError
			if !errors.As(err, &ve) {
				t.Fatalf("want *ValidationError, got %v", err)
			}
			if err.Error() != tt.want {
				t.Fatalf("got %q, want %q", err.Error(), tt.want)
			}
		})
	}
}

func TestAgentStatusValidateEndpoints(t *testing.T) {
	const (
		ep1 = "ep-k3jax2m4pq"
		ep2 = "ep-7hd2kq4wzn"
	)
	ok := func(id string, p EndpointPhase) EndpointStatus {
		return EndpointStatus{ID: id, Phase: p, Replicas: 1, ReadyReplicas: 0, Message: "0/1 ready: pulling image"}
	}
	many := func(n int) ([]EndpointStatus, []string) {
		eps := make([]EndpointStatus, n)
		present := make([]string, n)
		for i := range eps {
			present[i] = ids.NewEndpointID()
			eps[i] = ok(present[i], PhaseReady)
		}
		return eps, present
	}
	maxEps, maxPresent := many(MaxStatusEndpoints)
	overEps, overPresent := many(MaxStatusEndpoints + 1)

	tests := []struct {
		name string
		in   AgentStatus
		want string // "" = valid
	}{
		{"nil lists", AgentStatus{}, ""},
		{"empty lists", AgentStatus{Endpoints: []EndpointStatus{}, PresentEndpointIDs: []string{}}, ""},
		{"every reportable phase", AgentStatus{
			Endpoints:          []EndpointStatus{ok(ep1, PhaseDeploying), ok(ep2, PhaseFailed), ok(ids.NewEndpointID(), PhaseReady)},
			PresentEndpointIDs: []string{ep1, ep2},
		}, ""},
		{"present but not reported", AgentStatus{PresentEndpointIDs: []string{ep1}}, ""},
		{"at the limits", AgentStatus{Endpoints: maxEps, PresentEndpointIDs: maxPresent}, ""},
		{"longest message", AgentStatus{Endpoints: []EndpointStatus{{ID: ep1, Phase: PhaseFailed, Message: strings.Repeat("m", MaxEndpointMessageLen)}}}, ""},
		{"replica limits", AgentStatus{Endpoints: []EndpointStatus{{ID: ep1, Phase: PhaseReady, Replicas: MaxReportedCount, ReadyReplicas: MaxReportedCount}}}, ""},

		{"too many endpoints", AgentStatus{Endpoints: overEps}, "endpoints: at most 1000 entries"},
		{"too many present", AgentStatus{PresentEndpointIDs: overPresent}, "presentEndpointIds: at most 1000 entries"},
		{"empty id", AgentStatus{Endpoints: []EndpointStatus{ok("", PhaseReady)}}, "endpoints[0].id: must be an endpoint ID like ep-k3jax2m4pq"},
		{"cluster id", AgentStatus{Endpoints: []EndpointStatus{ok("c-k3jax2m4pq", PhaseReady)}}, "endpoints[0].id: must be an endpoint ID like ep-k3jax2m4pq"},
		{"upper-case id", AgentStatus{Endpoints: []EndpointStatus{ok("ep-K3JAX2M4PQ", PhaseReady)}}, "endpoints[0].id: must be an endpoint ID like ep-k3jax2m4pq"},
		{"duplicate id", AgentStatus{Endpoints: []EndpointStatus{ok(ep1, PhaseReady), ok(ep1, PhaseFailed)}}, "endpoints[1].id: duplicate endpoint ep-k3jax2m4pq"},
		{"phase pending", AgentStatus{Endpoints: []EndpointStatus{ok(ep1, PhasePending)}}, "endpoints[0].phase: must be Deploying, Ready or Failed"},
		{"phase deleting", AgentStatus{Endpoints: []EndpointStatus{ok(ep1, PhaseDeleting)}}, "endpoints[0].phase: must be Deploying, Ready or Failed"},
		{"phase empty", AgentStatus{Endpoints: []EndpointStatus{ok(ep1, "")}}, "endpoints[0].phase: must be Deploying, Ready or Failed"},
		{"phase lower-case", AgentStatus{Endpoints: []EndpointStatus{ok(ep1, "ready")}}, "endpoints[0].phase: must be Deploying, Ready or Failed"},
		{"negative replicas", AgentStatus{Endpoints: []EndpointStatus{{ID: ep1, Phase: PhaseReady, Replicas: -1}}}, "endpoints[0].replicas: must be between 0 and 1000000"},
		{"too many ready", AgentStatus{Endpoints: []EndpointStatus{{ID: ep1, Phase: PhaseReady, ReadyReplicas: MaxReportedCount + 1}}}, "endpoints[0].readyReplicas: must be between 0 and 1000000"},
		{"long message", AgentStatus{Endpoints: []EndpointStatus{{ID: ep1, Phase: PhaseFailed, Message: strings.Repeat("m", MaxEndpointMessageLen+1)}}}, "endpoints[0].message: at most 2048 bytes"},
		{"invalid utf-8 message", AgentStatus{Endpoints: []EndpointStatus{{ID: ep1, Phase: PhaseFailed, Message: "bad \xff"}}}, "endpoints[0].message: must be valid UTF-8"},
		{"bad present id", AgentStatus{PresentEndpointIDs: []string{ep1, "inf-qwen"}}, "presentEndpointIds[1]: must be an endpoint ID like ep-k3jax2m4pq"},
		{"duplicate present id", AgentStatus{PresentEndpointIDs: []string{ep1, ep2, ep1}}, "presentEndpointIds[2]: duplicate endpoint ep-k3jax2m4pq"},
		{"several at once", AgentStatus{
			Endpoints:          []EndpointStatus{{ID: "x", Phase: "Weird", Replicas: -1}},
			PresentEndpointIDs: []string{""},
		}, "endpoints[0].id: must be an endpoint ID like ep-k3jax2m4pq; endpoints[0].phase: must be Deploying, Ready or Failed; endpoints[0].replicas: must be between 0 and 1000000; presentEndpointIds[0]: must be an endpoint ID like ep-k3jax2m4pq"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := tt.in.Validate()
			if tt.want == "" {
				if err != nil {
					t.Fatalf("want valid, got %v", err)
				}
				return
			}
			if err == nil || err.Error() != tt.want {
				t.Fatalf("got %v, want %q", err, tt.want)
			}
		})
	}
}

func TestReportablePhase(t *testing.T) {
	for p, want := range map[EndpointPhase]bool{
		PhasePending: false, PhaseDeploying: true, PhaseReady: true, PhaseFailed: true, PhaseDeleting: false, "": false,
	} {
		if got := ReportablePhase(p); got != want {
			t.Errorf("ReportablePhase(%q) = %v, want %v", p, got, want)
		}
	}
}
