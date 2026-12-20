package cli

import (
	"runtime/debug"
	"strings"
)

// A build without the -ldflags stamp (`go install …@v0.1.0`) still knows its module version: Go
// records it in the binary. Without this, such a build printed `purrmit dev`.
func init() {
	if info, ok := debug.ReadBuildInfo(); ok {
		Version = resolveVersion(Version, info.Main.Version)
	}
}

// resolveVersion keeps a stamped version; an unstamped build takes the module version Go recorded,
// without its leading "v", the form the stamped builds print.
func resolveVersion(stamped, module string) string {
	if stamped != "dev" || module == "" || module == "(devel)" {
		return stamped
	}
	return strings.TrimPrefix(module, "v")
}
