// Package buildinfo exposes service build metadata.
package buildinfo

import "runtime/debug"

// Version can be overridden at build time with:
// -ldflags "-X github.com/kkonst40/svc-profile/internal/buildinfo.Version=<version>"
var Version string

// String returns the build version from ldflags, module build info or "dev".
func String() string {
	if Version != "" {
		return Version
	}

	if info, ok := debug.ReadBuildInfo(); ok {
		if version := info.Main.Version; version != "" && version != "(devel)" {
			return version
		}
	}

	return "dev"
}
