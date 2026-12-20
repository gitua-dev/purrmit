package env_test

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/gitua-dev/purrmit/internal/env"
)

func TestJailRefusesOutsidePaths(t *testing.T) {
	root := t.TempDir()
	outside := t.TempDir()
	if err := os.WriteFile(filepath.Join(outside, "secret.json"), []byte("{}"), 0o600); err != nil {
		t.Fatal(err)
	}
	var escaped []string
	e := env.New(env.Options{Home: root, Jail: root, OnEscape: func(p string) { escaped = append(escaped, p) }})

	target := filepath.Join(outside, "secret.json")
	if _, err := e.ReadFile(target); !errors.Is(err, env.ErrOutsideJail) {
		t.Errorf("ReadFile outside the jail: err = %v, want ErrOutsideJail", err)
	}
	if _, err := e.Stat(filepath.Join(root, "..", filepath.Base(outside))); !errors.Is(err, env.ErrOutsideJail) {
		t.Errorf("Stat through ..: err = %v, want ErrOutsideJail", err)
	}
	if err := e.WriteFileAtomic(target, []byte("x"), 0o600); !errors.Is(err, env.ErrOutsideJail) {
		t.Errorf("WriteFileAtomic outside the jail: err = %v, want ErrOutsideJail", err)
	}
	if e.Exists(root + "-sibling") {
		t.Error("a sibling directory sharing the jail's prefix must not count as inside")
	}
	if len(escaped) != 4 {
		t.Errorf("OnEscape calls = %d (%v), want 4", len(escaped), escaped)
	}
	if got, _ := os.ReadFile(target); string(got) != "{}" {
		t.Errorf("file outside the jail was changed: %q", got)
	}
}

func TestWriteFileAtomicAndRead(t *testing.T) {
	root := t.TempDir()
	e := env.New(env.Options{Home: root, Jail: root})
	path := filepath.Join(root, "state", "settings.json")
	if err := e.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	for _, body := range []string{"one", "two"} {
		if err := e.WriteFileAtomic(path, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
		got, err := e.ReadFile(path)
		if err != nil || string(got) != body {
			t.Fatalf("read back %q, %v; want %q", got, err, body)
		}
	}
	// On Windows the profile ACL makes the state folder private instead of POSIX permission bits.
	if info, err := e.Stat(path); runtime.GOOS != "windows" && (err != nil || info.Mode().Perm() != 0o600) {
		t.Errorf("mode = %v, %v; want 0600", info.Mode().Perm(), err)
	}
	entries, _ := e.ReadDir(filepath.Dir(path))
	if len(entries) != 1 {
		t.Errorf("temporary files left behind: %v", entries)
	}
}

func TestReadFileLimit(t *testing.T) {
	root := t.TempDir()
	e := env.New(env.Options{Home: root, Jail: root})
	path := filepath.Join(root, "big")
	if err := os.WriteFile(path, make([]byte, env.MaxFileSize+1), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := e.ReadFile(path); !errors.Is(err, env.ErrTooLarge) {
		t.Errorf("err = %v, want ErrTooLarge", err)
	}
}

func TestExpand(t *testing.T) {
	home := filepath.FromSlash("/h/oleh")
	e := env.New(env.Options{OS: "linux", Home: home, Vars: map[string]string{
		"CLAUDE_CONFIG_DIR": filepath.FromSlash("/h/oleh/alt"), "EMPTY": "",
	}})
	tests := []struct {
		template string
		want     string
		ok       bool
	}{
		{"{home}/.claude.json", "/h/oleh/.claude.json", true},
		{"{env:CLAUDE_CONFIG_DIR}/.claude.json || {home}/.claude.json", "/h/oleh/alt/.claude.json", true},
		{"{env:CODEX_HOME}/config.toml || {home}/.codex/config.toml", "/h/oleh/.codex/config.toml", true},
		{"{env:EMPTY}/x", "", false},
		{"{xdg_config}/opencode/opencode.json", "/h/oleh/.config/opencode/opencode.json", true},
		{"{appdata}/Claude/claude_desktop_config.json", "/h/oleh/AppData/Roaming/Claude/claude_desktop_config.json", true},
		{"{appsupport}/Claude", "/h/oleh/Library/Application Support/Claude", true},
		{"{sysroot}/etc/claude-code/managed-mcp.json", "/etc/claude-code/managed-mcp.json", true},
		{"{nope}/x", "", false},
		{"{home", "", false},
		{"", "", false},
	}
	for _, tt := range tests {
		got, ok := e.Expand(tt.template)
		if ok != tt.ok || got != filepath.FromSlash(tt.want) {
			t.Errorf("Expand(%q) = %q, %v; want %q, %v", tt.template, got, ok, tt.want, tt.ok)
		}
	}
}

func TestSysRootInAJail(t *testing.T) {
	root := t.TempDir()
	e := env.New(env.Options{Home: filepath.Join(root, "home"), Jail: root})
	got, ok := e.Expand("{sysroot}/etc/codex/config.toml")
	if want := filepath.Join(root, "sysroot", "etc", "codex", "config.toml"); !ok || got != want {
		t.Errorf("Expand = %q, %v; want %q", got, ok, want)
	}
}

func TestDirsPerOS(t *testing.T) {
	// An absolute base of this host, so the variables count as absolute paths on Windows too.
	base := t.TempDir()
	at := func(p string) string { return filepath.Join(base, filepath.FromSlash(p)) }
	home := at("/h/oleh")
	tests := []struct {
		os    string
		vars  map[string]string
		state string
	}{
		{"linux", nil, "/h/oleh/.local/state/purrmit"},
		{"linux", map[string]string{"XDG_STATE_HOME": at("/h/oleh/st")}, "/h/oleh/st/purrmit"},
		{"linux", map[string]string{"XDG_STATE_HOME": "relative"}, "/h/oleh/.local/state/purrmit"},
		{"darwin", nil, "/h/oleh/Library/Application Support/purrmit"},
		{"windows", nil, "/h/oleh/AppData/Local/purrmit"},
		{"windows", map[string]string{"LocalAppData": at("/d/local")}, "/d/local/purrmit"},
	}
	for _, tt := range tests {
		e := env.New(env.Options{OS: tt.os, Home: home, Vars: tt.vars})
		if got := e.StateDir(); got != at(tt.state) {
			t.Errorf("%s %v: StateDir = %q, want %q", tt.os, tt.vars, got, at(tt.state))
		}
	}
}

func TestLocaleAndTilde(t *testing.T) {
	home := filepath.FromSlash("/h/oleh")
	e := env.New(env.Options{Home: home, Vars: map[string]string{"LC_ALL": "C", "LANG": "uk_UA.UTF-8"}})
	if got := e.Locale(); got != "uk_UA.UTF-8" {
		t.Errorf("Locale = %q", got)
	}
	for in, want := range map[string]string{
		home:                                   "~",
		filepath.Join(home, "Notes", "a.md"):   "~/Notes/a.md",
		filepath.FromSlash("/h/olehsia/x"):     filepath.FromSlash("/h/olehsia/x"),
		filepath.FromSlash("/etc/claude-code"): filepath.FromSlash("/etc/claude-code"),
	} {
		if got := e.TildePath(in); got != want {
			t.Errorf("TildePath(%q) = %q, want %q", in, got, want)
		}
	}
}

// Seen on Windows: the path of a settings file under an
// error line and the command of a hook showed the home folder with the user's name. The home
// folder is shortened wherever a path or a command is shown, in every spelling Windows files
// use for it.
func TestTildeOnWindowsAndInsideText(t *testing.T) {
	win := env.New(env.Options{OS: "windows", Home: `C:\Users\Остап`})
	for in, want := range map[string]string{
		`C:\Users\Остап\.gemini\config\mcp_config.json`: "~/.gemini/config/mcp_config.json",
		`c:/Users/Остап/.claude.json`:                   "~/.claude.json",
		`C:\Users\Остап`:                                "~",
		`C:\Users\Остап2\x`:                             `C:\Users\Остап2\x`,
		`D:\Users\Остап\x`:                              `D:\Users\Остап\x`,
	} {
		if got := win.TildePath(in); got != want {
			t.Errorf("TildePath(%q) = %q, want %q", in, got, want)
		}
	}
	for in, want := range map[string]string{
		`C:\WINDOWS\System32\cmd.exe /d /c "C:\Users\Остап\.acme\hooks\hook.exe" claude`: `C:\WINDOWS\System32\cmd.exe /d /c "~\.acme\hooks\hook.exe" claude`,
		`node c:/users/остап/tools/run.js --dir=C:\Users\Остап`:                          `node ~/tools/run.js --dir=~`,
		`node C:\Users\Остап-старий\run.js`:                                              `node C:\Users\Остап-старий\run.js`,
		`echo hello`: `echo hello`,
	} {
		if got := win.TildeText(in); got != want {
			t.Errorf("TildeText(%q) = %q, want %q", in, got, want)
		}
	}
	nix := env.New(env.Options{Home: "/home/ostap"})
	for in, want := range map[string]string{
		`bash -c "/home/ostap/bin/run.sh /home/ostap"`: `bash -c "~/bin/run.sh ~"`,
		`cat /data/home/ostap/x /home/ostap2/y`:        `cat /data/home/ostap/x /home/ostap2/y`,
		`/Home/Ostap/x`:                                `/Home/Ostap/x`,
	} {
		if got := nix.TildeText(in); got != want {
			t.Errorf("TildeText(%q) = %q, want %q", in, got, want)
		}
	}
	var none *env.Env
	if none.TildeText("a/b") != "a/b" || none.TildePath("/a") != "/a" {
		t.Error("no environment: the text stays")
	}
}
