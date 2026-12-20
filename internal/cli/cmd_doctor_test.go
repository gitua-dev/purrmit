package cli

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/gitua-dev/purrmit/internal/clients"
	"github.com/gitua-dev/purrmit/internal/env"
	"github.com/gitua-dev/purrmit/internal/env/envtest"
	"github.com/gitua-dev/purrmit/internal/sanitize"
)

// doctorOut runs `doctor` and shows the output the way a user on amd64 would see it.
func doctorOut(t *testing.T, e *env.Env, lang string) string {
	t.Helper()
	code, out, errOut := run(t, e, "doctor", "--lang", lang)
	if code != ExitOK || errOut != "" {
		t.Fatalf("doctor: code %d, stderr %q", code, errOut)
	}
	lines := strings.SplitN(out, "\n", 3)
	if len(lines) > 1 {
		// The second line names the host system; only its architecture differs between CI hosts.
		lines[1] = strings.Replace(lines[1], "/"+runtime.GOARCH, "/amd64", 1)
	}
	return strings.Join(lines, "\n")
}

func TestDoctorGolden(t *testing.T) {
	tests := []struct {
		name string
		home func(t *testing.T) *env.Env
	}{
		{"readonly-apps", func(t *testing.T) *env.Env {
			return envtest.Home(t, "readonly-apps", envtest.InProject("proj"), envtest.Var("CODEX_HOME", "{home}/codex"))
		}},
		{"readonly-broken", func(t *testing.T) *env.Env { return envtest.Home(t, "readonly-broken") }},
		{"claude-code-broken", func(t *testing.T) *env.Env { return envtest.Home(t, "claude-code-broken") }},
		{"empty", func(t *testing.T) *env.Env { return envtest.Home(t, "empty") }},
		{"wsl", func(t *testing.T) *env.Env {
			e := envtest.Home(t, "readonly-apps", envtest.InProject("proj"), envtest.Var("GEMINI_CLI_HOME", "{home}/gemini-home"))
			envtest.Sysroot(t, e, "wsl")
			return e
		}},
	}
	for _, tt := range tests {
		e := tt.home(t)
		for _, lang := range []string{"uk", "en"} {
			out := doctorOut(t, e, lang)
			golden(t, fmt.Sprintf("doctor_%s.%s.golden", tt.name, lang), out)
			if clean := sanitize.Block(out); strings.TrimRight(clean, "\n") != strings.TrimRight(collapse(out), "\n") {
				t.Errorf("%s %s: output carries characters the sanitizer would remove", tt.name, lang)
			}
		}
	}
}

func TestDoctorLayout(t *testing.T) {
	e := envtest.Home(t, "claude-code-broken", envtest.Var("CODEX_HOME", "{home}/codex"))
	out := doctorOut(t, e, "uk")
	lines := strings.Split(out, "\n")
	if lines[0] != "purrmit doctor" || lines[1] != "Версія: dev · Система: linux/amd64" || lines[2] != "" {
		t.Errorf("header: %q", lines[:3])
	}
	if !strings.Contains(out, "\nClaude Code\n  зіпсований     ~/.claude.json, рядок 5\n") {
		t.Errorf("a broken file is named with its line, statuses in one column:\n%s", out)
	}
	wantTail := "\nЗмінні: CLAUDE_CONFIG_DIR не задано · CODEX_HOME задано · GEMINI_CLI_HOME не задано · XDG_CONFIG_HOME не задано\n"
	if !strings.HasSuffix(out, wantTail) {
		t.Errorf("variables line:\n%s", out)
	}
	en := doctorOut(t, e, "en")
	if !strings.Contains(en, "\n  broken       ~/.claude.json, line 5\n") || !strings.Contains(en, "Variables: CLAUDE_CONFIG_DIR not set · CODEX_HOME set") {
		t.Errorf("english:\n%s", en)
	}
}

func TestDoctorListsEveryKnownApp(t *testing.T) {
	e := envtest.Home(t, "empty")
	out := doctorOut(t, e, "en")
	for _, name := range clients.Names() {
		if !strings.Contains(out, "\n"+name+"\n") {
			t.Errorf("app %q is not listed:\n%s", name, out)
		}
	}
	if strings.Contains(out, "found ") {
		t.Errorf("nothing exists in an empty home:\n%s", out)
	}
}

func TestDoctorStatuses(t *testing.T) {
	e := envtest.Home(t, "empty")
	if err := os.MkdirAll(filepath.Join(e.Home, ".cursor", "mcp.json"), 0o700); err != nil {
		t.Fatal(err)
	}
	out := doctorOut(t, e, "en")
	if !strings.Contains(out, "\n  unreadable   ~/.cursor/mcp.json\n") {
		t.Errorf("unreadable:\n%s", out)
	}
	if !strings.Contains(out, "\n  missing      ~/.claude.json\n") {
		t.Errorf("missing:\n%s", out)
	}
	e = envtest.Home(t, "readonly-apps", envtest.InProject("proj"))
	out = doctorOut(t, e, "en")
	for _, want := range []string{
		"\n  found        ~/.gemini/config/mcp_config.json\n",
		"\n  found        ~/proj/.gemini/settings.json\n",
		"\n  found        ~/.gemini/mcp-server-enablement.json\n",
		"\n  missing      /etc/gemini-cli/settings.json\n",
		"\n  found        ~/.config/opencode/opencode.jsonc\n",
		"\n  missing      ~/.config/opencode/opencode.json\n",
		"\n  found        ~/proj/.devin/mcp_config.local.json\n",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in:\n%s", want, out)
		}
	}
}

func TestDoctorDoesNotChangeAnything(t *testing.T) {
	e := envtest.Home(t, "readonly-apps", envtest.InProject("proj"))
	before := snapshot(t, e.Home)
	run(t, e, "doctor")
	if after := snapshot(t, e.Home); after != before {
		t.Errorf("doctor changed the home directory:\nbefore %s\nafter  %s", before, after)
	}
}

// Secrets, the user's name and variable values must never reach a bug report.
func TestDoctorLeaksNothing(t *testing.T) {
	const user = "oleh-fixture"
	e := envtest.HomeNamed(t, "readonly-apps", user,
		envtest.InProject(user+"-work"),
		envtest.Var("CLAUDE_CONFIG_DIR", "{home}/FIXTURE-SECRET-claude-dir"),
		envtest.Var("GEMINI_CLI_HOME", "{home}/FIXTURE-SECRET-gemini-home"),
		envtest.Var("XDG_CONFIG_HOME", "{home}/FIXTURE-SECRET-xdg"),
		envtest.Var("CODEX_HOME", "FIXTURE-SECRET-codex"),
		envtest.Var("ANTHROPIC_API_KEY", "FIXTURE-SECRET-api-key"),
		envtest.Var("HOSTNAME", "secret-host-fixture"),
	)
	envtest.Sysroot(t, e, "wsl")
	// A file under the Windows profile of the same person, and a config in a folder named after
	// the user, both with a made-up key inside.
	write(t, filepath.Join(e.Cwd, ".cursor", "mcp.json"), `{"mcpServers": {"k": {"command": "x", "env": {"TOKEN": "FIXTURE-SECRET-in-project"}}}}`)
	for _, lang := range []string{"uk", "en"} {
		out := doctorOut(t, e, lang) // also asserts that no FIXTURE-SECRET is in the output
		for _, bad := range []string{user, strings.ToUpper(user), "secret-host-fixture", "FIXTURE", e.Home, filepath.Dir(e.Home)} {
			if strings.Contains(out, bad) {
				t.Errorf("%s: output contains %q:\n%s", lang, bad, out)
			}
		}
		for _, want := range []string{"$CLAUDE_CONFIG_DIR/.claude.json", "$GEMINI_CLI_HOME/.gemini/settings.json", "$XDG_CONFIG_HOME/opencode/opencode.jsonc", "/mnt/c/Users/<user>/AppData/Roaming/devin/mcp_config.json", "~/<user>-work/.cursor/mcp.json"} {
			if !strings.Contains(out, want) {
				t.Errorf("%s: %q is not in the output:\n%s", lang, want, out)
			}
		}
	}
}

func write(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestRedactor(t *testing.T) {
	tests := []struct {
		name string
		user string
		vars []envtest.Option
		path func(e *env.Env) string
		want string
	}{
		{"under the home", "linus", nil, func(e *env.Env) string { return filepath.Join(e.Home, ".cursor", "mcp.json") }, "~/.cursor/mcp.json"},
		{"name elsewhere, any case", "linus", nil, func(*env.Env) string { return "/srv/Linus-data/x.json" }, "/srv/<user>-data/x.json"},
		{"name twice", "linus", nil, func(*env.Env) string { return "/srv/linus/LINUS/x" }, "/srv/<user>/<user>/x"},
		{"a short name only as a whole folder", "al", nil, func(*env.Env) string { return "/srv/al/alpha/al" }, "/srv/<user>/alpha/<user>"},
		{"short names next to each other", "al", nil, func(*env.Env) string { return "/al/al/al/x" }, "/<user>/<user>/<user>/x"},
		{"a relocation variable", "linus", []envtest.Option{envtest.Var("CODEX_HOME", "/opt/codex-secret")}, func(*env.Env) string { return "/opt/codex-secret/config.toml" }, "$CODEX_HOME/config.toml"},
		{"a variable value is not a prefix of a longer folder", "linus", []envtest.Option{envtest.Var("CODEX_HOME", "/opt/codex")}, func(*env.Env) string { return "/opt/codex2/config.toml" }, "/opt/codex2/config.toml"},
		{"a control character", "linus", nil, func(*env.Env) string { return "/srv/x\x1b[31my" }, "/srv/xy"},
	}
	for _, tt := range tests {
		e := envtest.HomeNamed(t, "empty", tt.user, tt.vars...)
		if got := newRedactor(e).path(tt.path(e)); got != tt.want {
			t.Errorf("%s: %q, want %q", tt.name, got, tt.want)
		}
	}
}

func FuzzRedactPath(f *testing.F) {
	for _, s := range []string{"/home/oleh/.cursor/mcp.json", "C:\\Users\\Oleh\\AppData", "/mnt/c/Users/ol/x", "", "~", "/\x00/oleh\u202e"} {
		f.Add(s)
	}
	e := envtest.HomeNamed(f, "empty", "oleh", envtest.Var("CODEX_HOME", "/opt/codex"))
	red := newRedactor(e)
	f.Fuzz(func(t *testing.T, p string) {
		got := red.path(p)
		if sanitize.Line(got) != got {
			t.Fatalf("not clean: %q", got)
		}
		if strings.Contains(strings.ToLower(sanitize.Line(p)), "oleh") && strings.Contains(strings.ToLower(got), "oleh") {
			t.Fatalf("user name survived: %q -> %q", p, got)
		}
	})
}

// The projects an app lists besides the working folder: their empty paths are counted in one
// line and the files found there are shown without the folder's name.
func TestDoctorHidesListedProjects(t *testing.T) {
	e := envtest.Home(t, "claude-code-approvals")
	for lang, count := range map[string]string{
		"uk": "(інших проєктів у списку застосунку: 2, шляхів без файлів: 2)",
		"en": "(other projects listed by the app: 2, paths with no files: 2)",
	} {
		out := doctorOut(t, e, lang)
		for _, piece := range []string{count, "<project 1>/.mcp.json", "<project 2>/.claude/settings.local.json"} {
			if !strings.Contains(out, piece) {
				t.Errorf("%s: no %q in\n%s", lang, piece, out)
			}
		}
		for _, name := range []string{"work/app", "work/all", "work"} {
			if strings.Contains(out, name) {
				t.Errorf("%s: the folder name %q of a listed project is shown:\n%s", lang, name, out)
			}
		}
	}
	// The folder purrmit runs in is shown as it is: the user chose to run it there.
	e = envtest.Home(t, "claude-code-approvals", envtest.InProject("work/here"))
	if out := doctorOut(t, e, "en"); !strings.Contains(out, "~/work/here/.mcp.json") {
		t.Errorf("the working folder is hidden:\n%s", out)
	}
}

// An app found only by its program on PATH had no reason in `doctor`; the line says
// which program, never where it lives (a path names the user).
func TestDoctorSaysTheProgramOnPath(t *testing.T) {
	e := envtest.Home(t, "empty", envtest.Var("PATH", "{home}/bin"))
	bin := filepath.Join(e.Home, "bin", "opencode")
	if err := os.MkdirAll(filepath.Dir(bin), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(bin, []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	for lang, want := range map[string]string{"uk": "на PATH: opencode", "en": "on PATH: opencode"} {
		_, out, _ := run(t, e, "doctor", "--lang", lang)
		block := out[strings.Index(out, "OpenCode"):]
		if next := strings.Index(block, "\n\n"); next > 0 {
			block = block[:next]
		}
		if !strings.Contains(block, want) {
			t.Errorf("%s: the OpenCode block does not say %q:\n%s", lang, want, block)
		}
		if strings.Contains(out, filepath.Join(e.Home, "bin")) {
			t.Errorf("%s: doctor prints the folder of the program", lang)
		}
		if strings.Count(out, "PATH:") != 1 {
			t.Errorf("%s: only OpenCode's program is on PATH:\n%s", lang, out)
		}
	}
}
