// Package env is the only place where purrmit touches the process environment, the user's home
// directory, the file system and the clock. Everything else receives an *Env.
//
// Two things follow from that rule. Tests and manual runs can point the whole program at a
// throwaway home, and a jailed Env turns any attempt to read or write outside that home into a
// test failure instead of a silent look at real agent configs (they hold real tokens).
package env

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

// MaxFileSize caps every file read. Config files and skill texts are small; anything larger is
// either not what we expect or an attempt to exhaust memory.
const MaxFileSize = 16 << 20

// ErrTooLarge is returned by ReadFile for a file above MaxFileSize.
var ErrTooLarge = errors.New("file is larger than the read limit")

// ErrOutsideJail is returned when a jailed Env is asked to touch a path outside its root.
var ErrOutsideJail = errors.New("path is outside the sandbox root")

// Env is the environment one purrmit invocation runs in.
type Env struct {
	// OS is the operating system in runtime.GOOS terms ("linux", "darwin", "windows").
	// Tests set it to exercise the path rules of another system on the host's file system.
	OS string
	// Home is the user's home directory.
	Home string
	// Cwd is the directory purrmit was started in.
	Cwd string
	// Now is the clock.
	Now func() time.Time
	// SysRoot is the root of system-wide paths ("/etc/...", "/mnt/c/..."), "" on a real machine.
	// Tests point it into the sandbox so that system paths can be exercised too.
	SysRoot string
	// Interactive is true when both input and output are a terminal, so a screen can be drawn.
	Interactive bool
	// OutTerminal marks terminal output, which can wrap and use colour. OutWidth is the
	// terminal width in columns, or 0 when unknown. Piped output stays plain and unwrapped
	// for agents and scripts. Real leaves OutWidth at 0 because reading the width needs a
	// terminal library that links net on Windows. cmd/purrmit fills it via cli.TerminalWidth.
	OutTerminal bool
	OutWidth    int
	// Transport carries the HTTP client's requests (internal/env/envnet). Nil uses the real
	// transport in a real Env and refuses requests in a jailed Env. Tests can supply their own
	// http.RoundTripper. The field uses any because internal/env has no network code.
	// A program built only from it, such as a settings copier, cannot open a connection.
	Transport any

	vars map[string]string
	// jail, when not empty, is the only directory tree this Env may touch.
	jail string
	// onEscape is called with the offending path before ErrOutsideJail is returned.
	onEscape func(path string)
	// writeJail, when not empty, is the only directory tree this Env may change (create, write,
	// rename, remove), reads stay free. Real sets it from WriteJailVar: scripts/sandbox.sh points
	// it at the throwaway home, so a manual run cannot change the agent configs of the real
	// home even when a fixture names a project outside the sandbox.
	writeJail string
	// projects are folders of projects a write is made in (WithProject): links above one are the
	// user's own, as links above the home are (ResolveForWrite).
	projects []string
	// view, when set, shows files as a planned change would leave them (WithFile, WithFolder); such
	// an Env changes nothing.
	view *view
}

// WriteJailVar names the variable that confines every write of a real Env to one directory
// tree (scripts/sandbox.sh sets it). It can only take rights away: a user who sets it gets a
// purrmit that refuses to change anything outside that tree.
const WriteJailVar = "PURRMIT_WRITE_JAIL"

// Real builds the Env of the running process. It is called from main only.
func Real() (*Env, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return nil, fmt.Errorf("home directory: %w", err)
	}
	cwd, err := os.Getwd()
	if err != nil {
		cwd = home
	}
	cwd = homeSpelling(home, cwd)
	vars := map[string]string{}
	for _, kv := range os.Environ() {
		if k, v, ok := strings.Cut(kv, "="); ok && k != "" {
			vars[normKey(runtime.GOOS, k)] = v
		}
	}
	e := &Env{OS: runtime.GOOS, Home: home, Cwd: cwd, Now: time.Now, vars: vars}
	e.Interactive = isTerminal(os.Stdin) && isTerminal(os.Stdout)
	e.OutTerminal = isTerminal(os.Stdout)
	if j := vars[normKey(runtime.GOOS, WriteJailVar)]; j != "" {
		if !filepath.IsAbs(j) {
			return nil, fmt.Errorf("%s must be an absolute path: %q", WriteJailVar, j)
		}
		e.writeJail = filepath.Clean(j)
	}
	return e, nil
}

// homeSpelling uses the home path's spelling for a working folder inside it. On macOS, a
// shell without PWD can resolve /tmp to /private/tmp, so the paths can spell the same folder
// differently. Normalizing them keeps the home settings from also being read as project
// settings. A folder outside home or one that cannot be resolved keeps its original path.
func homeSpelling(home, cwd string) string {
	if home == "" || cwd == "" || within(filepath.Clean(cwd), filepath.Clean(home)) {
		return cwd
	}
	realHome, err := filepath.EvalSymlinks(home)
	if err != nil {
		return cwd
	}
	realCwd, err := filepath.EvalSymlinks(cwd)
	if err != nil {
		return cwd
	}
	rel, err := filepath.Rel(realHome, realCwd)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return cwd
	}
	return filepath.Join(home, rel)
}

// within reports whether path is dir or inside it (both clean).
func within(path, dir string) bool {
	return path == dir || strings.HasPrefix(path, strings.TrimSuffix(dir, string(filepath.Separator))+string(filepath.Separator))
}

func isTerminal(f *os.File) bool {
	info, err := f.Stat()
	return err == nil && info.Mode()&os.ModeCharDevice != 0
}

// Options describes a constructed Env (tests, demo mode).
type Options struct {
	OS   string            // default "linux"
	Home string            // required
	Cwd  string            // default Home
	Vars map[string]string // environment variables
	Now  func() time.Time  // default time.Now
	// SysRoot is prepended to system-wide paths (the {sysroot} token); default Jail + "/sysroot"
	// when a jail is set.
	SysRoot string
	// Jail restricts every file operation to this directory tree. OnEscape, if set, is called
	// with the path of each refused operation (tests fail there).
	Jail     string
	OnEscape func(path string)
	// Transport becomes Env.Transport.
	Transport any
	// WriteJail restricts every change to the file system to this tree (Env.writeJail).
	WriteJail string
}

// Jailed reports an environment confined to one directory tree (a test's).
func (e *Env) Jailed() bool { return e.jail != "" }

// New builds an Env from explicit values. Nothing is taken from the real process.
func New(o Options) *Env {
	e := &Env{OS: o.OS, Home: o.Home, Cwd: o.Cwd, Now: o.Now, SysRoot: o.SysRoot, jail: o.Jail, onEscape: o.OnEscape, Transport: o.Transport}
	if o.WriteJail != "" {
		e.writeJail = filepath.Clean(o.WriteJail)
	}
	if e.OS == "" {
		e.OS = "linux"
	}
	if e.Cwd == "" {
		e.Cwd = e.Home
	}
	if e.Now == nil {
		e.Now = time.Now
	}
	e.vars = make(map[string]string, len(o.Vars))
	for k, v := range o.Vars {
		e.vars[normKey(e.OS, k)] = v
	}
	if e.jail != "" {
		e.jail = filepath.Clean(e.jail)
		if e.SysRoot == "" {
			e.SysRoot = filepath.Join(e.jail, "sysroot")
		}
	}
	return e
}

// normKey makes variable names case-insensitive on Windows, as the system does.
func normKey(goos, k string) string {
	if goos == "windows" {
		return strings.ToUpper(k)
	}
	return k
}

// Getenv returns the value of an environment variable, or "".
func (e *Env) Getenv(key string) string { return e.vars[normKey(e.OS, key)] }

// LookupEnv reports whether the variable is set at all.
func (e *Env) LookupEnv(key string) (string, bool) {
	v, ok := e.vars[normKey(e.OS, key)]
	return v, ok
}

// XDGConfigDir is $XDG_CONFIG_HOME or ~/.config. Many command-line apps use it on every system.
func (e *Env) XDGConfigDir() string {
	if v := e.Getenv("XDG_CONFIG_HOME"); filepath.IsAbs(v) {
		return v
	}
	return filepath.Join(e.Home, ".config")
}

// AppData is %APPDATA% (roaming) on Windows; elsewhere the conventional location under Home,
// so that Windows path rules can be tested on another host.
func (e *Env) AppData() string {
	if v := e.Getenv("APPDATA"); v != "" {
		return v
	}
	return filepath.Join(e.Home, "AppData", "Roaming")
}

// LocalAppData is %LOCALAPPDATA% on Windows.
func (e *Env) LocalAppData() string {
	if v := e.Getenv("LOCALAPPDATA"); v != "" {
		return v
	}
	return filepath.Join(e.Home, "AppData", "Local")
}

// AppSupport is ~/Library/Application Support on macOS.
func (e *Env) AppSupport() string {
	return filepath.Join(e.Home, "Library", "Application Support")
}

// StateDir is purrmit's own directory for settings, snapshots, history and backups.
func (e *Env) StateDir() string {
	switch e.OS {
	case "windows":
		return filepath.Join(e.LocalAppData(), "purrmit")
	case "darwin":
		return filepath.Join(e.AppSupport(), "purrmit")
	default:
		if v := e.Getenv("XDG_STATE_HOME"); filepath.IsAbs(v) {
			return filepath.Join(v, "purrmit")
		}
		return filepath.Join(e.Home, ".local", "state", "purrmit")
	}
}

// Locale returns the user's locale name such as "uk_UA.UTF-8" or "uk-UA", or "" if unknown.
func (e *Env) Locale() string {
	for _, k := range []string{"LC_ALL", "LC_MESSAGES", "LANG"} {
		if v := e.Getenv(k); v != "" && v != "C" && v != "POSIX" && !strings.HasPrefix(v, "C.") {
			return v
		}
	}
	if e.OS == "windows" && e.jail == "" {
		return systemLocale()
	}
	return ""
}

// Expand resolves one path template from a client data file.
//
// Tokens: {home}, {cwd}, {xdg_config}, {appdata}, {localappdata}, {appsupport}, {env:NAME} and
// {sysroot}, which starts a system-wide path ("{sysroot}/etc/claude-code/managed-mcp.json") and
// is empty on a real machine.
// Templates use forward slashes. Alternatives separated by "||" form a chain: the first one whose
// tokens all resolve is used, which expresses "the relocation variable if set, else the default".
// ok is false when no alternative resolves.
func (e *Env) Expand(template string) (path string, ok bool) {
	for _, alt := range strings.Split(template, "||") {
		if p, ok := e.expandOne(strings.TrimSpace(alt)); ok {
			return p, true
		}
	}
	return "", false
}

func (e *Env) expandOne(t string) (string, bool) {
	var b strings.Builder
	for t != "" {
		i := strings.IndexByte(t, '{')
		if i < 0 {
			b.WriteString(t)
			break
		}
		b.WriteString(t[:i])
		j := strings.IndexByte(t[i:], '}')
		if j < 0 {
			return "", false
		}
		token := t[i+1 : i+j]
		t = t[i+j+1:]
		var v string
		switch {
		case token == "sysroot":
			if e.SysRoot == "" && b.Len() == 0 && strings.HasPrefix(t, "/") {
				continue
			}
			v = e.SysRoot
		case token == "home":
			v = e.Home
		case token == "cwd":
			v = e.Cwd
		case token == "xdg_config":
			v = e.XDGConfigDir()
		case token == "appdata":
			v = e.AppData()
		case token == "localappdata":
			v = e.LocalAppData()
		case token == "appsupport":
			v = e.AppSupport()
		case strings.HasPrefix(token, "env:"):
			v = e.Getenv(token[len("env:"):])
		default:
			return "", false
		}
		if v == "" {
			return "", false
		}
		b.WriteString(v)
	}
	if b.Len() == 0 {
		return "", false
	}
	return e.HostPath(filepath.Clean(filepath.FromSlash(b.String()))), true
}

// check refuses paths outside the jail. Relative paths are resolved against Cwd; an Env without
// a working folder (a Windows view from WSL) has no relative paths, so they do not exist there
// instead of silently meaning the folder the process happens to run in.
func (e *Env) check(path string) (string, error) {
	if !filepath.IsAbs(path) {
		if e.Cwd == "" {
			return "", fmt.Errorf("%w: relative path %q without a working folder", fs.ErrNotExist, path)
		}
		path = filepath.Join(e.Cwd, path)
	}
	path = e.shown(filepath.Clean(path))
	if e.jail == "" {
		return path, nil
	}
	if path != e.jail && !strings.HasPrefix(path, e.jail+string(filepath.Separator)) {
		if e.onEscape != nil {
			e.onEscape(path)
		}
		return "", fmt.Errorf("%w: %s", ErrOutsideJail, path)
	}
	return path, nil
}

// ReadFile reads a whole file of at most MaxFileSize bytes.
func (e *Env) ReadFile(path string) ([]byte, error) {
	return e.ReadFileLimit(path, MaxFileSize)
}

// ReadDir lists a directory, sorted by name.
func (e *Env) ReadDir(path string) ([]fs.DirEntry, error) {
	p, err := e.check(path)
	if err != nil {
		return nil, err
	}
	entries, err := os.ReadDir(p)
	return e.placed(p, entries), err
}

// RealPath resolves the links in a path (symbolic links, and junctions on Windows), so that two
// names of one folder compare equal. A path that cannot be resolved, or that leads out of the
// folders this environment may read, comes back as it is.
func (e *Env) RealPath(path string) string {
	p, err := e.check(path)
	if err != nil {
		return path
	}
	real, err := evalLinks(p)
	if err != nil {
		return path
	}
	if e.jail != "" {
		jail := e.jail
		if j, err := evalLinks(jail); err == nil {
			jail = j
		}
		if real != jail && !strings.HasPrefix(real, jail+string(filepath.Separator)) {
			return path
		}
	}
	return real
}

// Stat follows symbolic links.
func (e *Env) Stat(path string) (fs.FileInfo, error) {
	p, err := e.check(path)
	if err != nil {
		return nil, err
	}
	return os.Stat(p)
}

// Lstat does not follow symbolic links.
func (e *Env) Lstat(path string) (fs.FileInfo, error) {
	p, err := e.check(path)
	if err != nil {
		return nil, err
	}
	return os.Lstat(p)
}

// Readlink returns the target of a symbolic link (or of a junction on Windows) as written.
func (e *Env) Readlink(path string) (string, error) {
	p, err := e.check(path)
	if err != nil {
		return "", err
	}
	return os.Readlink(p)
}

// Exists reports whether the path exists (following links). Errors other than "not found"
// count as existing: the caller will hit and report them when it reads.
func (e *Env) Exists(path string) bool {
	_, err := e.Stat(path)
	return err == nil || (!errors.Is(err, fs.ErrNotExist) && !errors.Is(err, ErrOutsideJail))
}

// MkdirAll creates a directory and its parents.
func (e *Env) MkdirAll(path string, perm fs.FileMode) error {
	p, err := e.checkWrite(path)
	if err != nil {
		return err
	}
	return os.MkdirAll(p, perm)
}

// WriteFileAtomic writes data to a temporary file next to path and renames it over path, so a
// reader never sees a half-written file. The parent directory must exist.
func (e *Env) WriteFileAtomic(path string, data []byte, perm fs.FileMode) error {
	p, err := e.checkWrite(path)
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(p), "."+filepath.Base(p)+".*.tmp")
	if err != nil {
		return err
	}
	name := tmp.Name()
	fail := func(err error) error {
		_ = tmp.Close()
		_ = os.Remove(name)
		return err
	}
	if _, err := tmp.Write(data); err != nil {
		return fail(err)
	}
	if err := tmp.Chmod(perm); err != nil && e.OS != "windows" {
		return fail(err)
	}
	if err := tmp.Sync(); err != nil {
		return fail(err)
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(name)
		return err
	}
	if err := os.Rename(name, p); err != nil {
		_ = os.Remove(name)
		return err
	}
	return nil
}

// CreateExclusive creates an empty file that must not exist yet (fs.ErrExist when it does): the
// one step two processes cannot both win, on every system.
func (e *Env) CreateExclusive(path string, perm fs.FileMode) error {
	p, err := e.checkWrite(path)
	if err != nil {
		return err
	}
	f, err := os.OpenFile(p, os.O_CREATE|os.O_EXCL|os.O_WRONLY, perm)
	if err != nil {
		return err
	}
	return f.Close()
}

// Remove deletes one file or empty directory.
func (e *Env) Remove(path string) error {
	p, err := e.checkWrite(path)
	if err != nil {
		return err
	}
	return os.Remove(p)
}

// Rename moves a file or directory; both ends must be inside the jail.
func (e *Env) Rename(from, to string) error {
	f, err := e.checkWrite(from)
	if err != nil {
		return err
	}
	t, err := e.checkWrite(to)
	if err != nil {
		return err
	}
	return os.Rename(f, t)
}

// TildePath returns path with the home folder shortened to "~" and forward slashes after it;
// a path outside the home folder comes back as it is. On Windows the home folder is found
// whatever the case of its letters and the kind of its slashes ("c:/Users/Name").
func (e *Env) TildePath(path string) string {
	if e == nil || e.Home == "" {
		return path
	}
	if n := e.homeAt(path, 0); n > 0 {
		if n == len(path) {
			return "~"
		}
		return "~/" + strings.TrimLeft(strings.ReplaceAll(path[n:], `\`, "/"), "/")
	}
	return path
}

// TildeText shortens the home folder to "~" wherever it stands inside a text that is not one
// path: a command line, an error message. What follows the folder stays as written.
func (e *Env) TildeText(text string) string {
	if e == nil || e.Home == "" || !strings.ContainsAny(text, `/\`) {
		return text
	}
	var b strings.Builder
	last := 0
	for i := 0; i < len(text); i++ {
		if i > 0 && isPathByte(text[i-1]) {
			continue
		}
		if n := e.homeAt(text, i); n > 0 {
			b.WriteString(text[last:i])
			b.WriteString("~")
			last = i + n
			i = last - 1
		}
	}
	if last == 0 {
		return text
	}
	b.WriteString(text[last:])
	return b.String()
}

// homeAt returns the length of the home folder standing at text[at:] as a whole folder name
// (the end of the text or a slash follows; inside a text also a quote or a space), or 0.
func (e *Env) homeAt(text string, at int) int {
	end := at + len(e.Home)
	if len(e.Home) < 2 || end > len(text) {
		return 0
	}
	got := text[at:end]
	same := got == e.Home
	if !same && e.OS == "windows" {
		same = strings.EqualFold(strings.ReplaceAll(got, "/", `\`), strings.ReplaceAll(e.Home, "/", `\`))
	}
	if !same {
		return 0
	}
	if end < len(text) && isPathByte(text[end]) && text[end] != '/' && text[end] != '\\' {
		return 0
	}
	return len(e.Home)
}

// isPathByte reports whether a byte can be part of a folder name or join two of them, so that
// the home folder is not taken out of the middle of a longer path or name.
func isPathByte(c byte) bool {
	return c == '/' || c == '\\' || c == '.' || c == '-' || c == '_' || c == ':' || c >= '0' && c <= '9' ||
		c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= 0x80
}
