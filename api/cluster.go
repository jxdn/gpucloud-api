package api

import "time"

// ---------- Cluster view (CV-1) ----------
//
// GET /api/v1/clusters/{id}/resources and GET /api/v1/clusters/{id}/workloads
// (admin and operator). The hub reads the cluster's API through the tunnel as
// the caller, so the cluster's RBAC decides what an operator sees.

// MaxClusterPods is the most pods GET /clusters/{id}/workloads returns; more
// set ClusterPodList.Truncated.
const MaxClusterPods = 2000

// ResourceTotals are CPU, memory and GPU amounts: of one node in
// NodeResources, or summed over every node in ClusterResources.Totals.
// Requested counts the effective requests of the pods on the node that are
// not Succeeded or Failed (the larger of the biggest init container and the
// sum of the app containers, plus pod overhead). A usage field is nil when
// metrics.k8s.io is missing or denied; a total's usage is nil when any node
// has none.
type ResourceTotals struct {
	CPUCapacityMilli    int64  `json:"cpuCapacityMilli"`
	CPUAllocatableMilli int64  `json:"cpuAllocatableMilli"`
	CPURequestedMilli   int64  `json:"cpuRequestedMilli"`
	CPUUsageMilli       *int64 `json:"cpuUsageMilli,omitempty"`

	MemoryCapacityBytes    int64  `json:"memoryCapacityBytes"`
	MemoryAllocatableBytes int64  `json:"memoryAllocatableBytes"`
	MemoryRequestedBytes   int64  `json:"memoryRequestedBytes"`
	MemoryUsageBytes       *int64 `json:"memoryUsageBytes,omitempty"`

	GPUCapacity    int `json:"gpuCapacity"`    // nvidia.com/gpu
	GPUAllocatable int `json:"gpuAllocatable"` // nvidia.com/gpu
	GPURequested   int `json:"gpuRequested"`   // nvidia.com/gpu

	PodCount int `json:"podCount"` // pods on the node(s) that are not Succeeded or Failed
}

// NodeResources is one node of ClusterResources.
type NodeResources struct {
	Name          string `json:"name"`
	Ready         bool   `json:"ready"`
	Unschedulable bool   `json:"unschedulable"`
	GPUProduct    string `json:"gpuProduct,omitempty"` // label nvidia.com/gpu.product
	ResourceTotals
}

// ClusterResources is GET /api/v1/clusters/{id}/resources.
type ClusterResources struct {
	Nodes            []NodeResources `json:"nodes"` // sorted by name
	Totals           ResourceTotals  `json:"totals"`
	MetricsAvailable bool            `json:"metricsAvailable"`         // metrics.k8s.io answered: usage is set
	MetricsMessage   string          `json:"metricsMessage,omitempty"` // why not, when metricsAvailable is false
}

// ClusterPod is one pod of ClusterPodList. It carries no env, annotations or
// other spec details.
type ClusterPod struct {
	Namespace string    `json:"namespace"`
	Name      string    `json:"name"`
	Phase     string    `json:"phase"`            // status.phase
	Reason    string    `json:"reason,omitempty"` // e.g. Terminating, CrashLoopBackOff, Evicted
	Ready     string    `json:"ready"`            // "<ready containers>/<containers>"
	Restarts  int       `json:"restarts"`         // summed over the containers
	Node      string    `json:"node,omitempty"`
	CreatedAt time.Time `json:"createdAt"`

	CPURequestMilli    int64 `json:"cpuRequestMilli"`
	MemoryRequestBytes int64 `json:"memoryRequestBytes"`
	GPURequest         int   `json:"gpuRequest"`

	OwnerKind     string `json:"ownerKind,omitempty"`     // the controller owner's kind
	HubPodID      string `json:"hubPodId,omitempty"`      // label hub.local/pod-id
	HubEndpointID string `json:"hubEndpointId,omitempty"` // label hub.local/endpoint-id
}

// ClusterPodList is GET /api/v1/clusters/{id}/workloads[?namespace=].
type ClusterPodList struct {
	// Namespaces lists every namespace for a filter, sorted: from the
	// namespace list when the caller may read it, else those of the pods.
	Namespaces []string     `json:"namespaces"`
	Pods       []ClusterPod `json:"pods"`                // sorted by namespace, then name
	Truncated  bool         `json:"truncated,omitempty"` // more than MaxClusterPods pods
}
