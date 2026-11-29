package api

import (
	"slices"
	"testing"
)

// The values are a wire contract with already-installed agents and their
// RBAC bindings: changing one breaks kubectl access, so pin them here.
func TestIdentityConstants(t *testing.T) {
	if HeaderIdentityUser != "X-Hub-Identity-User" || HeaderIdentityGroup != "X-Hub-Identity-Group" {
		t.Fatalf("identity headers changed: %q, %q", HeaderIdentityUser, HeaderIdentityGroup)
	}
	if want := []string{"hub:admins", "hub:operators", "hub:viewers"}; !slices.Equal(KubeGroups(), want) {
		t.Fatalf("KubeGroups() = %v, want %v", KubeGroups(), want)
	}
}

func TestKubeGroupForRole(t *testing.T) {
	tests := []struct {
		role Role
		want string
	}{
		{RoleAdmin, KubeGroupAdmins},
		{RoleOperator, KubeGroupOperators},
		{RoleViewer, KubeGroupViewers},
		{RoleUser, ""}, // no kubectl (spec 13 §1.1)
		{"", ""},       // unknown roles get no group
		{"root", ""},   // never an admin group by accident
		{"Viewer", ""}, // case matters
	}
	for _, tt := range tests {
		if got := KubeGroupForRole(tt.role); got != tt.want {
			t.Errorf("KubeGroupForRole(%q) = %q, want %q", tt.role, got, tt.want)
		}
	}

	g := KubeGroups()
	g[0] = "system:masters"
	if KubeGroups()[0] != KubeGroupAdmins {
		t.Fatal("KubeGroups must return a copy")
	}
}
