package api

import (
	"fmt"
	"net/netip"
	"net/url"
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/jxdn/gpucloud-api/ids"
)

// Limits of GPU pods (spec 13 §5.1) and of the pod fields of AgentStatus.
const (
	MaxPodGPUs              = 8
	MinPodDiskGiB           = 10
	MaxPodDiskGiB           = 2048
	DefaultPodMaxDiskGiB    = 200 // ClusterPodSettings.MaxDiskGiB when unset
	MaxPodPorts             = 10
	MaxPodEnv               = 50
	MaxPodArgs              = 32   // items in command, and in args
	MaxPodArgLen            = 1024 // characters per command or args item
	MaxImageRefLen          = 256
	MaxEgressCIDRs          = 32
	MaxProxyURLLen          = 512
	MaxNoProxyLen           = 1024
	MaxGPUProductLen        = 63 // a Kubernetes label value
	MaxStatusPods           = 1000
	MaxStatusNodes          = 5000
	MaxStatusStorageClasses = 100
	MaxPodMessageLen        = 2048 // bytes of a pod status message
	MaxPortNameLen          = 15   // the Kubernetes port name rule
	maxK8sNameLen           = 253  // a DNS subdomain: node, StorageClass, RuntimeClass names
	maxReportedTextLen      = 256  // free-text inventory fields: product, family, driver, provisioner…
)

var (
	// imageRefRe is a dependency-free subset of the distribution/reference
	// grammar: an optional registry (localhost, a dotted host, or host:port,
	// then "/"), lowercase path components separated by "/", an optional
	// :tag and an optional @sha256 digest.
	imageRefRe = regexp.MustCompile(`^` +
		`(?:(?:localhost|` + hostLabel + `(?:\.` + hostLabel + `)+)(?::[0-9]{1,5})?/|` + hostLabel + `:[0-9]{1,5}/)?` +
		pathComponent + `(?:/` + pathComponent + `)*` +
		`(?::[\w][\w.-]{0,127})?` +
		`(?:@sha256:[a-f0-9]{64})?$`)
	portNameRe     = regexp.MustCompile(`^[a-z0-9]([-a-z0-9]*[a-z0-9])?$`)
	dnsSubdomainRe = regexp.MustCompile(`^[a-z0-9]([-a-z0-9]*[a-z0-9])?(\.[a-z0-9]([-a-z0-9]*[a-z0-9])?)*$`)
)

const (
	hostLabel     = `[a-zA-Z0-9](?:[a-zA-Z0-9-]*[a-zA-Z0-9])?`
	pathComponent = `[a-z0-9]+(?:(?:[._]|__|-+)[a-z0-9]+)*`
)

// ValidImageRef reports whether s is an image reference GPU pods accept: at
// most 256 characters of the subset of the distribution grammar above, e.g.
// "nvcr.io/nvidia/pytorch:24.10-py3" or "ubuntu@sha256:<64 hex>".
func ValidImageRef(s string) bool {
	return len(s) <= MaxImageRefLen && imageRefRe.MatchString(s)
}

// Validate checks a pod create request against its template tpl (looked up
// by the hub from r.Template) and whether the caller may use custom images
// (operator or admin, with HUB_PODS_ALLOW_CUSTOM_IMAGES on; spec 13 D3).
// It returns every field error at once. Checks against the cluster (it
// exists, has gpuProduct, a node with gpus free GPUs, its maxDiskGiB) and
// name uniqueness per owner are the hub's.
func (r CreatePodRequest) Validate(tpl PodTemplate, allowCustomImage bool) error {
	var v ValidationError
	if !ids.IsClusterID(r.ClusterID) {
		v.add("clusterId", "must be a cluster ID like c-k3jax2m4pq")
	}
	if !ValidName(r.Name) {
		v.add("name", "must be a DNS label: lowercase letters, digits and '-', at most %d characters", MaxNameLen)
	}
	switch {
	case r.Template == "":
		v.add("template", "is required")
	case tpl.Custom && !allowCustomImage:
		v.add("template", "custom images are not allowed")
	}
	switch {
	case tpl.Custom && r.Image == "":
		v.add("image", "is required with the custom template")
	case !tpl.Custom && r.Image != "":
		v.add("image", "is set by the template; only the custom template takes an image")
	case r.Image != "" && len(r.Image) > MaxImageRefLen:
		v.add("image", "at most %d characters", MaxImageRefLen)
	case r.Image != "" && !imageRefRe.MatchString(r.Image):
		v.add("image", "must be an image reference like registry.example/team/image:tag")
	}
	if _, _, ok := ModelForProduct(r.GPUProduct); !ok || len(r.GPUProduct) > MaxGPUProductLen {
		v.add("gpuProduct", "must be the GPU product of an offer (A40, H100, H200 or B200)")
	}
	if r.GPUs < 1 || r.GPUs > MaxPodGPUs {
		v.add("gpus", "must be between 1 and %d", MaxPodGPUs)
	}
	switch {
	case r.DiskGiB < MinPodDiskGiB || r.DiskGiB > MaxPodDiskGiB:
		v.add("diskGiB", "must be between %d and %d", MinPodDiskGiB, MaxPodDiskGiB)
	case r.DiskGiB < tpl.MinDiskGiB:
		v.add("diskGiB", "template %s needs at least %d GiB", tpl.ID, tpl.MinDiskGiB)
	}
	validatePodEnv(&v, r.Env)
	validatePodPorts(&v, r.Ports)
	validatePodArgs(&v, "command", r.Command)
	validatePodArgs(&v, "args", r.Args)
	return v.result()
}

func validatePodEnv(v *ValidationError, env map[string]string) {
	if len(env) > MaxPodEnv {
		v.add("env", "at most %d entries", MaxPodEnv)
		return
	}
	for _, k := range sortedKeys(env) {
		f := "env." + k
		switch {
		case !envKeyRe.MatchString(k):
			f = fmt.Sprintf("env[%q]", k)
			v.add(f, "names must match [A-Za-z_][A-Za-z0-9_]*")
		case strings.HasPrefix(strings.ToUpper(k), "NVIDIA_"):
			v.add(f, "names starting with NVIDIA_ are reserved (the GPUs a pod sees are set by the cluster)")
		}
		if len(env[k]) > MaxEnvValueLen {
			v.add(f, "values are at most %d bytes", MaxEnvValueLen)
		}
	}
}

func validatePodPorts(v *ValidationError, ports []PodPort) {
	if len(ports) > MaxPodPorts {
		v.add("ports", "at most %d ports", MaxPodPorts)
		return
	}
	seen := map[int]bool{}
	names := map[string]bool{}
	for i, p := range ports {
		f := fmt.Sprintf("ports[%d]", i)
		switch {
		case p.Port < 1 || p.Port > 65535:
			v.add(f+".port", "must be between 1 and 65535")
		case p.Port == SSHPort:
			v.add(f+".port", "port %d is reserved for SSH", SSHPort)
		case seen[p.Port]:
			v.add(f+".port", "duplicate port %d", p.Port)
		}
		seen[p.Port] = true
		if p.Name != "" {
			switch {
			case !ValidPortName(p.Name):
				v.add(f+".name", "must be lowercase letters, digits and '-', at most %d characters, with a letter", MaxPortNameLen)
			case names[p.Name]:
				v.add(f+".name", "duplicate name %s", p.Name)
			}
			names[p.Name] = true
		}
		if p.Protocol != "" && p.Protocol != "TCP" {
			v.add(f+".protocol", "must be TCP")
		}
		if p.PathMode != "" && p.PathMode != PathStrip && p.PathMode != PathKeep {
			v.add(f+".pathMode", `must be "strip" or "keep"`)
		}
	}
}

// ValidPortName reports whether s is a Kubernetes container port name: a
// DNS label of at most 15 characters with at least one letter and no "--".
func ValidPortName(s string) bool {
	return len(s) <= MaxPortNameLen && portNameRe.MatchString(s) &&
		strings.ContainsAny(s, "abcdefghijklmnopqrstuvwxyz") && !strings.Contains(s, "--")
}

func validatePodArgs(v *ValidationError, field string, items []string) {
	if len(items) > MaxPodArgs {
		v.add(field, "at most %d items", MaxPodArgs)
		return
	}
	for i, s := range items {
		f := fmt.Sprintf("%s[%d]", field, i)
		switch {
		case s == "":
			v.add(f, "must not be empty")
		case !utf8.ValidString(s) || strings.ContainsRune(s, 0):
			v.add(f, "must be valid UTF-8 without NUL")
		case utf8.RuneCountInString(s) > MaxPodArgLen:
			v.add(f, "at most %d characters", MaxPodArgLen)
		}
	}
}

// Validate checks an admin's pod settings for a cluster (spec 13 §3.1, D10).
// MaxDiskGiB 0 means DefaultPodMaxDiskGiB.
func (s ClusterPodSettings) Validate() error {
	var v ValidationError
	if s.MaxDiskGiB != 0 && (s.MaxDiskGiB < MinPodDiskGiB || s.MaxDiskGiB > MaxPodDiskGiB) {
		v.add("maxDiskGiB", "must be 0 (the default, %d) or between %d and %d", DefaultPodMaxDiskGiB, MinPodDiskGiB, MaxPodDiskGiB)
	}
	if s.StorageClass != "" && !validDNSSubdomain(s.StorageClass) {
		v.add("storageClass", "must be a Kubernetes object name (DNS subdomain)")
	}
	if s.RuntimeClassName != "" && !validDNSSubdomain(s.RuntimeClassName) {
		v.add("runtimeClassName", "must be a Kubernetes object name (DNS subdomain)")
	}
	if len(s.PodEgressAllowCIDRs) > MaxEgressCIDRs {
		v.add("podEgressAllowCidrs", "at most %d entries", MaxEgressCIDRs)
	} else {
		for i, c := range s.PodEgressAllowCIDRs {
			if _, err := netip.ParsePrefix(c); err != nil {
				v.add(fmt.Sprintf("podEgressAllowCidrs[%d]", i), "must be a CIDR like 10.20.0.0/16")
			}
		}
	}
	validateProxyURL(&v, "httpProxy", s.HTTPProxy)
	validateProxyURL(&v, "httpsProxy", s.HTTPSProxy)
	if len(s.NoProxy) > MaxNoProxyLen || strings.ContainsFunc(s.NoProxy, isSpaceOrControl) {
		v.add("noProxy", "at most %d characters, comma-separated, without spaces", MaxNoProxyLen)
	}
	validateTolerations(&v, s.Tolerations)
	return v.result()
}

// labelNameRe is the name part of a label key, and a non-empty label value.
var labelNameRe = regexp.MustCompile(`^[A-Za-z0-9]([-A-Za-z0-9_.]*[A-Za-z0-9])?$`)

// validLabelKey reports whether s is a Kubernetes qualified name, like a
// label key: [DNS subdomain prefix "/"] name of at most 63 characters.
func validLabelKey(s string) bool {
	prefix, name, hasPrefix := strings.Cut(s, "/")
	if !hasPrefix {
		name = s
	} else if prefix == "" || len(prefix) > maxLabelPrefixLen || !dnsSubdomainRe.MatchString(prefix) {
		return false
	}
	return len(name) <= maxLabelNameLen && labelNameRe.MatchString(name)
}

func validateTolerations(v *ValidationError, ts []PodToleration) {
	if len(ts) > MaxPodTolerations {
		v.add("tolerations", "at most %d entries", MaxPodTolerations)
		return
	}
	for i, t := range ts {
		f := func(name string) string { return fmt.Sprintf("tolerations[%d].%s", i, name) }
		if !validLabelKey(t.Key) {
			v.add(f("key"), "required: a taint key like example.com/dedicated (a label key)")
		}
		switch t.Operator {
		case TolerationOpExists:
			if t.Value != "" {
				v.add(f("value"), "must be empty with operator Exists")
			}
		case TolerationOpEqual:
			if len(t.Value) > maxLabelNameLen || (t.Value != "" && !labelNameRe.MatchString(t.Value)) {
				v.add(f("value"), "must be a label value: at most 63 letters, digits, '-', '_' or '.', starting and ending with a letter or digit")
			}
		default:
			v.add(f("operator"), "must be Exists or Equal")
		}
		switch t.Effect {
		case "", TaintNoSchedule, TaintPreferNoSchedule, TaintNoExecute:
		default:
			v.add(f("effect"), "must be NoSchedule, PreferNoSchedule, NoExecute or empty (every effect)")
		}
		if t.TolerationSeconds != nil {
			if t.Effect != TaintNoExecute {
				v.add(f("tolerationSeconds"), "only with effect NoExecute")
			} else if *t.TolerationSeconds < 0 || *t.TolerationSeconds > maxTolerationSecondsValue {
				v.add(f("tolerationSeconds"), "must be between 0 and %d", int64(maxTolerationSecondsValue))
			}
		}
	}
}

func validateProxyURL(v *ValidationError, field, s string) {
	if s == "" {
		return
	}
	u, err := url.Parse(s)
	if len(s) > MaxProxyURLLen || err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" ||
		strings.ContainsFunc(s, isSpaceOrControl) {
		v.add(field, "must be an http:// or https:// URL of at most %d characters", MaxProxyURLLen)
	}
}

func isSpaceOrControl(r rune) bool { return r <= ' ' || r == 0x7f }

func validDNSSubdomain(s string) bool {
	return len(s) <= maxK8sNameLen && dnsSubdomainRe.MatchString(s)
}

// validatePodFields is AgentStatus.Validate's part for GPU pods (spec 13
// §4.1, §4.4): bounded, so a broken agent can't flood the hub.
func (s AgentStatus) validatePodFields(v *ValidationError) {
	validateNodes(v, s.Nodes)
	validateStorageClasses(v, s.StorageClasses)
	validatePodStatuses(v, s.Pods)
	validateIDList(v, "presentPodIds", s.PresentPodIDs, ids.IsPodID, "a pod ID like pod-k3jax2m4pq")
	validateIDList(v, "presentNamespaces", s.PresentNamespaces, ids.IsPodNamespace, "a pods namespace like hub-u-k3jax2m4pq")
}

func validateNodes(v *ValidationError, nodes []NodeInventory) {
	if len(nodes) > MaxStatusNodes {
		v.add("nodes", "at most %d entries", MaxStatusNodes)
		return
	}
	for i, n := range nodes {
		f := fmt.Sprintf("nodes[%d]", i)
		if n.Name == "" || len(n.Name) > maxK8sNameLen {
			v.add(f+".name", "must be 1 to %d characters", maxK8sNameLen)
		}
		for _, t := range []struct{ name, s string }{
			{"gpuProduct", n.GPUProduct}, {"gpuFamily", n.GPUFamily}, {"driverVersion", n.DriverVersion}, {"sharingStrategy", n.SharingStrategy},
		} {
			if len(t.s) > maxReportedTextLen || !utf8.ValidString(t.s) {
				v.add(f+"."+t.name, "at most %d bytes of UTF-8", maxReportedTextLen)
			}
		}
		for _, x := range []struct {
			name string
			n    int64
		}{
			{"gpuMemoryMiB", int64(n.GPUMemoryMiB)}, {"computeMajor", int64(n.ComputeMajor)}, {"computeMinor", int64(n.ComputeMinor)},
			{"cudaMajor", int64(n.CUDAMajor)}, {"cudaMinor", int64(n.CUDAMinor)}, {"gpuReplicas", int64(n.GPUReplicas)},
			{"gpuAllocatable", int64(n.GPUAllocatable)}, {"gpuAllocated", int64(n.GPUAllocated)},
			{"cpuAllocatableMilli", n.CPUAllocatableMilli}, {"memoryAllocatableBytes", n.MemoryAllocatableBytes},
		} {
			if x.n < 0 {
				v.add(f+"."+x.name, "must not be negative")
			}
		}
	}
}

func validateStorageClasses(v *ValidationError, scs []StorageClassInfo) {
	if len(scs) > MaxStatusStorageClasses {
		v.add("storageClasses", "at most %d entries", MaxStatusStorageClasses)
		return
	}
	for i, sc := range scs {
		f := fmt.Sprintf("storageClasses[%d]", i)
		if sc.Name == "" || len(sc.Name) > maxK8sNameLen {
			v.add(f+".name", "must be 1 to %d characters", maxK8sNameLen)
		}
		if len(sc.Provisioner) > maxReportedTextLen || len(sc.VolumeBindingMode) > maxReportedTextLen {
			v.add(f, "provisioner and volumeBindingMode are at most %d bytes", maxReportedTextLen)
		}
	}
}

func validatePodStatuses(v *ValidationError, pods []PodStatus) {
	if len(pods) > MaxStatusPods {
		v.add("pods", "at most %d entries", MaxStatusPods)
		return
	}
	seen := make(map[string]bool, len(pods))
	for i, p := range pods {
		f := fmt.Sprintf("pods[%d]", i)
		switch {
		case !ids.IsPodID(p.ID):
			v.add(f+".id", "must be a pod ID like pod-k3jax2m4pq")
		case seen[p.ID]:
			v.add(f+".id", "duplicate pod %s", p.ID)
		}
		seen[p.ID] = true
		if !ReportablePodPhase(p.Phase) {
			v.add(f+".phase", "must be Pending, Pulling, Running, Stopping, Stopped or Failed")
		}
		if len(p.Message) > MaxPodMessageLen || !utf8.ValidString(p.Message) {
			v.add(f+".message", "at most %d bytes of UTF-8", MaxPodMessageLen)
		}
		if len(p.LastTermination) > maxReportedTextLen || !utf8.ValidString(p.LastTermination) {
			v.add(f+".lastTermination", "at most %d bytes of UTF-8", maxReportedTextLen)
		}
		if len(p.Node) > maxK8sNameLen || len(p.UID) > maxReportedTextLen {
			v.add(f, "node and uid are at most %d and %d bytes", maxK8sNameLen, maxReportedTextLen)
		}
		if p.Restarts < 0 || p.Restarts > MaxReportedCount {
			v.add(f+".restarts", "must be between 0 and %d", MaxReportedCount)
		}
	}
}

func validateIDList(v *ValidationError, field string, list []string, ok func(string) bool, want string) {
	if len(list) > MaxStatusPods {
		v.add(field, "at most %d entries", MaxStatusPods)
		return
	}
	seen := make(map[string]bool, len(list))
	for i, s := range list {
		f := fmt.Sprintf("%s[%d]", field, i)
		switch {
		case !ok(s):
			v.add(f, "must be %s", want)
		case seen[s]:
			v.add(f, "duplicate %s", s)
		}
		seen[s] = true
	}
}
