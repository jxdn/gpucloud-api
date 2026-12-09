package api

import (
	"net/url"
	"strconv"
	"time"

	"github.com/jxdn/gpucloud-api/ids"
)

// GPU pods (spec 13): GPU containers that users create from templates, run
// as a one-replica StatefulSet with a persistent disk in their own namespace
// hub-<userId> on a connected cluster.

// ---------- Agent inventory (spec 13 §4.1) ----------

// NodeInventory is one node as the agent reports it: raw values from the
// node object and the GPU Feature Discovery labels. The model filter (spec
// 13 §1.2) is the hub's job. Nodes without the product label, or with 0
// GPUs allocatable, come without the GPU fields.
type NodeInventory struct {
	Name                   string `json:"name"`
	Ready                  bool   `json:"ready"`
	Unschedulable          bool   `json:"unschedulable,omitempty"` // cordoned
	GPUProduct             string `json:"gpuProduct,omitempty"`    // raw nvidia.com/gpu.product
	GPUMemoryMiB           int    `json:"gpuMemoryMiB,omitempty"`  // nvidia.com/gpu.memory
	GPUFamily              string `json:"gpuFamily,omitempty"`     // nvidia.com/gpu.family
	ComputeMajor           int    `json:"computeMajor,omitempty"`
	ComputeMinor           int    `json:"computeMinor,omitempty"`
	CUDAMajor              int    `json:"cudaMajor,omitempty"` // the most CUDA the driver supports: nvidia.com/cuda.runtime-version.major
	CUDAMinor              int    `json:"cudaMinor,omitempty"`
	DriverVersion          string `json:"driverVersion,omitempty"`   // e.g. "550.54.15"
	SharingStrategy        string `json:"sharingStrategy,omitempty"` // none | time-slicing | mps
	GPUReplicas            int    `json:"gpuReplicas,omitempty"`     // nvidia.com/gpu.replicas
	GPUAllocatable         int    `json:"gpuAllocatable"`            // status.allocatable["nvidia.com/gpu"]
	GPUAllocated           int    `json:"gpuAllocated"`              // effective nvidia.com/gpu requests of the node's live pods
	CPUAllocatableMilli    int64  `json:"cpuAllocatableMilli"`
	MemoryAllocatableBytes int64  `json:"memoryAllocatableBytes"`
}

// StorageClassInfo is one StorageClass as the agent reports it (spec 13 §4.1).
type StorageClassInfo struct {
	Name                 string `json:"name"`
	Provisioner          string `json:"provisioner"`
	Default              bool   `json:"default,omitempty"`           // the is-default-class annotation
	VolumeBindingMode    string `json:"volumeBindingMode,omitempty"` // Immediate | WaitForFirstConsumer
	AllowVolumeExpansion bool   `json:"allowVolumeExpansion,omitempty"`
	NodeLocal            bool   `json:"nodeLocal,omitempty"` // a hint: the provisioner is in the agent's list of node-local ones
}

// ---------- Pod status (spec 13 §4.4) ----------

// PodPhase is a GPU pod's phase.
type PodPhase string

// Pod phases (spec 13 §4.4). The agent computes all but Deleting, which only
// the hub sets (between DELETE and the agent's cleanup).
const (
	PodPending  PodPhase = "Pending"
	PodPulling  PodPhase = "Pulling"
	PodRunning  PodPhase = "Running"
	PodStopping PodPhase = "Stopping"
	PodStopped  PodPhase = "Stopped"
	PodFailed   PodPhase = "Failed"
	PodDeleting PodPhase = "Deleting" // hub-only; never reported by the agent
)

// ReportablePodPhase reports whether an agent may report phase p: every
// phase except Deleting.
func ReportablePodPhase(p PodPhase) bool {
	switch p {
	case PodPending, PodPulling, PodRunning, PodStopping, PodStopped, PodFailed:
		return true
	}
	return false
}

// PodStatus is the agent's view of one GPU pod (spec 13 §4.4).
type PodStatus struct {
	ID              string     `json:"id"`
	Phase           PodPhase   `json:"phase"`
	Message         string     `json:"message,omitempty"`
	Node            string     `json:"node,omitempty"`
	UID             string     `json:"uid,omitempty"`         // the Kubernetes pod's UID, for RestartRef
	ScheduledAt     *time.Time `json:"scheduledAt,omitempty"` // PodScheduled lastTransitionTime
	RunningAt       *time.Time `json:"runningAt,omitempty"`   // the container's state.running.startedAt
	EndedAt         *time.Time `json:"endedAt,omitempty"`     // when the pod is terminating or terminated
	Restarts        int        `json:"restarts"`
	LastTermination string     `json:"lastTermination,omitempty"` // e.g. "OOMKilled" or "exit code 1"
}

// ---------- Desired state (spec 13 §4.2) ----------

// ObjectRef names a namespaced object: a PVC tombstone in
// DesiredState.DeletePVCs.
type ObjectRef struct {
	Namespace string `json:"namespace"`
	Name      string `json:"name"`
}

// RestartRef asks the agent to restart a GPU pod once: delete the
// Kubernetes pod <PodID>-0 in Namespace only if its UID is still UID, so
// the StatefulSet recreates it.
type RestartRef struct {
	Namespace string `json:"namespace"`
	PodID     string `json:"podId"`
	UID       string `json:"uid"`
}

// ---------- Templates, requests and pods (spec 13 §5.1, §5.4) ----------

// PodPort is a container port a pod exposes (spec 13 §5.1).
type PodPort struct {
	Port     int    `json:"port"`
	Name     string `json:"name,omitempty"`     // DNS label of at most 15 characters with a letter (the Kubernetes port name rule); "" = "p<port>"
	Protocol string `json:"protocol,omitempty"` // "TCP" only in P1; "" = TCP
	// PathMode is how a browser link's path reaches the app (spec 13 §10.2):
	// PathStrip ("" too) sends what follows /p/<podId>/<port>/; PathKeep
	// sends the whole p/<podId>/<port>/... path, for apps with a base path.
	PathMode string `json:"pathMode,omitempty"`
}

// PodPort path modes (spec 13 §10.2).
const (
	PathStrip = "strip"
	PathKeep  = "keep"
)

// SSHPort is the in-pod port the hub's SSH server (dropbear, from the pod
// tools image) listens on (spec 13 §10.4). It is reserved: a pod cannot
// declare it.
const SSHPort = 2222

// CreatePodLinkRequest is the body of POST /api/v1/pods/{id}/links: a
// browser link to one of the pod's declared ports (owner only).
type CreatePodLinkRequest struct {
	Port int `json:"port"`
}

// PodLinkTicketTTL is how long a link's one-time ticket is valid.
const PodLinkTicketTTL = 60 * time.Second

// PodLink is a one-time browser link on the hub's pods origin
// (https://<host>:8444/p/<podId>/<port>/_hub/auth?ticket=...). Opening it
// sets a 12-hour cookie for that pod and port and redirects to the app.
type PodLink struct {
	URL       string    `json:"url"`
	ExpiresAt time.Time `json:"expiresAt"` // the ticket's; open it before then
}

// Validate checks the port number; the hub checks it is declared.
func (r CreatePodLinkRequest) Validate() error {
	var v ValidationError
	if r.Port < 1 || r.Port > 65535 {
		v.add("port", "must be between 1 and 65535")
	}
	return v.result()
}

// PodTemplate is an app users create pods from (spec 13 §5.4): an image
// pinned by digest plus its defaults.
type PodTemplate struct {
	ID               string            `json:"id"`
	DisplayName      string            `json:"displayName"`
	Description      string            `json:"description"`
	Image            string            `json:"image"`   // "" for the custom pseudo-template
	MinCUDA          CUDAVersion       `json:"minCuda"` // {"major":12,"minor":8}; offers below it are hidden
	MinVRAMMiB       int               `json:"minVramMiB,omitempty"`
	DefaultDiskGiB   int               `json:"defaultDiskGiB"`
	MinDiskGiB       int               `json:"minDiskGiB"`
	Ports            []PodPort         `json:"ports,omitempty"`
	Env              map[string]string `json:"env,omitempty"`
	Command          []string          `json:"command,omitempty"`
	Args             []string          `json:"args,omitempty"`
	FSGroup          *int64            `json:"fsGroup,omitempty"`
	ShmSizeLimit     string            `json:"shmSizeLimit,omitempty"`     // quantity; "" = 50% of the memory limit
	EphemeralStorage string            `json:"ephemeralStorage,omitempty"` // quantity; "" = 50Gi
	Jupyter          bool              `json:"jupyter,omitempty"`          // the hub generates a Jupyter token for it
	Custom           bool              `json:"custom,omitempty"`           // the "custom image" pseudo-template (spec 13 D3)
	Hidden           bool              `json:"hidden,omitempty"`           // not listed, e.g. mock
	// User is the login name for SSH (spec 13 §10.4), the image's default
	// user: e.g. "jovyan" or "root". "" = unknown (custom images); hubctl
	// then needs --user.
	User string `json:"user,omitempty"`
}

// CreatePodRequest is the body of POST /api/v1/pods (spec 13 §5.5).
type CreatePodRequest struct {
	ClusterID  string            `json:"clusterId"`
	Name       string            `json:"name"`
	Template   string            `json:"template"`
	Image      string            `json:"image,omitempty"` // the custom template only
	GPUProduct string            `json:"gpuProduct"`      // the exact label value from the offer
	GPUs       int               `json:"gpus"`
	DiskGiB    int               `json:"diskGiB"`
	Env        map[string]string `json:"env,omitempty"`
	Ports      []PodPort         `json:"ports,omitempty"`   // nil = the template's
	Command    []string          `json:"command,omitempty"` // nil = the template's
	Args       []string          `json:"args,omitempty"`    // nil = the template's
}

// PodDesired is whether the owner wants a pod running or stopped.
type PodDesired string

// Desired states of a pod (spec 13 §3.2). Stopped keeps the disk and frees
// the GPUs.
const (
	PodDesiredRunning PodDesired = "running"
	PodDesiredStopped PodDesired = "stopped"
)

// Pod is a GPU pod as the hub API returns it (spec 13 §5.1).
type Pod struct {
	ID           string            `json:"id"`
	OwnerID      string            `json:"ownerId"`
	OwnerName    string            `json:"ownerName"`
	ClusterID    string            `json:"clusterId"`
	ClusterName  string            `json:"clusterName"`
	Name         string            `json:"name"`
	Template     string            `json:"template"`
	Image        string            `json:"image"`
	Model        GPUModel          `json:"model"`
	GPUProduct   string            `json:"gpuProduct"`
	GPUs         int               `json:"gpus"`
	DiskGiB      int               `json:"diskGiB"`
	CPU          string            `json:"cpu"`    // the quantity actually requested
	Memory       string            `json:"memory"` // the quantity actually requested
	Env          map[string]string `json:"env,omitempty"`
	Ports        []PodPort         `json:"ports,omitempty"`
	Command      []string          `json:"command,omitempty"`
	Args         []string          `json:"args,omitempty"`
	Desired      PodDesired        `json:"desired"`
	Phase        PodPhase          `json:"phase"`
	Message      string            `json:"message,omitempty"`
	Node         string            `json:"node,omitempty"`
	Orphaned     bool              `json:"orphaned,omitempty"` // the owner is deleted or disabled (spec 13 D8)
	GPUSeconds   int64             `json:"gpuSeconds"`         // from the GPU-hour ledger (spec 13 §5.6)
	ScheduledAt  *time.Time        `json:"scheduledAt,omitempty"`
	RunningAt    *time.Time        `json:"runningAt,omitempty"`
	JupyterToken string            `json:"jupyterToken,omitempty"` // in owner and admin responses only
	CostMicros   int64             `json:"costMicros"`             // GPU + disk cost so far (spec 13 §10.1)
	CreatedAt    time.Time         `json:"createdAt"`
	UpdatedAt    time.Time         `json:"updatedAt"`
}

// ---------- Offers (spec 13 §5.3) ----------

// GPUOffer is one card on the Offers page: the GPUs of one product (exact
// label), CUDA version and memory on one cluster.
type GPUOffer struct {
	ClusterID         string   `json:"clusterId"`
	ClusterName       string   `json:"clusterName"`
	Model             GPUModel `json:"model"`
	Variant           string   `json:"variant,omitempty"` // "80GB HBM3", "PCIe", "NVL"
	GPUProduct        string   `json:"gpuProduct"`        // the exact label, for CreatePodRequest
	GPUMemoryMiB      int      `json:"gpuMemoryMiB"`
	CUDA              string   `json:"cuda"` // "12.4"
	CUDAMajor         int      `json:"cudaMajor"`
	CUDAMinor         int      `json:"cudaMinor"`
	DriverVersion     string   `json:"driverVersion,omitempty"`
	Shared            bool     `json:"shared,omitempty"` // time-slicing or MPS
	GPUTotal          int      `json:"gpuTotal"`
	GPUFree           int      `json:"gpuFree"`
	MaxGPUsPerPod     int      `json:"maxGpusPerPod"` // the most free on one node
	Nodes             int      `json:"nodes"`
	CPUPerGPUMilli    int64    `json:"cpuPerGpuMilli"`
	MemoryPerGPUBytes int64    `json:"memoryPerGpuBytes"`
	MaxDiskGiB        int      `json:"maxDiskGiB"`
	StorageClass      string   `json:"storageClass,omitempty"`
	DiskNodeLocal     bool     `json:"diskNodeLocal,omitempty"`     // the disk stays on the node the pod first ran on
	UnavailableReason string   `json:"unavailableReason,omitempty"` // e.g. "no StorageClass", "agent needs re-install"
	// PricePerHourMicros is the price of one GPU-hour of the model now
	// (spec 13 §10.1); nil when no price is set.
	PricePerHourMicros *int64 `json:"pricePerHourMicros,omitempty"`
}

// Offer sorts (OfferQuery.Sort).
const (
	OfferSortFree = "free" // most free GPUs first (the default)
	OfferSortVRAM = "vram" // most GPU memory first
	OfferSortCUDA = "cuda" // newest CUDA first
)

// OfferQuery is the query of GET /api/v1/pods/offers (spec 13 §1, §5.3),
// shared by the hub and hubctl and mirrored in the portal's URL. Zero
// fields don't filter.
type OfferQuery struct {
	Model      GPUModel    // model=A40|H100|H200|B200
	GPUs       int         // gpus=: at least this many free on one node
	VRAMMinMiB int         // vramMin=
	CUDAMin    CUDAVersion // cudaMin=12.4
	DiskMinGiB int         // diskMin=
	ClusterID  string      // cluster=
	Sort       string      // sort=free|vram|cuda ("" = free)
}

// ParseOfferQuery reads an OfferQuery from URL values. Bad values,
// including an unknown model or sort, are a *ValidationError; a repeated
// parameter is refused.
func ParseOfferQuery(q url.Values) (OfferQuery, error) {
	var (
		v   ValidationError
		out OfferQuery
	)
	one := func(key string) string {
		vals := q[key]
		if len(vals) > 1 {
			v.add(key, "give it once")
		}
		if len(vals) == 0 {
			return ""
		}
		return vals[0]
	}
	num := func(key string, max int) int {
		s := one(key)
		if s == "" {
			return 0
		}
		n, err := strconv.Atoi(s)
		if err != nil || n < 0 || n > max {
			v.add(key, "must be a whole number from 0 to %d", max)
			return 0
		}
		return n
	}
	if m := GPUModel(one("model")); m != "" {
		if !m.Valid() {
			v.add("model", "must be one of A40, H100, H200, B200")
		}
		out.Model = m
	}
	out.GPUs = num("gpus", MaxPodGPUs)
	out.VRAMMinMiB = num("vramMin", 1<<24)
	out.DiskMinGiB = num("diskMin", MaxPodDiskGiB)
	if s := one("cudaMin"); s != "" {
		c, err := ParseCUDAVersion(s)
		if err != nil {
			v.add("cudaMin", "want major.minor, e.g. 12.4")
		}
		out.CUDAMin = c
	}
	out.ClusterID = one("cluster")
	if out.ClusterID != "" && !ids.IsClusterID(out.ClusterID) {
		v.add("cluster", "must be a cluster ID like c-k3jax2m4pq")
	}
	switch s := one("sort"); s {
	case "", OfferSortFree, OfferSortVRAM, OfferSortCUDA:
		out.Sort = s
	default:
		v.add("sort", "must be free, vram or cuda")
	}
	if err := v.result(); err != nil {
		return OfferQuery{}, err
	}
	return out, nil
}

// Values encodes q for a URL, leaving out zero fields; ParseOfferQuery reads
// it back.
func (q OfferQuery) Values() url.Values {
	out := url.Values{}
	set := func(k, s string) {
		if s != "" {
			out.Set(k, s)
		}
	}
	setN := func(k string, n int) {
		if n != 0 {
			out.Set(k, strconv.Itoa(n))
		}
	}
	set("model", string(q.Model))
	setN("gpus", q.GPUs)
	setN("vramMin", q.VRAMMinMiB)
	if !q.CUDAMin.IsZero() {
		out.Set("cudaMin", q.CUDAMin.String())
	}
	setN("diskMin", q.DiskMinGiB)
	set("cluster", q.ClusterID)
	set("sort", q.Sort)
	return out
}

// ---------- Cluster pod settings (spec 13 §3.1, D10) ----------

// ClusterPodSettings are an admin's per-cluster settings for GPU pods.
type ClusterPodSettings struct {
	StorageClass        string   `json:"storageClass,omitempty"`        // "" = the cluster's default class
	MaxDiskGiB          int      `json:"maxDiskGiB"`                    // 0 in a request = DefaultPodMaxDiskGiB
	RuntimeClassName    string   `json:"runtimeClassName,omitempty"`    // e.g. "nvidia"
	PodEgressAllowCIDRs []string `json:"podEgressAllowCidrs,omitempty"` // internal ranges pods may reach (D10)
	HTTPProxy           string   `json:"httpProxy,omitempty"`
	HTTPSProxy          string   `json:"httpsProxy,omitempty"`
	NoProxy             string   `json:"noProxy,omitempty"`
	// Tolerations are added to GPU pods and GPU inference endpoints on the
	// cluster, after the fixed nvidia.com/gpu one: for nodes with other
	// taints (TOL-1).
	Tolerations []PodToleration `json:"tolerations,omitempty"`
}

// Operators and effects of a PodToleration (Kubernetes core/v1).
const (
	TolerationOpExists        = "Exists"
	TolerationOpEqual         = "Equal"
	TaintNoSchedule           = "NoSchedule"
	TaintPreferNoSchedule     = "PreferNoSchedule"
	TaintNoExecute            = "NoExecute"
	MaxPodTolerations         = 16
	maxLabelNameLen           = 63
	maxLabelPrefixLen         = 253
	maxTolerationSecondsValue = 1 << 31 // about 68 years
)

// PodToleration is a Kubernetes toleration. Key is required: the hub never
// tolerates every taint.
type PodToleration struct {
	Key               string `json:"key"`
	Operator          string `json:"operator"`                    // Exists or Equal
	Value             string `json:"value,omitempty"`             // only with Equal
	Effect            string `json:"effect,omitempty"`            // NoSchedule, PreferNoSchedule, NoExecute; "" = every effect
	TolerationSeconds *int64 `json:"tolerationSeconds,omitempty"` // only with NoExecute
}

// ---------- Pod events (spec 13 §5.5) ----------

// Sources of a PodEvent.
const (
	PodEventSourceHub        = "hub"
	PodEventSourceKubernetes = "kubernetes"
)

// Values of PodEventList.KubernetesEvents.
const (
	KubernetesEventsAvailable   = "available"
	KubernetesEventsUnavailable = "unavailable" // the cluster isn't connected or didn't answer
)

// PodEvent is one row of GET /api/v1/pods/{id}/events: a hub event of the
// pod, or a Kubernetes event of its pod or PVC.
type PodEvent struct {
	Source  string    `json:"source"` // PodEventSourceHub or PodEventSourceKubernetes
	Time    time.Time `json:"time"`
	Type    string    `json:"type"`             // hub: pod.created, ...; kubernetes: Normal or Warning
	Reason  string    `json:"reason,omitempty"` // kubernetes: Scheduled, Pulling, FailedMount, ...
	Message string    `json:"message"`
	Actor   string    `json:"actor,omitempty"`  // hub events
	Object  string    `json:"object,omitempty"` // kubernetes: Pod/<name> or PersistentVolumeClaim/<name>
	Count   int       `json:"count,omitempty"`  // kubernetes: how many times it happened
}

// PodEventList is the answer of GET /api/v1/pods/{id}/events: newest first,
// at most 200. With KubernetesEvents "unavailable", Items are hub events only.
type PodEventList struct {
	Items            []PodEvent `json:"items"`
	KubernetesEvents string     `json:"kubernetesEvents"`
}
