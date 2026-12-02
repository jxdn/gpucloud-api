package api

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"
	"time"
)

func TestClusterResourcesJSON(t *testing.T) {
	usage := int64(1500)
	in := ClusterResources{
		Nodes: []NodeResources{{
			Name: "gpu-1", Ready: true, GPUProduct: "NVIDIA-A100-SXM4-80GB",
			ResourceTotals: ResourceTotals{CPUCapacityMilli: 8000, CPUUsageMilli: &usage, GPUCapacity: 4, PodCount: 3},
		}},
		Totals:           ResourceTotals{CPUCapacityMilli: 8000, GPUCapacity: 4, PodCount: 3},
		MetricsAvailable: false,
		MetricsMessage:   "metrics-server is not installed",
	}
	b, err := json.Marshal(in)
	if err != nil {
		t.Fatal(err)
	}
	s := string(b)
	// The node's amounts are flat, usage is left out when unknown.
	for _, want := range []string{
		`{"name":"gpu-1","ready":true,"unschedulable":false,"gpuProduct":"NVIDIA-A100-SXM4-80GB","cpuCapacityMilli":8000,`,
		`"cpuUsageMilli":1500,`,
		`"totals":{"cpuCapacityMilli":8000,"cpuAllocatableMilli":0,"cpuRequestedMilli":0,"memoryCapacityBytes":0,`,
		`"metricsAvailable":false,"metricsMessage":"metrics-server is not installed"}`,
	} {
		if !strings.Contains(s, want) {
			t.Errorf("JSON = %s, want it to contain %s", s, want)
		}
	}
	if strings.Contains(s, `"totals":{"cpuCapacityMilli":8000,"cpuAllocatableMilli":0,"cpuRequestedMilli":0,"cpuUsageMilli"`) {
		t.Errorf("a nil usage is left out: %s", s)
	}
	var out ClusterResources
	if err := json.Unmarshal(b, &out); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(out, in) {
		t.Errorf("round trip = %+v, want %+v", out, in)
	}
}

func TestClusterPodListJSON(t *testing.T) {
	in := ClusterPodList{
		Namespaces: []string{"default", "hub-workloads"},
		Pods: []ClusterPod{{
			Namespace: "hub-workloads", Name: "p-1", Phase: "Running", Ready: "1/1", Restarts: 2, Node: "gpu-1",
			CreatedAt: time.Date(2026, 12, 2, 9, 0, 0, 0, time.UTC), CPURequestMilli: 500, MemoryRequestBytes: 1 << 30,
			GPURequest: 1, OwnerKind: "StatefulSet", HubPodID: "pod-abc",
		}},
	}
	b, err := json.Marshal(in)
	if err != nil {
		t.Fatal(err)
	}
	want := `{"namespaces":["default","hub-workloads"],"pods":[{"namespace":"hub-workloads","name":"p-1","phase":"Running",` +
		`"ready":"1/1","restarts":2,"node":"gpu-1","createdAt":"2026-12-02T09:00:00Z","cpuRequestMilli":500,` +
		`"memoryRequestBytes":1073741824,"gpuRequest":1,"ownerKind":"StatefulSet","hubPodId":"pod-abc"}]}`
	if string(b) != want {
		t.Errorf("JSON = %s\nwant   %s", b, want)
	}
	var out ClusterPodList
	if err := json.Unmarshal(b, &out); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(out, in) {
		t.Errorf("round trip = %+v, want %+v", out, in)
	}
}
