package api

import (
	"errors"
	"fmt"
	"net/url"
	"strings"
	"testing"
)

const digest = "sha256:0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"

func TestValidImageRef(t *testing.T) {
	for _, s := range []string{
		"ubuntu",
		"ubuntu:24.04",
		"nvcr.io/nvidia/pytorch:24.10-py3",
		"quay.io/jupyter/pytorch-notebook:cuda12-2025-01-01",
		"localhost:5000/a/b@" + digest,
		"ghcr.io/org/img:tag@" + digest,
		"ubuntu@" + digest,
		"registry:5000/team/img",
		"my_org/my__img/sub-dir.x:Tag_1",
		"docker.io/library/busybox:1.37",
		strings.Repeat("a", MaxImageRefLen),
	} {
		if !ValidImageRef(s) {
			t.Errorf("ValidImageRef(%q) = false, want true", s)
		}
	}
	for _, s := range []string{
		"",
		"Ubuntu",
		"ubuntu:",
		"a b",
		"ubuntu:tag with space",
		"@" + digest,
		"@sha256:abc",
		"ubuntu@sha256:abc",
		"-x/y",
		"x/-y",
		"ubuntu:.tag",
		"ubuntu::tag",
		"/ubuntu",
		"ubuntu/",
		"a//b",
		"ubuntu:" + strings.Repeat("t", 129),
		"ubuntu@sha512:" + strings.Repeat("a", 128),
		"MyRegistry/img",
		"https://ghcr.io/org/img",
		"img\n",
		strings.Repeat("a", MaxImageRefLen+1),
	} {
		if ValidImageRef(s) {
			t.Errorf("ValidImageRef(%q) = true, want false", s)
		}
	}
}

func TestValidPortName(t *testing.T) {
	for _, s := range []string{"http", "jupyter", "p8888", "a", "web-ui", strings.Repeat("a", 15)} {
		if !ValidPortName(s) {
			t.Errorf("%q should be valid", s)
		}
	}
	for _, s := range []string{"", "8888", "-http", "http-", "web--ui", "HTTP", "web_ui", strings.Repeat("a", 16)} {
		if ValidPortName(s) {
			t.Errorf("%q should be invalid", s)
		}
	}
}

func pytorchTemplate() PodTemplate {
	return PodTemplate{ID: "pytorch", Image: "nvcr.io/nvidia/pytorch:24.10-py3@" + digest, MinCUDA: CUDAVersion{12, 4},
		DefaultDiskGiB: 50, MinDiskGiB: 20}
}

func customTemplate() PodTemplate {
	return PodTemplate{ID: "custom", Custom: true, DefaultDiskGiB: 50, MinDiskGiB: 10}
}

func validPodRequest() CreatePodRequest {
	return CreatePodRequest{
		ClusterID: "c-k3jax2m4pq", Name: "my-pod", Template: "pytorch",
		GPUProduct: "NVIDIA-H100-80GB-HBM3", GPUs: 1, DiskGiB: 50,
	}
}

func TestCreatePodRequestValidate(t *testing.T) {
	tooManyEnv := map[string]string{}
	for i := range MaxPodEnv + 1 {
		tooManyEnv[fmt.Sprintf("K%d", i)] = "v"
	}
	maxEnv := map[string]string{}
	for i := range MaxPodEnv {
		maxEnv[fmt.Sprintf("K%d", i)] = strings.Repeat("v", MaxEnvValueLen)
	}
	manyPorts := make([]PodPort, MaxPodPorts+1)
	for i := range manyPorts {
		manyPorts[i] = PodPort{Port: 8000 + i}
	}
	tests := []struct {
		name       string
		tpl        PodTemplate
		custom     bool // allowCustomImage
		mutate     func(r *CreatePodRequest)
		wantFields []string
	}{
		{"valid template pod", pytorchTemplate(), false, func(*CreatePodRequest) {}, nil},
		{"valid template pod, everything set", pytorchTemplate(), false, func(r *CreatePodRequest) {
			r.GPUs, r.DiskGiB = MaxPodGPUs, MaxPodDiskGiB
			r.Env = maxEnv
			r.Ports = []PodPort{{Port: 8888, Name: "jupyter", Protocol: "TCP"}, {Port: 22}, {Port: 65535, Name: "x1"}}
			r.Command = []string{"/bin/bash", "-c"}
			r.Args = []string{strings.Repeat("é", MaxPodArgLen)}
		}, nil},
		{"valid custom image", customTemplate(), true, func(r *CreatePodRequest) {
			r.Template, r.Image = "custom", "ghcr.io/org/img:tag@"+digest
		}, nil},
		{"min disk", pytorchTemplate(), false, func(r *CreatePodRequest) { r.DiskGiB = 20 }, nil},
		{"shared GPU product", pytorchTemplate(), false, func(r *CreatePodRequest) { r.GPUProduct = "NVIDIA-A40-SHARED" }, nil},

		{"clusterId", pytorchTemplate(), false, func(r *CreatePodRequest) { r.ClusterID = "edge-1" }, []string{"clusterId"}},
		{"name empty", pytorchTemplate(), false, func(r *CreatePodRequest) { r.Name = "" }, []string{"name"}},
		{"name uppercase", pytorchTemplate(), false, func(r *CreatePodRequest) { r.Name = "My-Pod" }, []string{"name"}},
		{"name too long", pytorchTemplate(), false, func(r *CreatePodRequest) { r.Name = strings.Repeat("a", 33) }, []string{"name"}},
		{"template empty", pytorchTemplate(), false, func(r *CreatePodRequest) { r.Template = "" }, []string{"template"}},
		{"custom not allowed", customTemplate(), false, func(r *CreatePodRequest) {
			r.Template, r.Image = "custom", "ubuntu:24.04"
		}, []string{"template"}},
		{"custom without image", customTemplate(), true, func(r *CreatePodRequest) { r.Template = "custom" }, []string{"image"}},
		{"image with a template", pytorchTemplate(), true, func(r *CreatePodRequest) { r.Image = "ubuntu" }, []string{"image"}},
		{"image invalid", customTemplate(), true, func(r *CreatePodRequest) { r.Template, r.Image = "custom", "Ubuntu:latest" }, []string{"image"}},
		{"image too long", customTemplate(), true, func(r *CreatePodRequest) {
			r.Template, r.Image = "custom", strings.Repeat("a", MaxImageRefLen+1)
		}, []string{"image"}},
		{"gpuProduct other model", pytorchTemplate(), false, func(r *CreatePodRequest) { r.GPUProduct = "NVIDIA-RTX-A4000" }, []string{"gpuProduct"}},
		{"gpuProduct MIG", pytorchTemplate(), false, func(r *CreatePodRequest) { r.GPUProduct = "NVIDIA-H100-80GB-HBM3-MIG-1g.10gb" }, []string{"gpuProduct"}},
		{"gpuProduct empty", pytorchTemplate(), false, func(r *CreatePodRequest) { r.GPUProduct = "" }, []string{"gpuProduct"}},
		{"gpuProduct too long", pytorchTemplate(), false, func(r *CreatePodRequest) { r.GPUProduct = "NVIDIA-H100-" + strings.Repeat("x", 60) }, []string{"gpuProduct"}},
		{"gpus 0", pytorchTemplate(), false, func(r *CreatePodRequest) { r.GPUs = 0 }, []string{"gpus"}},
		{"gpus 9", pytorchTemplate(), false, func(r *CreatePodRequest) { r.GPUs = 9 }, []string{"gpus"}},
		{"disk below 10", customTemplate(), true, func(r *CreatePodRequest) { r.Template, r.Image, r.DiskGiB = "custom", "ubuntu", 9 }, []string{"diskGiB"}},
		{"disk above 2048", pytorchTemplate(), false, func(r *CreatePodRequest) { r.DiskGiB = 2049 }, []string{"diskGiB"}},
		{"disk below template min", pytorchTemplate(), false, func(r *CreatePodRequest) { r.DiskGiB = 19 }, []string{"diskGiB"}},
		{"too many env", pytorchTemplate(), false, func(r *CreatePodRequest) { r.Env = tooManyEnv }, []string{"env"}},
		{"env key invalid", pytorchTemplate(), false, func(r *CreatePodRequest) { r.Env = map[string]string{"1X": "v"} }, []string{`env["1X"]`}},
		{"env NVIDIA_", pytorchTemplate(), false, func(r *CreatePodRequest) {
			r.Env = map[string]string{"NVIDIA_VISIBLE_DEVICES": "all"}
		}, []string{"env.NVIDIA_VISIBLE_DEVICES"}},
		{"env nvidia_ any case", pytorchTemplate(), false, func(r *CreatePodRequest) {
			r.Env = map[string]string{"nvidia_driver_capabilities": "all"}
		}, []string{"env.nvidia_driver_capabilities"}},
		{"env value too long", pytorchTemplate(), false, func(r *CreatePodRequest) {
			r.Env = map[string]string{"A": strings.Repeat("v", MaxEnvValueLen+1)}
		}, []string{"env.A"}},
		{"too many ports", pytorchTemplate(), false, func(r *CreatePodRequest) { r.Ports = manyPorts }, []string{"ports"}},
		{"port 0", pytorchTemplate(), false, func(r *CreatePodRequest) { r.Ports = []PodPort{{Port: 0}} }, []string{"ports[0].port"}},
		{"port 65536", pytorchTemplate(), false, func(r *CreatePodRequest) { r.Ports = []PodPort{{Port: 65536}} }, []string{"ports[0].port"}},
		{"ssh port reserved", pytorchTemplate(), false, func(r *CreatePodRequest) { r.Ports = []PodPort{{Port: 8080}, {Port: SSHPort}} }, []string{"ports[1].port"}},
		{"duplicate port", pytorchTemplate(), false, func(r *CreatePodRequest) {
			r.Ports = []PodPort{{Port: 8888}, {Port: 8888}}
		}, []string{"ports[1].port"}},
		{"port name invalid", pytorchTemplate(), false, func(r *CreatePodRequest) {
			r.Ports = []PodPort{{Port: 80, Name: "8080"}}
		}, []string{"ports[0].name"}},
		{"port name too long", pytorchTemplate(), false, func(r *CreatePodRequest) {
			r.Ports = []PodPort{{Port: 80, Name: strings.Repeat("a", 16)}}
		}, []string{"ports[0].name"}},
		{"duplicate port name", pytorchTemplate(), false, func(r *CreatePodRequest) {
			r.Ports = []PodPort{{Port: 80, Name: "web"}, {Port: 81, Name: "web"}}
		}, []string{"ports[1].name"}},
		{"port protocol UDP", pytorchTemplate(), false, func(r *CreatePodRequest) {
			r.Ports = []PodPort{{Port: 53, Protocol: "UDP"}}
		}, []string{"ports[0].protocol"}},
		{"port path mode", pytorchTemplate(), false, func(r *CreatePodRequest) {
			r.Ports = []PodPort{{Port: 80, PathMode: PathKeep}, {Port: 81, PathMode: PathStrip}, {Port: 82, PathMode: "rewrite"}}
		}, []string{"ports[2].pathMode"}},
		{"too many command items", pytorchTemplate(), false, func(r *CreatePodRequest) {
			r.Command = make([]string, MaxPodArgs+1)
		}, []string{"command"}},
		{"empty arg", pytorchTemplate(), false, func(r *CreatePodRequest) { r.Args = []string{"a", ""} }, []string{"args[1]"}},
		{"arg too long", pytorchTemplate(), false, func(r *CreatePodRequest) {
			r.Args = []string{strings.Repeat("a", MaxPodArgLen+1)}
		}, []string{"args[0]"}},
		{"arg with NUL", pytorchTemplate(), false, func(r *CreatePodRequest) { r.Command = []string{"a\x00b"} }, []string{"command[0]"}},
		{"all errors at once", customTemplate(), false, func(r *CreatePodRequest) {
			*r = CreatePodRequest{
				ClusterID: "x", Name: "-", Template: "custom", GPUProduct: "Tesla-T4", GPUs: 0, DiskGiB: 0,
				Env:   map[string]string{"NVIDIA_X": "1"},
				Ports: []PodPort{{Port: -1}}, Command: []string{""}, Args: []string{"\x00"},
			}
		}, []string{"clusterId", "name", "template", "image", "gpuProduct", "gpus", "diskGiB", "env.NVIDIA_X", "ports[0].port", "command[0]", "args[0]"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := validPodRequest()
			tt.mutate(&r)
			err := r.Validate(tt.tpl, tt.custom)
			if len(tt.wantFields) == 0 {
				if err != nil {
					t.Fatalf("want valid, got %v", err)
				}
				return
			}
			assertFieldErrors(t, err, tt.wantFields...)
		})
	}

	err := func() error {
		r := validPodRequest()
		r.Template, r.Image = "custom", "ubuntu"
		return r.Validate(customTemplate(), false)
	}()
	if err == nil || !strings.Contains(err.Error(), "template: custom images are not allowed") {
		t.Errorf("custom image refusal = %v", err)
	}
}

func TestClusterPodSettingsValidate(t *testing.T) {
	tests := []struct {
		name       string
		in         ClusterPodSettings
		wantFields []string
	}{
		{"zero", ClusterPodSettings{}, nil},
		{"full", ClusterPodSettings{
			StorageClass: "local-path", MaxDiskGiB: 500, RuntimeClassName: "nvidia",
			PodEgressAllowCIDRs: []string{"10.20.0.0/16", "192.168.1.10/32", "fd00::/8"},
			HTTPProxy:           "http://proxy.example:3128", HTTPSProxy: "https://proxy.example:3129",
			NoProxy: "localhost,127.0.0.1,.svc,.cluster.local,10.0.0.0/8",
		}, nil},
		{"max disk bounds", ClusterPodSettings{MaxDiskGiB: MaxPodDiskGiB}, nil},
		{"max disk too small", ClusterPodSettings{MaxDiskGiB: 9}, []string{"maxDiskGiB"}},
		{"max disk too big", ClusterPodSettings{MaxDiskGiB: 2049}, []string{"maxDiskGiB"}},
		{"max disk negative", ClusterPodSettings{MaxDiskGiB: -1}, []string{"maxDiskGiB"}},
		{"storage class", ClusterPodSettings{StorageClass: "Local_Path"}, []string{"storageClass"}},
		{"storage class too long", ClusterPodSettings{StorageClass: strings.Repeat("a", 254)}, []string{"storageClass"}},
		{"runtime class", ClusterPodSettings{RuntimeClassName: "nvidia runtime"}, []string{"runtimeClassName"}},
		{"cidr", ClusterPodSettings{PodEgressAllowCIDRs: []string{"10.0.0.0/8", "10.0.0.1"}}, []string{"podEgressAllowCidrs[1]"}},
		{"too many cidrs", ClusterPodSettings{PodEgressAllowCIDRs: make([]string, MaxEgressCIDRs+1)}, []string{"podEgressAllowCidrs"}},
		{"proxy scheme", ClusterPodSettings{HTTPProxy: "socks5://p:1080"}, []string{"httpProxy"}},
		{"proxy relative", ClusterPodSettings{HTTPSProxy: "proxy.example:3128"}, []string{"httpsProxy"}},
		{"proxy too long", ClusterPodSettings{HTTPProxy: "http://p.example/" + strings.Repeat("a", MaxProxyURLLen)}, []string{"httpProxy"}},
		{"noProxy space", ClusterPodSettings{NoProxy: "localhost, .svc"}, []string{"noProxy"}},
		{"noProxy too long", ClusterPodSettings{NoProxy: strings.Repeat("a", MaxNoProxyLen+1)}, []string{"noProxy"}},

		// Tolerations (TOL-1).
		{"tolerations ok", ClusterPodSettings{Tolerations: []PodToleration{
			{Key: "borealis.ai/agent", Operator: "Equal", Value: "true", Effect: "NoSchedule"},
			{Key: "dedicated", Operator: "Exists"},
			{Key: "node.kubernetes.io/unreachable", Operator: "Exists", Effect: "NoExecute", TolerationSeconds: ptr(int64(300))},
			{Key: "Example.COM_x", Operator: "Equal", Effect: "PreferNoSchedule"},
			{Key: strings.Repeat("a", 253) + "/" + strings.Repeat("b", 63), Operator: "Equal", Value: strings.Repeat("v", 63)},
		}}, nil},
		{"too many tolerations", ClusterPodSettings{Tolerations: make([]PodToleration, MaxPodTolerations+1)}, []string{"tolerations"}},
		{"toleration without key", ClusterPodSettings{Tolerations: []PodToleration{
			{Key: "a", Operator: "Exists"}, {Key: "b", Operator: "Exists"}, {Operator: "Exists"},
		}}, []string{"tolerations[2].key"}},
		{"toleration bad keys", ClusterPodSettings{Tolerations: []PodToleration{
			{Key: "/x", Operator: "Exists"}, {Key: "a b", Operator: "Exists"}, {Key: "Bad_Prefix/x", Operator: "Exists"},
			{Key: "x/", Operator: "Exists"}, {Key: strings.Repeat("b", 64), Operator: "Exists"}, {Key: "a/b/c", Operator: "Exists"},
		}}, []string{"tolerations[0].key", "tolerations[1].key", "tolerations[2].key", "tolerations[3].key", "tolerations[4].key", "tolerations[5].key"}},
		{"toleration operator", ClusterPodSettings{Tolerations: []PodToleration{{Key: "a"}, {Key: "a", Operator: "exists"}}},
			[]string{"tolerations[0].operator", "tolerations[1].operator"}},
		{"toleration value with Exists", ClusterPodSettings{Tolerations: []PodToleration{{Key: "a", Operator: "Exists", Value: "x"}}}, []string{"tolerations[0].value"}},
		{"toleration bad values", ClusterPodSettings{Tolerations: []PodToleration{
			{Key: "a", Operator: "Equal", Value: "a b"}, {Key: "a", Operator: "Equal", Value: strings.Repeat("v", 64)}, {Key: "a", Operator: "Equal", Value: "-x"},
		}}, []string{"tolerations[0].value", "tolerations[1].value", "tolerations[2].value"}},
		{"toleration effect", ClusterPodSettings{Tolerations: []PodToleration{{Key: "a", Operator: "Exists", Effect: "noschedule"}}}, []string{"tolerations[0].effect"}},
		{"toleration seconds", ClusterPodSettings{Tolerations: []PodToleration{
			{Key: "a", Operator: "Exists", Effect: "NoSchedule", TolerationSeconds: ptr(int64(60))},
			{Key: "a", Operator: "Exists", TolerationSeconds: ptr(int64(60))},
			{Key: "a", Operator: "Exists", Effect: "NoExecute", TolerationSeconds: ptr(int64(-1))},
		}}, []string{"tolerations[0].tolerationSeconds", "tolerations[1].tolerationSeconds", "tolerations[2].tolerationSeconds"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := tt.in.Validate()
			if len(tt.wantFields) == 0 {
				if err != nil {
					t.Fatalf("want valid, got %v", err)
				}
				return
			}
			assertFieldErrors(t, err, tt.wantFields...)
		})
	}
}

func TestOfferQuery(t *testing.T) {
	q, err := ParseOfferQuery(url.Values{
		"model": {"H100"}, "gpus": {"2"}, "vramMin": {"81920"}, "cudaMin": {"12.10"},
		"diskMin": {"32"}, "cluster": {"c-k3jax2m4pq"}, "sort": {"vram"},
	})
	if err != nil {
		t.Fatal(err)
	}
	want := OfferQuery{Model: GPUModelH100, GPUs: 2, VRAMMinMiB: 81920, CUDAMin: CUDAVersion{12, 10}, DiskMinGiB: 32, ClusterID: "c-k3jax2m4pq", Sort: OfferSortVRAM}
	if q != want {
		t.Fatalf("parsed %+v, want %+v", q, want)
	}
	back, err := ParseOfferQuery(q.Values())
	if err != nil || back != q {
		t.Fatalf("round trip: %+v, %v", back, err)
	}
	if got := want.Values().Encode(); got != "cluster=c-k3jax2m4pq&cudaMin=12.10&diskMin=32&gpus=2&model=H100&sort=vram&vramMin=81920" {
		t.Errorf("Values().Encode() = %s", got)
	}

	q, err = ParseOfferQuery(url.Values{})
	if err != nil || q != (OfferQuery{}) || len(q.Values()) != 0 {
		t.Fatalf("empty query: %+v, %v, %v", q, err, q.Values())
	}

	for name, tt := range map[string]struct {
		q      url.Values
		fields []string
	}{
		"unknown model":   {url.Values{"model": {"A100"}}, []string{"model"}},
		"model case":      {url.Values{"model": {"h100"}}, []string{"model"}},
		"gpus word":       {url.Values{"gpus": {"two"}}, []string{"gpus"}},
		"gpus too many":   {url.Values{"gpus": {"9"}}, []string{"gpus"}},
		"gpus negative":   {url.Values{"gpus": {"-1"}}, []string{"gpus"}},
		"vram":            {url.Values{"vramMin": {"1.5"}}, []string{"vramMin"}},
		"cuda":            {url.Values{"cudaMin": {"12"}}, []string{"cudaMin"}},
		"disk too big":    {url.Values{"diskMin": {"4096"}}, []string{"diskMin"}},
		"cluster":         {url.Values{"cluster": {"edge-1"}}, []string{"cluster"}},
		"sort":            {url.Values{"sort": {"price"}}, []string{"sort"}},
		"repeated":        {url.Values{"model": {"A40", "H100"}}, []string{"model"}},
		"several at once": {url.Values{"model": {"X"}, "gpus": {"x"}, "sort": {"x"}}, []string{"model", "gpus", "sort"}},
	} {
		_, err := ParseOfferQuery(tt.q)
		var ve *ValidationError
		if !errors.As(err, &ve) {
			t.Errorf("%s: want *ValidationError, got %v", name, err)
			continue
		}
		assertFieldErrors(t, err, tt.fields...)
	}
}

func TestAgentStatusValidatePods(t *testing.T) {
	const (
		pod1 = "pod-k3jax2m4pq"
		pod2 = "pod-7hd2kq4wzn"
		ns1  = "hub-u-k3jax2m4pq"
	)
	gpuNode := NodeInventory{
		Name: "gpu-1", Ready: true, GPUProduct: "NVIDIA-H100-80GB-HBM3", GPUMemoryMiB: 81559, GPUFamily: "hopper",
		ComputeMajor: 9, CUDAMajor: 12, CUDAMinor: 4, DriverVersion: "550.54.15", SharingStrategy: "none",
		GPUAllocatable: 8, GPUAllocated: 2, CPUAllocatableMilli: 96000, MemoryAllocatableBytes: 1 << 40,
	}
	full := AgentStatus{
		PodsSupported:     true,
		Nodes:             []NodeInventory{gpuNode, {Name: "cpu-1", Ready: true, CPUAllocatableMilli: 4000}},
		StorageClasses:    []StorageClassInfo{{Name: "local-path", Provisioner: "rancher.io/local-path", Default: true, VolumeBindingMode: "WaitForFirstConsumer", NodeLocal: true}},
		Pods:              []PodStatus{{ID: pod1, Phase: PodRunning, Node: "gpu-1", UID: "0d6e1c1a-5d5b-4e0e-9d4a-1a2b3c4d5e6f", Restarts: 1}, {ID: pod2, Phase: PodStopped}},
		PresentPodIDs:     []string{pod1, pod2},
		PresentNamespaces: []string{ns1},
	}
	if err := full.Validate(); err != nil {
		t.Fatalf("a full status: %v", err)
	}
	limits := AgentStatus{
		Nodes:             make([]NodeInventory, MaxStatusNodes),
		StorageClasses:    make([]StorageClassInfo, MaxStatusStorageClasses),
		PresentNamespaces: nil,
	}
	for i := range limits.Nodes {
		limits.Nodes[i].Name = fmt.Sprintf("n%d", i)
	}
	for i := range limits.StorageClasses {
		limits.StorageClasses[i].Name = fmt.Sprintf("sc%d", i)
	}
	if err := limits.Validate(); err != nil {
		t.Fatalf("at the limits: %v", err)
	}

	tests := []struct {
		name   string
		mutate func(s *AgentStatus)
		fields []string
	}{
		{"too many nodes", func(s *AgentStatus) { s.Nodes = make([]NodeInventory, MaxStatusNodes+1) }, []string{"nodes"}},
		{"node name empty", func(s *AgentStatus) { s.Nodes[1].Name = "" }, []string{"nodes[1].name"}},
		{"node name too long", func(s *AgentStatus) { s.Nodes[0].Name = strings.Repeat("n", 254) }, []string{"nodes[0].name"}},
		{"negative gpus", func(s *AgentStatus) { s.Nodes[0].GPUAllocated = -1 }, []string{"nodes[0].gpuAllocated"}},
		{"negative cpu and memory", func(s *AgentStatus) {
			s.Nodes[0].CPUAllocatableMilli, s.Nodes[0].MemoryAllocatableBytes = -1, -1
		}, []string{"nodes[0].cpuAllocatableMilli", "nodes[0].memoryAllocatableBytes"}},
		{"long product", func(s *AgentStatus) { s.Nodes[0].GPUProduct = strings.Repeat("x", 257) }, []string{"nodes[0].gpuProduct"}},
		{"too many storage classes", func(s *AgentStatus) {
			s.StorageClasses = make([]StorageClassInfo, MaxStatusStorageClasses+1)
		}, []string{"storageClasses"}},
		{"storage class name", func(s *AgentStatus) { s.StorageClasses[0].Name = "" }, []string{"storageClasses[0].name"}},
		{"too many pods", func(s *AgentStatus) { s.Pods = make([]PodStatus, MaxStatusPods+1) }, []string{"pods"}},
		{"pod id", func(s *AgentStatus) { s.Pods[0].ID = "ep-k3jax2m4pq" }, []string{"pods[0].id"}},
		{"duplicate pod", func(s *AgentStatus) { s.Pods[1].ID = pod1 }, []string{"pods[1].id"}},
		{"phase Deleting", func(s *AgentStatus) { s.Pods[0].Phase = PodDeleting }, []string{"pods[0].phase"}},
		{"phase unknown", func(s *AgentStatus) { s.Pods[0].Phase = "Ready" }, []string{"pods[0].phase"}},
		{"long message", func(s *AgentStatus) { s.Pods[0].Message = strings.Repeat("m", MaxPodMessageLen+1) }, []string{"pods[0].message"}},
		{"bad UTF-8", func(s *AgentStatus) { s.Pods[0].Message = "\xff" }, []string{"pods[0].message"}},
		{"negative restarts", func(s *AgentStatus) { s.Pods[0].Restarts = -1 }, []string{"pods[0].restarts"}},
		{"too many present pods", func(s *AgentStatus) { s.PresentPodIDs = make([]string, MaxStatusPods+1) }, []string{"presentPodIds"}},
		{"present pod id", func(s *AgentStatus) { s.PresentPodIDs = []string{"pod-x"} }, []string{"presentPodIds[0]"}},
		{"duplicate present pod", func(s *AgentStatus) { s.PresentPodIDs = []string{pod1, pod1} }, []string{"presentPodIds[1]"}},
		{"too many namespaces", func(s *AgentStatus) {
			s.PresentNamespaces = make([]string, MaxStatusPods+1)
		}, []string{"presentNamespaces"}},
		{"namespace", func(s *AgentStatus) { s.PresentNamespaces = []string{"hub-workloads"} }, []string{"presentNamespaces[0]"}},
		{"duplicate namespace", func(s *AgentStatus) { s.PresentNamespaces = []string{ns1, ns1} }, []string{"presentNamespaces[1]"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := full
			s.Nodes = append([]NodeInventory(nil), full.Nodes...)
			s.StorageClasses = append([]StorageClassInfo(nil), full.StorageClasses...)
			s.Pods = append([]PodStatus(nil), full.Pods...)
			tt.mutate(&s)
			assertFieldErrors(t, s.Validate(), tt.fields...)
		})
	}
}

func TestReportablePodPhase(t *testing.T) {
	for _, p := range []PodPhase{PodPending, PodPulling, PodRunning, PodStopping, PodStopped, PodFailed} {
		if !ReportablePodPhase(p) {
			t.Errorf("%s should be reportable", p)
		}
	}
	for _, p := range []PodPhase{PodDeleting, "", "running", "Ready"} {
		if ReportablePodPhase(p) {
			t.Errorf("%q should not be reportable", p)
		}
	}
}

func ptr[T any](v T) *T { return &v }
