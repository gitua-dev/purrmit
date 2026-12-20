package env

import (
	"path/filepath"
	"strings"
)

// OnPath reports whether a program of this name can be found in the folders of the PATH variable,
// the way a shell of this system finds it, without running anything: on Windows a file with the
// name and one of the extensions of PATHEXT (default .COM;.EXE;.BAT;.CMD), elsewhere a regular file
// with an execute bit. Only absolute folders count: an empty or relative entry of PATH means the
// folder a command happens to run in, which says nothing about this user. A jailed environment
// looks only into the folders of PATH inside its jail and skips the others in silence: a test sets
// PATH to folders of its home, and the real PATH of the machine is not a test's to read.
func (e *Env) OnPath(name string) bool {
	if name == "" || strings.ContainsAny(name, `/\`) {
		return false
	}
	sep, exts := ":", []string{""}
	if e.OS == "windows" {
		sep, exts = ";", windowsExts(e.Getenv("PATHEXT"))
	}
	for _, dir := range strings.Split(e.Getenv("PATH"), sep) {
		dir = strings.Trim(strings.TrimSpace(dir), `"`)
		if dir == "" || !filepath.IsAbs(dir) || !e.inJail(dir) {
			continue
		}
		for _, ext := range exts {
			info, err := e.Stat(filepath.Join(dir, name+ext))
			if err != nil || !info.Mode().IsRegular() {
				continue
			}
			if e.OS == "windows" || info.Mode().Perm()&0o111 != 0 {
				return true
			}
		}
	}
	return false
}

// windowsExts are the extensions of PATHEXT, lower case, with the system's default when unset.
func windowsExts(pathext string) []string {
	if strings.TrimSpace(pathext) == "" {
		pathext = ".COM;.EXE;.BAT;.CMD"
	}
	var out []string
	for _, ext := range strings.Split(pathext, ";") {
		if ext = strings.ToLower(strings.TrimSpace(ext)); strings.HasPrefix(ext, ".") {
			out = append(out, ext)
		}
	}
	return out
}

// inJail reports whether a path is inside the jail (always true without one), without reporting
// an escape.
func (e *Env) inJail(path string) bool {
	if e.jail == "" {
		return true
	}
	path = filepath.Clean(path)
	return path == e.jail || strings.HasPrefix(path, e.jail+string(filepath.Separator))
}
