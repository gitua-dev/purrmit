package cli

import (
	"bytes"
	"errors"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/gitua-dev/purrmit/internal/env"
	"github.com/gitua-dev/purrmit/internal/env/envtest"
	"github.com/gitua-dev/purrmit/internal/store"
)

// contents records every file and directory under root with its mode and content (snapshot of
// cli_test.go compares sizes and times; this one compares bytes).
func contents(t *testing.T, root string) map[string]string {
	t.Helper()
	out := map[string]string{}
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(root, path)
		entry := info.Mode().String()
		if !d.IsDir() {
			data, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			entry += " " + string(data)
		}
		out[rel] = entry
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

// screenBuffer collects the frames; safe for the program and the typing goroutine at once.
type screenBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *screenBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *screenBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

// withTerminal runs the interface against buffers. Each step waits until the screen shows its
// text, then types its keys, the way a person reacts to what they see.
func withTerminal(t *testing.T, steps ...[2]string) *screenBuffer {
	t.Helper()
	out := &screenBuffer{}
	in, typing := io.Pipe()
	go func() {
		for _, st := range steps {
			deadline := time.Now().Add(5 * time.Second)
			for !strings.Contains(out.String(), st[0]) && time.Now().Before(deadline) {
				time.Sleep(10 * time.Millisecond)
			}
			// A lone Esc is told from Alt+key by a pause after it.
			time.Sleep(100 * time.Millisecond)
			_, _ = typing.Write([]byte(st[1]))
		}
	}()
	saved := tuiProgramOptions
	tuiProgramOptions = func(*invocation) []tea.ProgramOption {
		return []tea.ProgramOption{
			tea.WithInput(in), tea.WithOutput(out), tea.WithWindowSize(120, 36), tea.WithoutSignals(),
		}
	}
	t.Cleanup(func() {
		tuiProgramOptions = saved
		_ = typing.Close()
	})
	return out
}

// `purrmit --demo` changes nothing on disk and reads no state: the sandbox, with settings
// saved in it, is byte-identical afterwards, and the demo ignores those settings.
func TestDemoLeavesHomeUntouched(t *testing.T) {
	e := envtest.Home(t, "claude-code-basic")
	e.Interactive = true
	if err := store.SaveSettings(e, store.Settings{Language: store.LanguageEN, Lookups: store.LookupsNo}); err != nil {
		t.Fatal(err)
	}
	root := filepath.Dir(e.Home)
	before, stamps := contents(t, root), snapshot(t, root)
	out := withTerminal(t, [2]string{"", "q"})
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"--demo"}, e, out, &stderr); code != ExitOK {
		t.Fatalf("exit %d: %s", code, stderr.String())
	}
	_ = stdout
	after := contents(t, root)
	if snapshot(t, root) != stamps {
		t.Error("sizes or modification times changed")
	}
	if len(before) != len(after) {
		t.Errorf("files changed: %d before, %d after", len(before), len(after))
	}
	for k, v := range before {
		if after[k] != v {
			t.Errorf("%s changed", k)
		}
	}
	envtest.AssertNoSecrets(t, "demo output", out.String())
}

// The demo's first frame is the demo's, in the language of the locale, not of the saved settings.
func TestDemoShowsMadeUpData(t *testing.T) {
	e := envtest.Home(t, "empty", envtest.Var("LANG", "uk_UA.UTF-8"))
	e.Interactive = true
	if err := store.SaveSettings(e, store.Settings{Language: store.LanguageEN, Lookups: store.LookupsNo}); err != nil {
		t.Fatal(err)
	}
	// Esc answers the question in memory; q quits.
	out := withTerminal(t, [2]string{"Звірити пакети", "\x1b"}, [2]string{"ТВОЇ ЗАСТОСУНКИ", "q"})
	var stderr bytes.Buffer
	if code := Run([]string{"--demo"}, e, out, &stderr); code != ExitOK {
		t.Fatalf("exit %d: %s", code, stderr.String())
	}
	if s := out.String(); !strings.Contains(s, "Claude") || !strings.Contains(s, "розширень") {
		t.Errorf("no demo data in Ukrainian in the frames")
	}
	if s, _, _ := store.LoadSettings(e); s.Language != store.LanguageEN || s.Lookups != store.LookupsNo {
		t.Errorf("demo wrote settings: %+v", s)
	}
}

// Plain `purrmit` opens the interface only in a terminal; piped, it prints the list.
func TestNoCommandWithoutTerminal(t *testing.T) {
	e := envtest.Home(t, "claude-code-basic")
	e.Interactive = false
	code, out, _ := run(t, e)
	if code != ExitOK || !strings.HasPrefix(out, "purrmit · ") {
		t.Errorf("not the list: %d %q", code, out)
	}
}

// The demo is the interface and nothing else: without a terminal it says so in one plain line
// and never hands the terminal library's own error to the user.
func TestDemoWithoutTerminal(t *testing.T) {
	e := envtest.Home(t, "empty")
	e.Interactive = false
	for lang, want := range map[string]string{"uk": "потрібен термінал", "en": "requires a terminal"} {
		var stdout, stderr bytes.Buffer
		code := Run([]string{"--demo", "--lang", lang}, e, &stdout, &stderr)
		msg := stderr.String()
		if code != ExitError || !strings.Contains(msg, want) || strings.Count(msg, "\n") != 1 {
			t.Errorf("%s: exit %d, stderr %q", lang, code, msg)
		}
		if strings.Contains(msg, "bubbletea") || strings.Contains(msg, "/dev/tty") || stdout.Len() != 0 {
			t.Errorf("%s: library error or output leaked: %q %q", lang, msg, stdout.String())
		}
	}
}

// In a terminal plain `purrmit` opens the interface over the real inventory. The first run asks
// about the lookups; Esc is "work without internet", saved, and nothing is asked online.
func TestNoCommandInTerminal(t *testing.T) {
	e := envtest.Home(t, "claude-code-basic", envtest.Var("LANG", "uk_UA.UTF-8"), envtest.FetchTransport(envtest.RoundTripFunc(func(r *http.Request) (*http.Response, error) {
		t.Errorf("asked %s", r.URL)
		return nil, errors.New("blocked")
	})))
	e.Interactive = true
	out := withTerminal(t, [2]string{"Звірити пакети", "\x1b"}, [2]string{"ТВОЇ ЗАСТОСУНКИ", "q"})
	var stderr bytes.Buffer
	if code := Run(nil, e, out, &stderr); code != ExitOK {
		t.Fatalf("exit %d: %s", code, stderr.String())
	}
	s, exists, _ := store.LoadSettings(e)
	if !exists || s.Lookups != store.LookupsNo {
		t.Errorf("first run settings: %+v %v", s, exists)
	}
	envtest.AssertNoSecrets(t, "frames", out.String())
}

func TestColourAndASCIIChoice(t *testing.T) {
	mk := func(goos string, vars map[string]string) *env.Env {
		return env.New(env.Options{OS: goos, Home: t.TempDir(), Vars: vars})
	}
	if colourAllowed(mk("linux", map[string]string{"NO_COLOR": "1", "TERM": "xterm"})) {
		t.Error("NO_COLOR")
	}
	if colourAllowed(mk("linux", map[string]string{"TERM": "dumb"})) {
		t.Error("TERM=dumb")
	}
	if !colourAllowed(mk("linux", map[string]string{"TERM": "xterm-256color", "NO_COLOR": ""})) {
		t.Error("empty NO_COLOR does not count")
	}
	if !asciiOnly(mk("linux", map[string]string{"PURRMIT_ASCII": "1"})) {
		t.Error("asked for")
	}
	real := terminalConsole
	t.Cleanup(func() { terminalConsole = real })
	terminalConsole = func() bool { return false }
	if !asciiOnly(mk("windows", nil)) {
		t.Error("legacy console guess")
	}
	terminalConsole = func() bool { return true }
	clicked := asciiOnly(mk("windows", nil))
	terminalConsole = func() bool { return false }
	if clicked {
		t.Error("started by a double click into Windows Terminal: no variable, but its window")
	}
	if asciiOnly(mk("windows", map[string]string{"WT_SESSION": "x"})) || asciiOnly(mk("linux", nil)) {
		t.Error("Windows Terminal and Linux draw Unicode")
	}
	got := terminalEnviron(mk("linux", map[string]string{"TERM": "xterm", "GITHUB_TOKEN": "FIXTURE-SECRET-x"}))
	if strings.Join(got, ";") != "TERM=xterm" {
		t.Errorf("only terminal variables reach the library: %v", got)
	}
}

// Inside WSL the interface shows the system line under the header, the same one the list
// prints.
func TestInterfaceShowsTheWSLLine(t *testing.T) {
	e := envtest.Home(t, "readonly-apps", envtest.InProject("proj"), envtest.Var("LANG", "uk_UA.UTF-8"))
	envtest.Sysroot(t, e, "wsl")
	e.Interactive = true
	// A second launch: no question lies over the line.
	if err := store.SaveSettings(e, store.Settings{Lookups: store.LookupsNo}); err != nil {
		t.Fatal(err)
	}
	out := withTerminal(t, [2]string{"ТВОЇ ЗАСТОСУНКИ", "q"})
	var stderr bytes.Buffer
	if code := Run(nil, e, out, &stderr); code != ExitOK {
		t.Fatalf("exit %d: %s", code, stderr.String())
	}
	if !strings.Contains(out.String(), "У WSL застосунки Windows видно через /mnt/c.") {
		t.Error("no WSL line in the frames")
	}
}

// --lang decides the language of the interface for the launch, over the saved setting and the
// system locale, and is not saved.
func TestInterfaceHonoursLang(t *testing.T) {
	e := envtest.Home(t, "claude-code-basic", envtest.Var("LANG", "en_US.UTF-8"))
	e.Interactive = true
	if err := store.SaveSettings(e, store.Settings{Lookups: store.LookupsNo, Language: store.LanguageEN}); err != nil {
		t.Fatal(err)
	}
	out := withTerminal(t, [2]string{"ТВОЇ ЗАСТОСУНКИ", "q"})
	var stderr bytes.Buffer
	if code := Run([]string{"--lang", "uk"}, e, out, &stderr); code != ExitOK {
		t.Fatalf("exit %d: %s", code, stderr.String())
	}
	if !strings.Contains(out.String(), "ТВОЇ ЗАСТОСУНКИ") || strings.Contains(out.String(), "YOUR APPS") {
		t.Error("the interface did not open in the language asked for")
	}
	if saved, _, _ := store.LoadSettings(e); saved.Language != store.LanguageEN {
		t.Errorf("the saved language changed to %q", saved.Language)
	}
}
