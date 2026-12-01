package api

import (
	"fmt"
	"net/mail"
	"regexp"
	"sort"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"k8s.io/apimachinery/pkg/api/resource"

	"github.com/jxdn/gpucloud-api/ids"
)

// Validation limits from spec 09 §5.1.
const (
	MaxNameLen      = 32
	MaxModelLen     = 256
	MaxGPUs         = 8
	MinReplicas     = 1
	MaxReplicas     = 4
	DefaultReplicas = 1
	MaxExtraArgs    = 32
	MaxExtraArgLen  = 256
	MaxEnvEntries   = 32
	MaxEnvValueLen  = 4096
)

// Runtime IDs known to the validation rules.
const (
	RuntimeVLLM     = "vllm"
	RuntimeLlamaCPP = "llamacpp"
	RuntimeMock     = "mock"
)

var (
	nameRe   = regexp.MustCompile(`^[a-z0-9]([-a-z0-9]{0,30}[a-z0-9])?$`)
	envKeyRe = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)
)

// FieldError is one problem with one request field.
type FieldError struct {
	Field   string
	Message string
}

// ValidationError collects every field error found in a request.
// Its Error() joins them with "; " (spec 09 §5.1); the HTTP code is CodeValidation.
type ValidationError struct {
	Fields []FieldError
}

func (e *ValidationError) Error() string {
	parts := make([]string, len(e.Fields))
	for i, f := range e.Fields {
		parts[i] = f.Field + ": " + f.Message
	}
	return strings.Join(parts, "; ")
}

func (e *ValidationError) add(field, format string, args ...any) {
	e.Fields = append(e.Fields, FieldError{Field: field, Message: fmt.Sprintf(format, args...)})
}

// result returns nil when there are no field errors, so callers can write `if err != nil`.
func (e *ValidationError) result() error {
	if len(e.Fields) == 0 {
		return nil
	}
	return e
}

// ValidName reports whether s is a valid cluster or endpoint name:
// a DNS label of at most 32 characters.
func ValidName(s string) bool {
	return len(s) <= MaxNameLen && nameRe.MatchString(s)
}

// Validate checks a cluster create request. Name uniqueness (CodeConflict)
// is checked by the hub against its store, not here.
func (r CreateClusterRequest) Validate() error {
	var v ValidationError
	if !ValidName(r.Name) {
		v.add("name", "must be 1-32 lowercase letters, digits or '-', starting and ending with a letter or digit")
	}
	return v.result()
}

// Validate checks an inference create request against the runtimes the caller
// allows. The hub passes its catalog, without "mock" unless HUB_ENABLE_MOCK_RUNTIME
// is true; hubctl passes the list from GET /api/v1/runtimes.
//
// Not checked here (needs the hub's store): that clusterId exists (CodeNotFound)
// and that the name is unique within the cluster (CodeConflict).
func (r CreateInferenceRequest) Validate(runtimes []Runtime) error {
	var v ValidationError

	if r.ClusterID == "" {
		v.add("clusterId", "is required")
	}
	if !ValidName(r.Name) {
		v.add("name", "must be 1-32 lowercase letters, digits or '-', starting and ending with a letter or digit")
	}

	rt, rtOK := findRuntime(runtimes, r.Runtime)
	if !rtOK {
		v.add("runtime", "unknown runtime %q (available: %s)", r.Runtime, runtimeIDs(runtimes))
	}

	validateModel(&v, r.Runtime, r.Model)

	if r.GPUs != nil && (*r.GPUs < 0 || *r.GPUs > MaxGPUs) {
		v.add("gpus", "must be between 0 and %d", MaxGPUs)
	} else if rtOK && rt.RequiresGPU && r.EffectiveGPUs(rt) < 1 {
		v.add("gpus", "runtime %q requires at least 1 GPU", rt.ID)
	}

	if r.Replicas != nil && (*r.Replicas < MinReplicas || *r.Replicas > MaxReplicas) {
		v.add("replicas", "must be between %d and %d", MinReplicas, MaxReplicas)
	}

	validateQuantity(&v, "cpu", r.CPU)
	validateQuantity(&v, "memory", r.Memory)

	if len(r.ExtraArgs) > MaxExtraArgs {
		v.add("extraArgs", "at most %d items allowed, got %d", MaxExtraArgs, len(r.ExtraArgs))
	}
	for i, a := range r.ExtraArgs {
		if len(a) > MaxExtraArgLen {
			v.add(fmt.Sprintf("extraArgs[%d]", i), "must be at most %d characters", MaxExtraArgLen)
		}
	}

	if len(r.Env) > MaxEnvEntries {
		v.add("env", "at most %d entries allowed, got %d", MaxEnvEntries, len(r.Env))
	}
	for _, k := range sortedKeys(r.Env) {
		if !envKeyRe.MatchString(k) {
			v.add("env", "invalid variable name %q: use letters, digits and '_', not starting with a digit", k)
		}
		if len(r.Env[k]) > MaxEnvValueLen {
			v.add("env."+k, "value must be at most %d characters", MaxEnvValueLen)
		}
	}

	return v.result()
}

// EffectiveGPUs is the GPU count after applying the runtime default when GPUs is nil.
func (r CreateInferenceRequest) EffectiveGPUs(rt Runtime) int {
	if r.GPUs == nil {
		return rt.DefaultGPUs
	}
	return *r.GPUs
}

// EffectiveReplicas is the replica count after applying the default (1) when Replicas is nil.
func (r CreateInferenceRequest) EffectiveReplicas() int {
	if r.Replicas == nil {
		return DefaultReplicas
	}
	return *r.Replicas
}

// SplitLlamaCPPModel splits a llama.cpp model reference "<owner>/<repo>:<file.gguf>"
// into the Hugging Face repo and file name.
func SplitLlamaCPPModel(model string) (repo, file string, ok bool) {
	i := strings.LastIndex(model, ":")
	if i < 0 {
		return "", "", false
	}
	repo, file = model[:i], model[i+1:]
	owner, name, found := strings.Cut(repo, "/")
	if !found || owner == "" || name == "" || strings.Contains(name, "/") {
		return "", "", false
	}
	if len(file) <= len(".gguf") || !strings.HasSuffix(strings.ToLower(file), ".gguf") || strings.Contains(file, "/") {
		return "", "", false
	}
	return repo, file, true
}

func validateModel(v *ValidationError, runtime, model string) {
	switch {
	case model == "":
		v.add("model", "is required")
		return
	case len(model) > MaxModelLen:
		v.add("model", "must be at most %d characters", MaxModelLen)
		return
	case strings.IndexFunc(model, unicode.IsSpace) >= 0:
		v.add("model", "must not contain whitespace")
		return
	case strings.HasPrefix(model, "-"):
		// vLLM takes the model as its first positional argument, so a leading
		// "-" would be read as an option (spec 09 §8.1).
		v.add("model", "must not start with '-'")
		return
	}
	if runtime == RuntimeLlamaCPP {
		if _, _, ok := SplitLlamaCPPModel(model); !ok {
			v.add("model", "llamacpp needs <owner>/<repo>:<file.gguf>, e.g. Qwen/Qwen2.5-0.5B-Instruct-GGUF:qwen2.5-0.5b-instruct-q4_k_m.gguf")
		}
	}
}

func validateQuantity(v *ValidationError, field, value string) {
	if value == "" {
		return
	}
	if _, err := resource.ParseQuantity(value); err != nil {
		v.add(field, "%q is not a valid Kubernetes quantity (examples: 500m, 4, 16Gi)", value)
	}
}

func findRuntime(runtimes []Runtime, id string) (Runtime, bool) {
	for _, rt := range runtimes {
		if rt.ID == id {
			return rt, true
		}
	}
	return Runtime{}, false
}

func runtimeIDs(runtimes []Runtime) string {
	if len(runtimes) == 0 {
		return "none"
	}
	ids := make([]string, len(runtimes))
	for i, rt := range runtimes {
		ids[i] = rt.ID
	}
	return strings.Join(ids, ", ")
}

func sortedKeys(m map[string]string) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

// ---------- Auth (doc 10 §11) ----------

// Auth field limits. The password policy (doc 10 §4.1) is enforced by the hub.
const (
	MaxUsernameLen    = 64
	MaxDisplayNameLen = 128
	MaxEmailLen       = 254
	MaxTokenNameLen   = 64
)

var usernameRe = regexp.MustCompile(`^[a-z0-9]([a-z0-9._-]*[a-z0-9])?$`)

// NormalizeUsername returns the form usernames are stored and compared in:
// trimmed and lowercase (doc 10 §1). Clients may call it before Validate.
func NormalizeUsername(s string) string {
	return strings.ToLower(strings.TrimSpace(s))
}

// ValidUsername reports whether s is a valid local username: 1-64 lowercase
// letters, digits, '.', '_' or '-', starting and ending with a letter or digit.
// Directory (LDAP) usernames are not checked with this.
func ValidUsername(s string) bool {
	return len(s) <= MaxUsernameLen && usernameRe.MatchString(s)
}

// Validate checks a local user create request. Username uniqueness
// (CodeConflict) and the temporary password policy are checked by the hub.
func (r CreateUserRequest) Validate() error {
	var v ValidationError
	if !ValidUsername(r.Username) {
		v.add("username", "must be 1-%d lowercase letters, digits, '.', '_' or '-', starting and ending with a letter or digit", MaxUsernameLen)
	}
	validateText(&v, "displayName", r.DisplayName, MaxDisplayNameLen)
	validateEmail(&v, r.Email)
	validateRole(&v, r.Role)
	return v.result()
}

// Validate checks a user update request. The last-admin guard (CodeLastAdmin)
// and "role is rejected for non-local users" are checked by the hub.
func (r UpdateUserRequest) Validate() error {
	var v ValidationError
	if r.Role == nil && r.Disabled == nil && r.BillingCode == nil {
		v.add("role", "nothing to update: set role, disabled and/or billingCode")
	}
	if r.BillingCode != nil && !ValidBillingCode(*r.BillingCode) {
		v.add("billingCode", "must be at most %d printable ASCII characters", MaxBillingCodeLen)
	}
	if r.Role != nil {
		validateRole(&v, *r.Role)
	}
	return v.result()
}

// Validate checks a token create request. Name uniqueness per user
// (CodeConflict) and the hub's maximum lifetime are checked by the hub.
func (r CreateTokenRequest) Validate() error {
	var v ValidationError
	validateTokenName(&v, "name", r.Name)
	validateExpiresIn(&v, r.ExpiresIn)
	return v.result()
}

// Validate checks the token fields of a create-token-with-password request.
// It never looks at the credentials: those failures are 401
// CodeInvalidCredentials, not validation errors (doc 10 §3.2).
func (r CreateTokenWithPasswordRequest) Validate() error {
	var v ValidationError
	validateTokenName(&v, "tokenName", r.TokenName)
	validateExpiresIn(&v, r.ExpiresIn)
	return v.result()
}

func validateRole(v *ValidationError, r Role) {
	if !r.Valid() {
		v.add("role", "must be one of admin, operator, user, viewer")
	}
}

func validateTokenName(v *ValidationError, field, name string) {
	if strings.TrimSpace(name) == "" {
		v.add(field, "is required")
		return
	}
	if name != strings.TrimSpace(name) {
		v.add(field, "must not start or end with whitespace")
	}
	validateText(v, field, name, MaxTokenNameLen)
}

// MaxTokenExpiresIn is the longest token lifetime a client can ask for (doc 10 §7).
const MaxTokenExpiresIn = 365 * 24 * time.Hour

// validateExpiresIn checks an optional Go duration ("720h"). Empty means the
// hub's default; zero ("0") asks for no expiry, which the hub accepts only when
// HUB_TOKEN_ALLOW_NO_EXPIRY is true.
func validateExpiresIn(v *ValidationError, s string) {
	if s == "" {
		return
	}
	d, err := time.ParseDuration(s)
	if err != nil {
		v.add("expiresIn", "%q is not a valid duration (examples: 720h, 2160h)", s)
		return
	}
	switch {
	case d < 0:
		v.add("expiresIn", "must not be negative (use 0 for no expiry)")
	case d > MaxTokenExpiresIn:
		v.add("expiresIn", "must be at most 8760h (one year)")
	}
}

// validateText checks an optional free-text field: length and no control characters.
func validateText(v *ValidationError, field, s string, maxLen int) {
	if len(s) > maxLen {
		v.add(field, "must be at most %d characters", maxLen)
	}
	if strings.IndexFunc(s, unicode.IsControl) >= 0 {
		v.add(field, "must not contain control characters")
	}
}

func validateEmail(v *ValidationError, s string) {
	if s == "" {
		return
	}
	if len(s) > MaxEmailLen {
		v.add("email", "must be at most %d characters", MaxEmailLen)
		return
	}
	if a, err := mail.ParseAddress(s); err != nil || a.Address != s {
		v.add("email", "must be a plain address like name@example.com")
	}
}

// Limits on an agent status report (spec 09 §9.3). Larger values are bugs,
// not real clusters; they bound how much one report can make the hub store.
const (
	MaxAgentVersionLen    = 128     // agentVersion, kubernetesVersion
	MaxReportedCount      = 1000000 // nodeCount, gpuAllocatable
	MaxStatusEndpoints    = 1000    // entries in endpoints, and in presentEndpointIds
	MaxEndpointMessageLen = 2048    // bytes of an endpoint status message (the agent cuts at 300 characters)
)

// ReportablePhase reports whether an agent may report phase p for an
// endpoint (spec 09 §9.6): Deploying, Ready or Failed. Pending and Deleting
// belong to the hub.
func ReportablePhase(p EndpointPhase) bool {
	return p == PhaseDeploying || p == PhaseReady || p == PhaseFailed
}

// Validate checks an agent status report: versions and counts, and every
// endpoint status and present endpoint ID (well-formed endpoint IDs, no
// duplicates, reportable phases, bounded counts and messages). The hub cuts
// an over-long applyError rather than refusing the report, so it is not
// checked here.
func (s AgentStatus) Validate() error {
	var v ValidationError
	if len(s.AgentVersion) > MaxAgentVersionLen {
		v.add("agentVersion", "at most %d characters", MaxAgentVersionLen)
	}
	if len(s.KubernetesVersion) > MaxAgentVersionLen {
		v.add("kubernetesVersion", "at most %d characters", MaxAgentVersionLen)
	}
	if s.NodeCount < 0 || s.NodeCount > MaxReportedCount {
		v.add("nodeCount", "must be between 0 and %d", MaxReportedCount)
	}
	if s.GPUAllocatable < 0 || s.GPUAllocatable > MaxReportedCount {
		v.add("gpuAllocatable", "must be between 0 and %d", MaxReportedCount)
	}
	if s.AppliedRevision < 0 {
		v.add("appliedRevision", "must not be negative")
	}
	validateEndpointStatuses(&v, s.Endpoints)
	validatePresentIDs(&v, s.PresentEndpointIDs)
	s.validatePodFields(&v)
	return v.result()
}

func validateEndpointStatuses(v *ValidationError, eps []EndpointStatus) {
	if len(eps) > MaxStatusEndpoints {
		v.add("endpoints", "at most %d entries", MaxStatusEndpoints)
		return // don't report thousands of field errors
	}
	seen := make(map[string]bool, len(eps))
	for i, e := range eps {
		f := fmt.Sprintf("endpoints[%d]", i)
		switch {
		case !ids.IsEndpointID(e.ID):
			v.add(f+".id", "must be an endpoint ID like ep-k3jax2m4pq")
		case seen[e.ID]:
			v.add(f+".id", "duplicate endpoint %s", e.ID)
		}
		seen[e.ID] = true
		if !ReportablePhase(e.Phase) {
			v.add(f+".phase", "must be Deploying, Ready or Failed")
		}
		if e.Replicas < 0 || e.Replicas > MaxReportedCount {
			v.add(f+".replicas", "must be between 0 and %d", MaxReportedCount)
		}
		if e.ReadyReplicas < 0 || e.ReadyReplicas > MaxReportedCount {
			v.add(f+".readyReplicas", "must be between 0 and %d", MaxReportedCount)
		}
		if len(e.Message) > MaxEndpointMessageLen {
			v.add(f+".message", "at most %d bytes", MaxEndpointMessageLen)
		}
		if !utf8.ValidString(e.Message) {
			v.add(f+".message", "must be valid UTF-8")
		}
	}
}

func validatePresentIDs(v *ValidationError, present []string) {
	if len(present) > MaxStatusEndpoints {
		v.add("presentEndpointIds", "at most %d entries", MaxStatusEndpoints)
		return
	}
	seen := make(map[string]bool, len(present))
	for i, id := range present {
		f := fmt.Sprintf("presentEndpointIds[%d]", i)
		switch {
		case !ids.IsEndpointID(id):
			v.add(f, "must be an endpoint ID like ep-k3jax2m4pq")
		case seen[id]:
			v.add(f, "duplicate endpoint %s", id)
		}
		seen[id] = true
	}
}
