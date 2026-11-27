package api

import (
	"fmt"
	"regexp"
	"sort"
	"strings"
	"unicode"

	"k8s.io/apimachinery/pkg/api/resource"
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
