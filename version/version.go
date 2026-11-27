// Package version holds build information, set at link time with -ldflags:
//
//	-X github.com/jxdn/gpucloud-api/version.Version=v0.1.0
//	-X github.com/jxdn/gpucloud-api/version.Commit=abc1234
package version

// Version and Commit are overwritten by the linker in release builds.
var (
	Version = "dev"
	Commit  = "none"
)

// String returns "<Version> (<Commit>)".
func String() string {
	return Version + " (" + Commit + ")"
}
