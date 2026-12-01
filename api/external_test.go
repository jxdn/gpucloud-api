package api

import (
	"net/netip"
	"strings"
	"testing"
)

func TestCheckUpstreamURL(t *testing.T) {
	ok := []string{
		"http://10.1.2.3:8000/v1",
		"https://vllm.example.edu/v1",
		"http://192.168.1.5/v1",
		"http://172.20.0.9:8000",
		"http://[2001:db8::1]:8000/v1",
	}
	for _, u := range ok {
		if why := CheckUpstreamURL(u); why != "" {
			t.Errorf("CheckUpstreamURL(%q) = %q, want ok", u, why)
		}
	}
	bad := []string{
		"",
		"ftp://10.1.2.3/v1",
		"file:///etc/passwd",
		"10.1.2.3:8000/v1",
		"http:///v1",
		"http://user:pw@10.1.2.3/v1",
		"http://10.1.2.3/v1?x=1",
		"http://10.1.2.3/v1#frag",
		"http://10.1.2.3:0/v1",
		"http://localhost:8000/v1",
		"http://LOCALHOST./v1",
		"http://foo.localhost/v1",
		"http://hub:8081/upstream",
		"http://litellm:4000",
		"http://litellm-db:5432",
		"http://gateway",
		"http://portal",
		"http://127.0.0.1:8000/v1",
		"http://127.9.9.9/v1",
		"http://0.0.0.0/v1",
		"http://[::1]:8000/v1",
		"http://[::ffff:127.0.0.1]/v1",
		"http://169.254.169.254/latest/meta-data",
		"http://[fe80::1]/v1",
		"http://[fd00:ec2::254]/v1",
		"http://224.0.0.1/v1",
		"http://" + strings.Repeat("a", MaxUpstreamURLLen) + "/v1",
	}
	for _, u := range bad {
		if CheckUpstreamURL(u) == "" {
			t.Errorf("CheckUpstreamURL(%q) = ok, want refused", u)
		}
	}
	if CheckUpstreamURL("http://my-litellm:4000/v1", "my-litellm") == "" {
		t.Error("an extra blocked host was allowed")
	}
}

func TestBlockedUpstreamIP(t *testing.T) {
	for ip, blocked := range map[string]bool{
		"10.0.0.1": false, "8.8.8.8": false, "127.0.0.1": true, "169.254.169.254": true,
		"::1": true, "::": true, "fe80::1": true, "fd00:ec2::254": true, "fd00::1": false,
	} {
		if got := BlockedUpstreamIP(netip.MustParseAddr(ip)) != ""; got != blocked {
			t.Errorf("BlockedUpstreamIP(%s) blocked = %v, want %v", ip, got, blocked)
		}
	}
}

func TestCreateExternalEndpointRequestValidate(t *testing.T) {
	good := CreateExternalEndpointRequest{Name: "lab-vllm", UpstreamURL: "http://10.1.2.3:8000/v1", Model: "meta-llama/Llama-3.1-8B-Instruct", APIKey: "abc"}
	if err := good.Validate(); err != nil {
		t.Fatalf("Validate() = %v", err)
	}
	bad := CreateExternalEndpointRequest{Name: "Bad_Name", DisplayName: strings.Repeat("x", MaxDisplayNameLen+1),
		UpstreamURL: "http://localhost/v1", Model: " m", APIKey: "a b"}
	err := bad.Validate()
	if err == nil {
		t.Fatal("Validate() = nil, want errors")
	}
	for _, f := range []string{"name:", "displayName:", "upstreamURL:", "model:", "apiKey:"} {
		if !strings.Contains(err.Error(), f) {
			t.Errorf("error %q lacks %s", err, f)
		}
	}
	if err := (CreateExternalEndpointRequest{Name: "x", UpstreamURL: "http://10.0.0.1"}).Validate(); err == nil || !strings.Contains(err.Error(), "model: is required") {
		t.Errorf("missing model: %v", err)
	}
}
