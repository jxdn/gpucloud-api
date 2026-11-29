package ids

import "testing"

func TestPodID(t *testing.T) {
	seen := map[string]bool{}
	for range 100 {
		id := NewPodID()
		if !IsPodID(id) || len(id) != len("pod-")+10 {
			t.Fatalf("NewPodID() = %q", id)
		}
		if seen[id] {
			t.Fatalf("duplicate %q", id)
		}
		seen[id] = true
	}
	for _, s := range []string{"", "pod-", "pod-abcdefghi", "pod-abcdefghijk", "pod-ABCDEFGHIJ", "pod-abcdefgh01", "c-abcdefghij", "pod-pod-abcdef"} {
		if IsPodID(s) {
			t.Errorf("IsPodID(%q) = true", s)
		}
	}
}

func TestPodNamespace(t *testing.T) {
	if got := PodNamespace("u-abcdefghij"); got != "hub-u-abcdefghij" {
		t.Errorf("PodNamespace = %q", got)
	}
	for _, bad := range []string{"", "u-", "c-abcdefghij", "u-ABCDEFGHIJ", "u-abcdefghij/x", "../u-abcdefghij"} {
		if got := PodNamespace(bad); got != "" {
			t.Errorf("PodNamespace(%q) = %q, want \"\"", bad, got)
		}
	}
	if !IsPodNamespace(PodNamespace(NewUserID())) {
		t.Error("a new user's namespace is not a pod namespace")
	}
	for _, ns := range []string{"", "hub-workloads", "hub-system", "hub-u-abcdefghi", "hub-u-abcdefghijk", "hub-u-ABCDEFGHIJ",
		"hub-c-abcdefghij", "xhub-u-abcdefghij", "hub-u-abcdefghij-x", "kube-system"} {
		if IsPodNamespace(ns) {
			t.Errorf("IsPodNamespace(%q) = true", ns)
		}
	}
}
