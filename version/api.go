package version

import (
	"runtime/debug"
	"strings"
)

// ModulePath is the module path of gpucloud-api.
const ModulePath = "github.com/jxdn/gpucloud-api"

// develVersion is what the Go toolchain records for a module built from a
// local directory (a go.work workspace or a replace with a path).
const develVersion = "(devel)"

// APIVersion returns the gpucloud-api module version the running binary was
// built with, read from its build information, like "v0.6.0" or a commit
// pseudo-version. It returns "" when that is unknown: no build information,
// a workspace or replace build ("(devel)"), or gpucloud-api not linked in.
// Spec 11 §5: hub and agent must use the same gpucloud-api minor version.
func APIVersion() string {
	bi, ok := debug.ReadBuildInfo()
	if !ok {
		return ""
	}
	return apiVersionFrom(bi)
}

func apiVersionFrom(bi *debug.BuildInfo) string {
	if bi.Main.Path == ModulePath {
		return knownVersion(bi.Main.Version)
	}
	for _, m := range bi.Deps {
		if m.Path != ModulePath {
			continue
		}
		if m.Replace != nil {
			m = m.Replace
		}
		return knownVersion(m.Version)
	}
	return ""
}

func knownVersion(v string) string {
	if v == develVersion {
		return ""
	}
	return v
}

// APIMinor returns the "vMAJOR.MINOR" part of a gpucloud-api version, like
// "v0.6" for "v0.6.0" or "v0.6.1-0.20261129120000-abcdef123456". It returns
// "" for an empty, "(devel)" or malformed version: callers treat that as
// unknown and don't compare.
func APIMinor(v string) string {
	rest, ok := strings.CutPrefix(v, "v")
	if !ok {
		return ""
	}
	major, rest, ok := strings.Cut(rest, ".")
	if !ok || !isNumber(major) {
		return ""
	}
	minor, patch, ok := strings.Cut(rest, ".")
	if !ok || !isNumber(minor) {
		return ""
	}
	digits := strings.IndexFunc(patch, func(r rune) bool { return r < '0' || r > '9' })
	if digits == 0 || patch == "" || (digits > 0 && patch[digits] != '-' && patch[digits] != '+') {
		return ""
	}
	return "v" + major + "." + minor
}

// isNumber reports whether s is a semver numeric identifier: digits, no
// leading zero unless it is "0".
func isNumber(s string) bool {
	if s == "" || (len(s) > 1 && s[0] == '0') {
		return false
	}
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}
