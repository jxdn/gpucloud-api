// Package api holds the JSON types shared by the hub, agent, hubctl and portal
// (spec 09 §5). All JSON uses camelCase. Timestamps are RFC 3339 UTC.
//
// These types are the contract between components: change them here first,
// then update the consumers (spec 11 §5).
package api

import (
	"encoding/json"
	"time"
)

// ---------- Clusters ----------

// ClusterStatus is the connection state of a cluster's agent.
type ClusterStatus string

// Cluster statuses.
const (
	ClusterPending      ClusterStatus = "Pending"      // created, agent never connected
	ClusterConnected    ClusterStatus = "Connected"    // tunnel session is open
	ClusterDisconnected ClusterStatus = "Disconnected" // was connected, tunnel closed
)

// Cluster is a Kubernetes cluster registered with the hub.
type Cluster struct {
	ID                string        `json:"id"`   // "c-" + 10 base32 chars
	Name              string        `json:"name"` // unique, DNS label
	Status            ClusterStatus `json:"status"`
	KubernetesVersion string        `json:"kubernetesVersion,omitempty"`
	NodeCount         int           `json:"nodeCount"`
	GPUAllocatable    int           `json:"gpuAllocatable"` // sum of nvidia.com/gpu allocatable
	AgentVersion      string        `json:"agentVersion,omitempty"`
	LastSeenAt        *time.Time    `json:"lastSeenAt,omitempty"`
	CreatedAt         time.Time     `json:"createdAt"`
}

// CreateClusterRequest is the body of POST /api/v1/clusters.
type CreateClusterRequest struct {
	Name string `json:"name"`
}

// CreateClusterResponse is returned once, when a cluster is created.
type CreateClusterResponse struct {
	Cluster        Cluster `json:"cluster"`
	Token          string  `json:"token"`          // shown once
	InstallURL     string  `json:"installUrl"`     // {public}/api/v1/clusters/{id}/install.yaml?token=...
	InstallCommand string  `json:"installCommand"` // curl -fsSL [--cacert gpucloud-ca.pem] '<InstallURL>' | kubectl apply -f -  (spec 11 §2.5)
	CARequired     bool    `json:"caRequired"`     // true when the hub has HUB_AGENT_CA_FILE set
}

// ---------- Inference ----------

// EndpointPhase is the lifecycle phase of an inference endpoint.
type EndpointPhase string

// Endpoint phases.
const (
	PhasePending   EndpointPhase = "Pending"   // stored, not yet seen on cluster
	PhaseDeploying EndpointPhase = "Deploying" // objects exist, not ready yet
	PhaseReady     EndpointPhase = "Ready"
	PhaseFailed    EndpointPhase = "Failed"
	PhaseDeleting  EndpointPhase = "Deleting"
)

// InferenceEndpoint is a model server deployed on a cluster and exposed through the hub.
type InferenceEndpoint struct {
	ID            string            `json:"id"` // "ep-" + 10 base32 chars
	ClusterID     string            `json:"clusterId"`
	ClusterName   string            `json:"clusterName"`
	Name          string            `json:"name"`    // DNS label, unique per cluster; also the served model name
	Runtime       string            `json:"runtime"` // "vllm" | "llamacpp" | "mock"
	Model         string            `json:"model"`   // runtime-specific, see spec 09 §8
	GPUs          int               `json:"gpus"`
	Replicas      int               `json:"replicas"`
	CPU           string            `json:"cpu,omitempty"`    // K8s quantity, e.g. "4"; empty = runtime default
	Memory        string            `json:"memory,omitempty"` // e.g. "16Gi"
	ExtraArgs     []string          `json:"extraArgs,omitempty"`
	Env           map[string]string `json:"env,omitempty"`
	Phase         EndpointPhase     `json:"phase"`
	Message       string            `json:"message,omitempty"`
	ReadyReplicas int               `json:"readyReplicas"`
	URL           string            `json:"url"` // {public}/ep/{id}/v1
	CreatedAt     time.Time         `json:"createdAt"`
	UpdatedAt     time.Time         `json:"updatedAt"`
}

// CreateInferenceRequest is the body of POST /api/v1/inference.
type CreateInferenceRequest struct {
	ClusterID string            `json:"clusterId"`
	Name      string            `json:"name"`
	Runtime   string            `json:"runtime"`
	Model     string            `json:"model"`
	GPUs      *int              `json:"gpus,omitempty"`     // nil = runtime default
	Replicas  *int              `json:"replicas,omitempty"` // nil = 1
	CPU       string            `json:"cpu,omitempty"`
	Memory    string            `json:"memory,omitempty"`
	ExtraArgs []string          `json:"extraArgs,omitempty"`
	Env       map[string]string `json:"env,omitempty"`
}

// Runtime describes an inference runtime in the hub's catalog (spec 09 §8.1).
type Runtime struct {
	ID            string `json:"id"`
	DisplayName   string `json:"displayName"`
	Description   string `json:"description"`
	Image         string `json:"image"`
	ModelHint     string `json:"modelHint"` // placeholder text for the model field
	DefaultGPUs   int    `json:"defaultGpus"`
	RequiresGPU   bool   `json:"requiresGpu"`
	DefaultCPU    string `json:"defaultCpu"`
	DefaultMemory string `json:"defaultMemory"`
}

// ---------- Events ----------

// Event is one entry in the hub's event feed.
type Event struct {
	ID         int64     `json:"id"`
	ClusterID  string    `json:"clusterId,omitempty"`
	EndpointID string    `json:"endpointId,omitempty"`
	Type       string    `json:"type"` // see spec 09 §6.4
	Message    string    `json:"message"`
	CreatedAt  time.Time `json:"createdAt"`
}

// ---------- Agent protocol ----------

// DesiredState is what the agent should have applied in its cluster.
type DesiredState struct {
	Revision  int64             `json:"revision"`
	Namespace string            `json:"namespace"` // always "hub-workloads" in MVP-1
	Objects   []json.RawMessage `json:"objects"`   // full K8s objects (apiVersion, kind, metadata, spec)
}

// AgentStatus is what the agent reports to the hub.
type AgentStatus struct {
	AgentVersion       string           `json:"agentVersion"`
	KubernetesVersion  string           `json:"kubernetesVersion"`
	NodeCount          int              `json:"nodeCount"`
	GPUAllocatable     int              `json:"gpuAllocatable"`
	AppliedRevision    int64            `json:"appliedRevision"`
	ApplyError         string           `json:"applyError,omitempty"`
	Endpoints          []EndpointStatus `json:"endpoints"`          // one per endpoint in the applied desired state
	PresentEndpointIDs []string         `json:"presentEndpointIds"` // every managed endpoint ID still found in the cluster
}

// EndpointStatus is the agent's view of one endpoint.
type EndpointStatus struct {
	ID            string        `json:"id"`
	Phase         EndpointPhase `json:"phase"` // Deploying | Ready | Failed
	Replicas      int           `json:"replicas"`
	ReadyReplicas int           `json:"readyReplicas"`
	Message       string        `json:"message,omitempty"`
}

// ---------- Errors ----------

// APIError is the JSON body of every error response.
type APIError struct {
	Error string `json:"error"`          // human-readable
	Code  string `json:"code,omitempty"` // machine-readable, see the Code* constants
}

// Error codes used in APIError.Code.
const (
	CodeValidation          = "validation"
	CodeNotFound            = "not_found"
	CodeConflict            = "conflict"
	CodeClusterNotConnected = "cluster_not_connected"
)
