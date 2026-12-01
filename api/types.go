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

// InferenceEndpointSummary is what GET /api/v1/inference and
// /api/v1/inference/{id} return to a user (doc 10 §2): enough to find and
// call an endpoint, without cluster or runtime details. The other roles get
// InferenceEndpoint.
type InferenceEndpointSummary struct {
	ID    string        `json:"id"`
	Name  string        `json:"name"`  // also the served model name
	Model string        `json:"model"` // runtime-specific, see spec 09 §8
	Phase EndpointPhase `json:"phase"`
	URL   string        `json:"url"` // {public}/ep/{id}/v1
}

// Summary returns the endpoint's InferenceEndpointSummary.
func (e InferenceEndpoint) Summary() InferenceEndpointSummary {
	return InferenceEndpointSummary{ID: e.ID, Name: e.Name, Model: e.Model, Phase: e.Phase, URL: e.URL}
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
	PodID      string    `json:"podId,omitempty"` // GPU pod events (spec 13 §5.5)
	Type       string    `json:"type"`            // see spec 09 §6.4 and doc 10 §14
	Message    string    `json:"message"`
	Actor      string    `json:"actor,omitempty"` // "local:admin", "agent:c-...", "system" (doc 10 §14)
	IP         string    `json:"ip,omitempty"`    // client IP of the request that caused the event
	CreatedAt  time.Time `json:"createdAt"`
}

// ---------- Agent protocol ----------

// DesiredState is what the agent should have applied in its cluster.
type DesiredState struct {
	Revision  int64             `json:"revision"`
	Namespace string            `json:"namespace"` // always "hub-workloads"
	Objects   []json.RawMessage `json:"objects"`   // full K8s objects (apiVersion, kind, metadata, spec)

	// GPU pods (spec 13 §4.2). Empty from hubs without pods; an agent then
	// manages hub-workloads only.
	Namespaces       []string     `json:"namespaces,omitempty"`       // the managed namespaces, hub-workloads included
	DeletePVCs       []ObjectRef  `json:"deletePVCs,omitempty"`       // tombstones (Destroy); PVCs are never pruned by absence
	DeleteNamespaces []string     `json:"deleteNamespaces,omitempty"` // tombstones (the user's last pod is gone)
	RestartPods      []RestartRef `json:"restartPods,omitempty"`      // each restarts its pod once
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

	// GPU pods (spec 13 §4.1, §4.4). Omitted by agents without pods.
	PodsSupported     bool               `json:"podsSupported,omitempty"` // this agent version, and its RBAC check passed
	Nodes             []NodeInventory    `json:"nodes,omitempty"`         // every node, GPU fields where labelled
	StorageClasses    []StorageClassInfo `json:"storageClasses,omitempty"`
	Pods              []PodStatus        `json:"pods,omitempty"`              // one per pod in the applied desired state
	PresentPodIDs     []string           `json:"presentPodIds,omitempty"`     // hub.local/pod-id of managed StatefulSets and PVCs still found
	PresentNamespaces []string           `json:"presentNamespaces,omitempty"` // managed hub-u-* namespaces still found
}

// EndpointStatus is the agent's view of one endpoint.
type EndpointStatus struct {
	ID            string        `json:"id"`
	Phase         EndpointPhase `json:"phase"` // Deploying | Ready | Failed
	Replicas      int           `json:"replicas"`
	ReadyReplicas int           `json:"readyReplicas"`
	Message       string        `json:"message,omitempty"`
}

// ---------- System ----------

// SystemCA is the body of GET /api/v1/system/ca (doc 11 §2.5): the CA bundle
// agents and clients need to trust the gateway, and its fingerprint.
type SystemCA struct {
	PEM    string `json:"pem"`
	SHA256 string `json:"sha256"` // lowercase hex SHA-256 of the exact bytes GET /ca.pem serves
}

// ---------- Auth (doc 10 §11) ----------

// Role is a user's global hub role (doc 10 §2).
type Role string

// The global roles (doc 10 §2). They aren't a strict ladder: a user runs
// the platform's apps (GPU pod templates, spec 13) and calls models but sees
// no infrastructure, so less than a viewer, who sees clusters and endpoints
// and has kubectl view.
const (
	RoleAdmin    Role = "admin"
	RoleOperator Role = "operator"
	RoleUser     Role = "user"
	RoleViewer   Role = "viewer"
)

// Roles lists every role, admin first.
var Roles = []Role{RoleAdmin, RoleOperator, RoleUser, RoleViewer}

// Valid reports whether r is one of the roles.
func (r Role) Valid() bool {
	switch r {
	case RoleAdmin, RoleOperator, RoleUser, RoleViewer:
		return true
	}
	return false
}

// ProviderLocal is the ID and type of the built-in local provider (doc 10 §4).
// It always exists (break-glass admin, doc 10 A8).
const ProviderLocal = "local"

// User is a hub user, local or from a directory.
type User struct {
	ID                 string     `json:"id"` // "u-" + 10 base32 chars
	ProviderID         string     `json:"providerId"`
	Username           string     `json:"username"` // normalised lowercase
	Email              string     `json:"email,omitempty"`
	DisplayName        string     `json:"displayName,omitempty"`
	Role               Role       `json:"role"`
	MustChangePassword bool       `json:"mustChangePassword"`
	Disabled           bool       `json:"disabled"`
	BillingCode        string     `json:"billingCode,omitempty"` // optional, set by admins (spec 13 §10.1)
	LastLoginAt        *time.Time `json:"lastLoginAt,omitempty"`
	CreatedAt          time.Time  `json:"createdAt"`
}

// ProviderInfo describes a configured identity provider, for the login page
// (GET /api/v1/auth/providers).
type ProviderInfo struct {
	ID          string `json:"id"`
	Type        string `json:"type"` // "local" | "ldap"
	DisplayName string `json:"displayName"`
}

// LoginRequest is the body of POST /api/v1/auth/login. It has no Validate:
// every credential problem, including an empty password, is answered with
// 401 CodeInvalidCredentials (doc 10 §3.2).
type LoginRequest struct {
	Provider string `json:"provider"`
	Username string `json:"username"`
	Password string `json:"password"`
}

// LoginResponse is the body of a successful POST /api/v1/auth/login. The
// session itself travels in the hub_session cookie.
type LoginResponse struct {
	User User `json:"user"`
}

// DefaultPasswordTokenExpiresIn is the ExpiresIn used by POST /api/v1/auth/token
// when the request leaves it empty.
const DefaultPasswordTokenExpiresIn = 720 * time.Hour

// CreateTokenWithPasswordRequest is the body of POST /api/v1/auth/token, used
// by hubctl login: it checks the credentials and returns a new API token.
type CreateTokenWithPasswordRequest struct {
	LoginRequest `tstype:",extends"` // flattened in JSON; tygo emits "extends LoginRequest"
	TokenName    string              `json:"tokenName"`
	ExpiresIn    string              `json:"expiresIn,omitempty"` // Go duration, default "720h"; "0" = no expiry (if the hub allows it); max 8760h
}

// ChangePasswordRequest is the body of POST /api/v1/auth/password (local users).
// The password policy is checked by the hub.
type ChangePasswordRequest struct {
	CurrentPassword string `json:"currentPassword"`
	NewPassword     string `json:"newPassword"`
}

// APIToken is a personal API token, without its secret.
type APIToken struct {
	ID         string     `json:"id"` // "t-" + 10 base32 chars
	Name       string     `json:"name"`
	Prefix     string     `json:"prefix"` // first 12 characters after "hub_pat_", for display
	ExpiresAt  *time.Time `json:"expiresAt,omitempty"`
	LastUsedAt *time.Time `json:"lastUsedAt,omitempty"`
	CreatedAt  time.Time  `json:"createdAt"`
	UserID     string     `json:"userId,omitempty"` // admin listing only
}

// CreateTokenRequest is the body of POST /api/v1/tokens.
type CreateTokenRequest struct {
	Name      string `json:"name"`
	ExpiresIn string `json:"expiresIn,omitempty"` // Go duration; empty = the hub's default (HUB_TOKEN_DEFAULT_TTL); "0" = no expiry (if allowed); max 8760h
}

// CreateTokenResponse is returned once, when a token is created.
type CreateTokenResponse struct {
	Token  APIToken `json:"token"`
	Secret string   `json:"secret"` // "hub_pat_..."; shown once
}

// CreateUserRequest is the body of POST /api/v1/users. It creates a local user.
type CreateUserRequest struct {
	Username          string `json:"username"`
	DisplayName       string `json:"displayName,omitempty"`
	Email             string `json:"email,omitempty"`
	Role              Role   `json:"role"`
	TemporaryPassword string `json:"temporaryPassword,omitempty"` // empty = generate
}

// CreateUserResponse is returned once, when a local user is created.
type CreateUserResponse struct {
	User              User   `json:"user"`
	TemporaryPassword string `json:"temporaryPassword"` // shown once; the user must change it at first login
}

// UpdateUserRequest is the body of PATCH /api/v1/users/{id}. Nil fields are left unchanged.
type UpdateUserRequest struct {
	Role        *Role   `json:"role,omitempty"` // rejected for non-local users
	Disabled    *bool   `json:"disabled,omitempty"`
	BillingCode *string `json:"billingCode,omitempty"` // "" clears it
}

// ResetPasswordResponse is the body of POST /api/v1/users/{id}/reset-password.
type ResetPasswordResponse struct {
	TemporaryPassword string `json:"temporaryPassword"` // shown once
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
	CodeEndpointNotReady    = "endpoint_not_ready" // 503 from /ep/{id}/*: the endpoint's phase is not Ready (spec 09 §7.4)

	// GPU pods (spec 13 §5.5).
	CodePodNotRunning   = "pod_not_running"   // 409: exec, logs or port-forward on a pod that isn't running (logs: or failed)
	CodeTooManySessions = "too_many_sessions" // 429, with Retry-After: the hub's pod terminal limit is reached
	CodeLinksDisabled   = "links_disabled"    // 404: browser links are off (no HUB_PODS_PUBLIC_URL)

	// Auth (doc 10).
	CodeUnauthenticated        = "unauthenticated"          // 401: no valid session or token (§8)
	CodeInvalidCredentials     = "invalid_credentials"      // 401: any login failure (§3.2)
	CodeForbidden              = "forbidden"                // 403: role too low, or wrong install token
	CodeNoAccess               = "no_access"                // 403: authenticated, but no hub role (§3.2)
	CodeNoKubeAccess           = "no_kube_access"           // 403 from /k8s/*: the role has no kubectl access (user, §2)
	CodeAccountDisabled        = "account_disabled"         // 403 (§3.2)
	CodePasswordChangeRequired = "password_change_required" // 403 (§4.3)
	CodeCSRF                   = "csrf"                     // 403: Origin check failed (§6)
	CodeLastAdmin              = "last_admin"               // 409: would leave no enabled local admin (§4.4)
	CodeRateLimited            = "rate_limited"             // 429, with Retry-After (§8)
	CodeProviderUnavailable    = "provider_unavailable"     // 503 (§3.2)
)
