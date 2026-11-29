package api

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
)

// The JSON field names are the contract with the portal and hubctl, so pin a few.
func TestJSONFieldNames(t *testing.T) {
	now := time.Date(2026, 11, 27, 10, 0, 0, 0, time.UTC)
	b, err := json.Marshal(InferenceEndpoint{
		ID: "ep-abcdefghij", ClusterID: "c-abcdefghij", Phase: PhaseReady,
		ReadyReplicas: 1, CreatedAt: now, UpdatedAt: now,
	})
	if err != nil {
		t.Fatal(err)
	}
	s := string(b)
	for _, key := range []string{`"clusterId"`, `"readyReplicas"`, `"createdAt":"2026-11-27T10:00:00Z"`, `"phase":"Ready"`} {
		if !strings.Contains(s, key) {
			t.Errorf("marshalled endpoint missing %s: %s", key, s)
		}
	}
	for _, omitted := range []string{`"cpu"`, `"memory"`, `"extraArgs"`, `"env"`, `"message"`} {
		if strings.Contains(s, omitted) {
			t.Errorf("empty %s should be omitted: %s", omitted, s)
		}
	}
}

// A user's view of an endpoint has exactly these five fields.
func TestInferenceEndpointSummary(t *testing.T) {
	e := InferenceEndpoint{
		ID: "ep-abcdefghij", ClusterID: "c-abcdefghij", ClusterName: "edge-1", Name: "qwen",
		Runtime: "vllm", Model: "Qwen/Qwen2.5-0.5B", GPUs: 1, Replicas: 1, Env: map[string]string{"A": "b"},
		Phase: PhaseReady, Message: "ok", ReadyReplicas: 1, URL: "https://hub.example/ep/ep-abcdefghij/v1",
	}
	b, err := json.Marshal(e.Summary())
	if err != nil {
		t.Fatal(err)
	}
	want := `{"id":"ep-abcdefghij","name":"qwen","model":"Qwen/Qwen2.5-0.5B","phase":"Ready","url":"https://hub.example/ep/ep-abcdefghij/v1"}`
	if string(b) != want {
		t.Errorf("summary = %s\nwant      %s", b, want)
	}
}

func TestCreateInferenceRequestNilDefaults(t *testing.T) {
	var r CreateInferenceRequest
	if err := json.Unmarshal([]byte(`{"clusterId":"c-abcdefghij","name":"x","runtime":"mock","model":"m"}`), &r); err != nil {
		t.Fatal(err)
	}
	if r.GPUs != nil || r.Replicas != nil {
		t.Fatal("absent gpus/replicas must stay nil so runtime defaults apply")
	}
}

func TestAuthJSONFieldNames(t *testing.T) {
	now := time.Date(2026, 11, 27, 10, 0, 0, 0, time.UTC)
	cases := []struct {
		name    string
		v       any
		want    []string
		omitted []string
	}{
		{"user", User{ID: "u-abcdefghij", ProviderID: ProviderLocal, Username: "admin", Role: RoleAdmin, CreatedAt: now},
			[]string{`"providerId":"local"`, `"role":"admin"`, `"mustChangePassword":false`, `"disabled":false`, `"createdAt":"2026-11-27T10:00:00Z"`},
			[]string{`"email"`, `"displayName"`, `"lastLoginAt"`}},
		{"login response", LoginResponse{User: User{ID: "u-abcdefghij"}}, []string{`{"user":{"id":"u-abcdefghij"`}, nil},
		{"token with password flattens login fields",
			CreateTokenWithPasswordRequest{LoginRequest: LoginRequest{Provider: "local", Username: "admin", Password: "p"}, TokenName: "hubctl@h"},
			[]string{`"provider":"local"`, `"username":"admin"`, `"password":"p"`, `"tokenName":"hubctl@h"`},
			[]string{`"LoginRequest"`, `"expiresIn"`}},
		{"change password", ChangePasswordRequest{CurrentPassword: "a", NewPassword: "b"},
			[]string{`"currentPassword":"a"`, `"newPassword":"b"`}, nil},
		{"token response", CreateTokenResponse{Token: APIToken{ID: "t-abcdefghij", Prefix: "abcdefghijkl", CreatedAt: now}, Secret: "hub_pat_x"},
			[]string{`"token":{"id":"t-abcdefghij"`, `"prefix":"abcdefghijkl"`, `"secret":"hub_pat_x"`},
			[]string{`"expiresAt"`, `"lastUsedAt"`, `"userId"`}},
		{"create user response", CreateUserResponse{User: User{ID: "u-abcdefghij"}, TemporaryPassword: "t"},
			[]string{`"user":{`, `"temporaryPassword":"t"`}, nil},
		{"update user omits nil", UpdateUserRequest{Disabled: boolp(true)}, []string{`{"disabled":true}`}, []string{`"role"`}},
		{"reset password", ResetPasswordResponse{TemporaryPassword: "t"}, []string{`{"temporaryPassword":"t"}`}, nil},
		{"provider info", ProviderInfo{ID: "local", Type: "local", DisplayName: "Local account"},
			[]string{`"id":"local"`, `"type":"local"`, `"displayName":"Local account"`}, nil},
		{"system ca", SystemCA{PEM: "x", SHA256: "y"}, []string{`{"pem":"x","sha256":"y"}`}, nil},
		{"event with actor", Event{ID: 1, Type: "auth.login_succeeded", Actor: "local:admin", IP: "192.0.2.1", CreatedAt: now},
			[]string{`"actor":"local:admin"`, `"ip":"192.0.2.1"`}, []string{`"clusterId"`}},
		{"event without actor", Event{ID: 1, Type: "cluster.created", CreatedAt: now}, nil, []string{`"actor"`, `"ip"`}},
		{"error", APIError{Error: "x", Code: CodePasswordChangeRequired}, []string{`"code":"password_change_required"`}, nil},
	}
	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			b, err := json.Marshal(tt.v)
			if err != nil {
				t.Fatal(err)
			}
			s := string(b)
			for _, key := range tt.want {
				if !strings.Contains(s, key) {
					t.Errorf("missing %s: %s", key, s)
				}
			}
			for _, key := range tt.omitted {
				if strings.Contains(s, key) {
					t.Errorf("%s should be omitted: %s", key, s)
				}
			}
		})
	}
}

func TestUpdateUserRequestNilFields(t *testing.T) {
	var r UpdateUserRequest
	if err := json.Unmarshal([]byte(`{"role":"viewer"}`), &r); err != nil {
		t.Fatal(err)
	}
	if r.Role == nil || *r.Role != RoleViewer || r.Disabled != nil {
		t.Fatalf("absent fields must stay nil so they are left unchanged: %+v", r)
	}
}
