package env

import (
	"path/filepath"
	"runtime"
	"strings"
)

// HostPath turns a path written the Windows way ("C:\Users\x", "C:/Program Files") into one this
// process can open when the Env follows Windows rules but the process does not run on Windows:
// a view of the Windows side from inside WSL, where drive X: is mounted at /mnt/x, and tests of
// Windows layouts on another system. Every path that comes out of a path template or out of an
// app's own file (a project folder, an install folder) goes through it before it is read; a
// drive path left as it is would be a relative path here. Any other path, and any path on real
// Windows, is returned unchanged, except in a jailed test environment on a Windows host: there a
// drive path outside the jail (C:\ProgramData\..., C:\Program Files\...) is the layout's system
// tree under SysRoot, as on every other host, so a test never reaches the host's own system files.
func (e *Env) HostPath(p string) string {
	if e.OS != "windows" || !isDrivePath(p) {
		return p
	}
	if runtime.GOOS == "windows" && e.inJail(p) {
		return p
	}
	rest := strings.ReplaceAll(p[2:], `\`, "/")
	return filepath.Join(e.SysRoot, "/mnt", strings.ToLower(p[:1]), filepath.FromSlash(rest))
}

// isDrivePath reports whether p starts with a drive letter and a separator: "C:\", "c:/".
func isDrivePath(p string) bool {
	return len(p) >= 3 && p[1] == ':' && (p[2] == '\\' || p[2] == '/') &&
		(p[0] >= 'a' && p[0] <= 'z' || p[0] >= 'A' && p[0] <= 'Z')
}
