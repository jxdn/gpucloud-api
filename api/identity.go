package api

// Kube proxy identity (doc 10 §9). The hub removes every client-sent
// Impersonate-* and X-Hub-Identity-* header, then sets these two from the
// caller's principal; the agent validates them and turns them into
// Impersonate-User and Impersonate-Group.
const (
	HeaderIdentityPrefix = "X-Hub-Identity-"
	HeaderIdentityUser   = HeaderIdentityPrefix + "User"  // hub:<providerId>:<username>
	HeaderIdentityGroup  = HeaderIdentityPrefix + "Group" // one of the KubeGroup* values
)

// Kubernetes groups the hub roles impersonate. The install manifest binds them
// to the ClusterRoles cluster-admin, edit and view (doc 10 §2, §9.3).
const (
	KubeGroupAdmins    = "hub:admins"
	KubeGroupOperators = "hub:operators"
	KubeGroupViewers   = "hub:viewers"
	// KubeGroupUsers is the group of the user role on pod endpoints only
	// (logs, exec, port-forward; spec 13 §5.5). No ClusterRoleBinding names
	// it: each user's RoleBinding hub-pod-user in their own namespace binds
	// the user, not the group (spec 13 §3.1, §4.3).
	KubeGroupUsers = "hub:users"
)

// KubeGroups returns the three groups an agent may impersonate, admins first.
// The slice is a fresh copy.
func KubeGroups() []string {
	return []string{KubeGroupAdmins, KubeGroupOperators, KubeGroupViewers}
}

// KubeGroupForRole returns the group a hub role impersonates, or "" for a
// role with no kubectl access: user (doc 10 §2, spec 13 §1.1), and any
// unknown role. The hub refuses /k8s/* to a caller without a group, and the
// install manifest binds no group for users.
func KubeGroupForRole(r Role) string {
	switch r {
	case RoleAdmin:
		return KubeGroupAdmins
	case RoleOperator:
		return KubeGroupOperators
	case RoleViewer:
		return KubeGroupViewers
	default:
		return ""
	}
}

// PodIdentityGroup is the group the hub sends on pod endpoints (logs, exec,
// port-forward; spec 13 §5.5): KubeGroupForRole(r), except that a user, who
// has no kubectl, gets KubeGroupUsers. "" for unknown roles.
func PodIdentityGroup(r Role) string {
	if r == RoleUser {
		return KubeGroupUsers
	}
	return KubeGroupForRole(r)
}

// AgentKubeGroups returns every group the agent accepts in
// X-Hub-Identity-Group: KubeGroups() plus KubeGroupUsers (spec 13 §4.3).
// The slice is a fresh copy.
func AgentKubeGroups() []string {
	return append(KubeGroups(), KubeGroupUsers)
}
