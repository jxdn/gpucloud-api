package version

import (
	"runtime/debug"
	"testing"
)

func TestAPIVersionFrom(t *testing.T) {
	tests := []struct {
		name string
		bi   debug.BuildInfo
		want string
	}{
		{"tagged dependency", debug.BuildInfo{
			Main: debug.Module{Path: "github.com/jxdn/gpucloud-agent", Version: "v0.0.0-20261128124739-c3065735943f"},
			Deps: []*debug.Module{{Path: "github.com/coder/websocket", Version: "v1.8.15"}, {Path: ModulePath, Version: "v0.6.0"}},
		}, "v0.6.0"},
		{"pseudo-version", debug.BuildInfo{
			Deps: []*debug.Module{{Path: ModulePath, Version: "v0.6.1-0.20261129120000-abcdef123456"}},
		}, "v0.6.1-0.20261129120000-abcdef123456"},
		{"workspace build", debug.BuildInfo{
			Deps: []*debug.Module{{Path: ModulePath, Version: "(devel)"}},
		}, ""},
		{"replaced by a tag", debug.BuildInfo{
			Deps: []*debug.Module{{Path: ModulePath, Version: "v0.5.0", Replace: &debug.Module{Path: "example.test/fork", Version: "v0.6.2"}}},
		}, "v0.6.2"},
		{"replaced by a directory", debug.BuildInfo{
			Deps: []*debug.Module{{Path: ModulePath, Version: "v0.5.0", Replace: &debug.Module{Path: "../gpucloud-api"}}},
		}, ""},
		{"main module", debug.BuildInfo{Main: debug.Module{Path: ModulePath, Version: "(devel)"}}, ""},
		{"not linked", debug.BuildInfo{Deps: []*debug.Module{{Path: "github.com/coder/websocket", Version: "v1.8.15"}}}, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := apiVersionFrom(&tt.bi); got != tt.want {
				t.Fatalf("apiVersionFrom() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestAPIVersionInTests(t *testing.T) {
	// A test binary of this module has no version for it: unknown, not a panic.
	if got := APIVersion(); got != "" && APIMinor(got) == "" {
		t.Fatalf("APIVersion() = %q, neither empty nor a version", got)
	}
}

func TestAPIMinor(t *testing.T) {
	tests := map[string]string{
		"v0.6.0":                               "v0.6",
		"v0.6.12":                              "v0.6",
		"v1.20.3":                              "v1.20",
		"v0.6.1-0.20261129120000-abcdef123456": "v0.6",
		"v0.6.0-rc.1":                          "v0.6",
		"v0.6.0+incompatible":                  "v0.6",
		"":                                     "",
		"(devel)":                              "",
		"0.6.0":                                "",
		"v0.6":                                 "",
		"v0.6.":                                "",
		"v0.6.x":                               "",
		"v0.6.0x":                              "",
		"v00.6.0":                              "",
		"v0.06.0":                              "",
		"va.6.0":                               "",
		"v0..0":                                "",
		"dev":                                  "",
	}
	for in, want := range tests {
		if got := APIMinor(in); got != want {
			t.Errorf("APIMinor(%q) = %q, want %q", in, got, want)
		}
	}
}
