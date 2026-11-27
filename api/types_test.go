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

func TestCreateInferenceRequestNilDefaults(t *testing.T) {
	var r CreateInferenceRequest
	if err := json.Unmarshal([]byte(`{"clusterId":"c-abcdefghij","name":"x","runtime":"mock","model":"m"}`), &r); err != nil {
		t.Fatal(err)
	}
	if r.GPUs != nil || r.Replicas != nil {
		t.Fatal("absent gpus/replicas must stay nil so runtime defaults apply")
	}
}
