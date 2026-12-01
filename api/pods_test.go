package api

import (
	"encoding/json"
	"reflect"
	"testing"
	"time"
)

// roundTrip marshals v, checks the JSON against want (exact), and decodes it
// back into a fresh value of the same type, which must equal v.
func roundTrip[T any](t *testing.T, v T, want string) {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	if string(b) != want {
		t.Fatalf("JSON\n got  %s\n want %s", b, want)
	}
	var back T
	if err := json.Unmarshal(b, &back); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(back, v) {
		t.Fatalf("round trip\n got  %+v\n want %+v", back, v)
	}
}

func TestPodJSON(t *testing.T) {
	created := time.Date(2026, 11, 30, 9, 0, 0, 0, time.UTC)
	running := created.Add(3 * time.Minute)
	roundTrip(t, Pod{
		ID: "pod-k3jax2m4pq", OwnerID: "u-abcdefghij", OwnerName: "alice", ClusterID: "c-k3jax2m4pq", ClusterName: "edge-1",
		Name: "train", Template: "jupyter-pytorch", Image: "quay.io/jupyter/pytorch-notebook:cuda12@" + digest,
		Model: GPUModelH100, GPUProduct: "NVIDIA-H100-80GB-HBM3", GPUs: 2, DiskGiB: 100, CPU: "16", Memory: "128Gi",
		Env: map[string]string{"A": "b"}, Ports: []PodPort{{Port: 8888, Name: "jupyter"}},
		Desired: PodDesiredRunning, Phase: PodRunning, Node: "gpu-1", GPUSeconds: 360,
		RunningAt: &running, JupyterToken: "tok", CreatedAt: created, UpdatedAt: running,
	}, `{"id":"pod-k3jax2m4pq","ownerId":"u-abcdefghij","ownerName":"alice","clusterId":"c-k3jax2m4pq","clusterName":"edge-1",`+
		`"name":"train","template":"jupyter-pytorch","image":"quay.io/jupyter/pytorch-notebook:cuda12@`+digest+`",`+
		`"model":"H100","gpuProduct":"NVIDIA-H100-80GB-HBM3","gpus":2,"diskGiB":100,"cpu":"16","memory":"128Gi",`+
		`"env":{"A":"b"},"ports":[{"port":8888,"name":"jupyter"}],"desired":"running","phase":"Running","node":"gpu-1",`+
		`"gpuSeconds":360,"runningAt":"2026-11-30T09:03:00Z","jupyterToken":"tok","costMicros":0,`+
		`"createdAt":"2026-11-30T09:00:00Z","updatedAt":"2026-11-30T09:03:00Z"}`)

	// A minimal pod leaves out the optional fields.
	roundTrip(t, Pod{ID: "pod-k3jax2m4pq", Desired: PodDesiredStopped, Phase: PodStopped, CreatedAt: created, UpdatedAt: created},
		`{"id":"pod-k3jax2m4pq","ownerId":"","ownerName":"","clusterId":"","clusterName":"","name":"","template":"","image":"",`+
			`"model":"","gpuProduct":"","gpus":0,"diskGiB":0,"cpu":"","memory":"","desired":"stopped","phase":"Stopped",`+
			`"gpuSeconds":0,"costMicros":0,"createdAt":"2026-11-30T09:00:00Z","updatedAt":"2026-11-30T09:00:00Z"}`)
}

func TestGPUOfferJSON(t *testing.T) {
	roundTrip(t, GPUOffer{
		ClusterID: "c-k3jax2m4pq", ClusterName: "edge-1", Model: GPUModelH100, Variant: "80GB HBM3",
		GPUProduct: "NVIDIA-H100-80GB-HBM3", GPUMemoryMiB: 81559, CUDA: "12.4", CUDAMajor: 12, CUDAMinor: 4,
		DriverVersion: "550.54.15", GPUTotal: 8, GPUFree: 6, MaxGPUsPerPod: 6, Nodes: 1,
		CPUPerGPUMilli: 12000, MemoryPerGPUBytes: 128 << 30, MaxDiskGiB: 200, StorageClass: "local-path", DiskNodeLocal: true,
	}, `{"clusterId":"c-k3jax2m4pq","clusterName":"edge-1","model":"H100","variant":"80GB HBM3","gpuProduct":"NVIDIA-H100-80GB-HBM3",`+
		`"gpuMemoryMiB":81559,"cuda":"12.4","cudaMajor":12,"cudaMinor":4,"driverVersion":"550.54.15","gpuTotal":8,"gpuFree":6,`+
		`"maxGpusPerPod":6,"nodes":1,"cpuPerGpuMilli":12000,"memoryPerGpuBytes":137438953472,"maxDiskGiB":200,`+
		`"storageClass":"local-path","diskNodeLocal":true}`)
	roundTrip(t, GPUOffer{Model: GPUModelB200, Shared: true, UnavailableReason: "agent needs re-install"},
		`{"clusterId":"","clusterName":"","model":"B200","gpuProduct":"","gpuMemoryMiB":0,"cuda":"","cudaMajor":0,"cudaMinor":0,`+
			`"shared":true,"gpuTotal":0,"gpuFree":0,"maxGpusPerPod":0,"nodes":0,"cpuPerGpuMilli":0,"memoryPerGpuBytes":0,`+
			`"maxDiskGiB":0,"unavailableReason":"agent needs re-install"}`)
}

func TestPodTemplateJSON(t *testing.T) {
	fs := int64(100)
	roundTrip(t, PodTemplate{
		ID: "jupyter-pytorch", DisplayName: "Jupyter + PyTorch", Description: "d", Image: "img@" + digest,
		MinCUDA: CUDAVersion{12, 8}, DefaultDiskGiB: 50, MinDiskGiB: 20, Ports: []PodPort{{Port: 8888, Name: "jupyter"}},
		FSGroup: &fs, Jupyter: true, User: "jovyan",
	}, `{"id":"jupyter-pytorch","displayName":"Jupyter + PyTorch","description":"d","image":"img@`+digest+`",`+
		`"minCuda":{"major":12,"minor":8},"defaultDiskGiB":50,"minDiskGiB":20,"ports":[{"port":8888,"name":"jupyter"}],`+
		`"fsGroup":100,"jupyter":true,"user":"jovyan"}`)
}

func TestAgentStatusJSONPods(t *testing.T) {
	// Without pods: the old wire format, byte for byte, so old hubs are unaffected.
	old := AgentStatus{AgentVersion: "v0.8.0", NodeCount: 1, Endpoints: []EndpointStatus{}, PresentEndpointIDs: []string{}}
	roundTrip(t, old, `{"agentVersion":"v0.8.0","kubernetesVersion":"","nodeCount":1,"gpuAllocatable":0,"appliedRevision":0,`+
		`"endpoints":[],"presentEndpointIds":[]}`)

	at := time.Date(2026, 11, 30, 9, 0, 0, 0, time.UTC)
	withPods := old
	withPods.PodsSupported = true
	withPods.Nodes = []NodeInventory{{Name: "gpu-1", Ready: true, GPUProduct: "NVIDIA-A40", GPUAllocatable: 2, CPUAllocatableMilli: 8000, MemoryAllocatableBytes: 1 << 30}}
	withPods.StorageClasses = []StorageClassInfo{{Name: "standard", Provisioner: "rancher.io/local-path", Default: true}}
	withPods.Pods = []PodStatus{{ID: "pod-k3jax2m4pq", Phase: PodPending, Message: "creating", ScheduledAt: &at}}
	withPods.PresentPodIDs = []string{"pod-k3jax2m4pq"}
	withPods.PresentNamespaces = []string{"hub-u-abcdefghij"}
	roundTrip(t, withPods, `{"agentVersion":"v0.8.0","kubernetesVersion":"","nodeCount":1,"gpuAllocatable":0,"appliedRevision":0,`+
		`"endpoints":[],"presentEndpointIds":[],"podsSupported":true,`+
		`"nodes":[{"name":"gpu-1","ready":true,"gpuProduct":"NVIDIA-A40","gpuAllocatable":2,"gpuAllocated":0,"cpuAllocatableMilli":8000,"memoryAllocatableBytes":1073741824}],`+
		`"storageClasses":[{"name":"standard","provisioner":"rancher.io/local-path","default":true}],`+
		`"pods":[{"id":"pod-k3jax2m4pq","phase":"Pending","message":"creating","scheduledAt":"2026-11-30T09:00:00Z","restarts":0}],`+
		`"presentPodIds":["pod-k3jax2m4pq"],"presentNamespaces":["hub-u-abcdefghij"]}`)
}

func TestDesiredStateJSONPods(t *testing.T) {
	// JSON from a hub without pods still decodes, with the new fields empty.
	var d DesiredState
	if err := json.Unmarshal([]byte(`{"revision":3,"namespace":"hub-workloads","objects":[{"kind":"Service"}]}`), &d); err != nil {
		t.Fatal(err)
	}
	if d.Revision != 3 || d.Namespace != "hub-workloads" || len(d.Objects) != 1 ||
		d.Namespaces != nil || d.DeletePVCs != nil || d.DeleteNamespaces != nil || d.RestartPods != nil {
		t.Fatalf("old desired state decoded as %+v", d)
	}
	// And an old-style value encodes as before.
	b, err := json.Marshal(DesiredState{Revision: 3, Namespace: "hub-workloads", Objects: []json.RawMessage{}})
	if err != nil || string(b) != `{"revision":3,"namespace":"hub-workloads","objects":[]}` {
		t.Fatalf("old-style encoding: %s, %v", b, err)
	}

	roundTrip(t, DesiredState{
		Revision: 4, Namespace: "hub-workloads", Objects: []json.RawMessage{json.RawMessage(`{"kind":"Namespace"}`)},
		Namespaces:       []string{"hub-workloads", "hub-u-abcdefghij"},
		DeletePVCs:       []ObjectRef{{Namespace: "hub-u-abcdefghij", Name: "pod-k3jax2m4pq-data"}},
		DeleteNamespaces: []string{"hub-u-bbbbbbbbbb"},
		RestartPods:      []RestartRef{{Namespace: "hub-u-abcdefghij", PodID: "pod-k3jax2m4pq", UID: "0d6e1c1a"}},
	}, `{"revision":4,"namespace":"hub-workloads","objects":[{"kind":"Namespace"}],`+
		`"namespaces":["hub-workloads","hub-u-abcdefghij"],`+
		`"deletePVCs":[{"namespace":"hub-u-abcdefghij","name":"pod-k3jax2m4pq-data"}],`+
		`"deleteNamespaces":["hub-u-bbbbbbbbbb"],`+
		`"restartPods":[{"namespace":"hub-u-abcdefghij","podId":"pod-k3jax2m4pq","uid":"0d6e1c1a"}]}`)
}

func TestCreatePodRequestJSON(t *testing.T) {
	var r CreatePodRequest
	if err := json.Unmarshal([]byte(`{"clusterId":"c-k3jax2m4pq","name":"x","template":"pytorch","gpuProduct":"NVIDIA-A40","gpus":1,"diskGiB":20}`), &r); err != nil {
		t.Fatal(err)
	}
	if r.Ports != nil || r.Command != nil || r.Args != nil {
		t.Fatal("absent ports, command and args stay nil, so the template's apply")
	}
	roundTrip(t, ClusterPodSettings{MaxDiskGiB: 200, PodEgressAllowCIDRs: []string{"10.0.0.0/8"}},
		`{"maxDiskGiB":200,"podEgressAllowCidrs":["10.0.0.0/8"]}`)
}

func TestPodEventListJSON(t *testing.T) {
	at := time.Date(2026, 11, 30, 10, 0, 5, 0, time.UTC)
	roundTrip(t, PodEventList{
		Items: []PodEvent{
			{Source: PodEventSourceHub, Time: at, Type: "pod.created", Message: "created", Actor: "local:alice"},
			{Source: PodEventSourceKubernetes, Time: at, Type: "Normal", Reason: "Pulling", Message: "m", Object: "Pod/p-0", Count: 2},
		},
		KubernetesEvents: KubernetesEventsAvailable,
	}, `{"items":[{"source":"hub","time":"2026-11-30T10:00:05Z","type":"pod.created","message":"created","actor":"local:alice"},`+
		`{"source":"kubernetes","time":"2026-11-30T10:00:05Z","type":"Normal","reason":"Pulling","message":"m","object":"Pod/p-0","count":2}],"kubernetesEvents":"available"}`)
	roundTrip(t, PodEventList{Items: []PodEvent{}, KubernetesEvents: KubernetesEventsUnavailable},
		`{"items":[],"kubernetesEvents":"unavailable"}`)
}

func TestEventPodID(t *testing.T) {
	at := time.Date(2026, 11, 30, 10, 0, 0, 0, time.UTC)
	roundTrip(t, Event{ID: 1, ClusterID: "c-1", PodID: "pod-1", Type: "pod.created", Message: "m", CreatedAt: at},
		`{"id":1,"clusterId":"c-1","podId":"pod-1","type":"pod.created","message":"m","createdAt":"2026-11-30T10:00:00Z"}`)
	roundTrip(t, Event{ID: 2, Type: "cluster.created", Message: "m", CreatedAt: at},
		`{"id":2,"type":"cluster.created","message":"m","createdAt":"2026-11-30T10:00:00Z"}`)
	if CodePodNotRunning != "pod_not_running" || CodeTooManySessions != "too_many_sessions" {
		t.Fatal("pod error codes changed: hubctl and the portal match on these strings")
	}
}

func TestPodLinkTypes(t *testing.T) {
	if CodeLinksDisabled != "links_disabled" || PodLinkTicketTTL != time.Minute {
		t.Fatal("constants changed")
	}
	if (CreatePodLinkRequest{Port: 8888}).Validate() != nil {
		t.Error("8888 rejected")
	}
	for _, p := range []int{0, -1, 65536} {
		if (CreatePodLinkRequest{Port: p}).Validate() == nil {
			t.Errorf("port %d accepted", p)
		}
	}
	b, err := json.Marshal(PodPort{Port: 8888, PathMode: PathKeep})
	if err != nil || string(b) != `{"port":8888,"pathMode":"keep"}` {
		t.Errorf("PodPort JSON = %s %v", b, err)
	}
}
