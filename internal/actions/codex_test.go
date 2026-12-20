package actions_test

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/gitua-dev/purrmit/internal/actions"
	"github.com/gitua-dev/purrmit/internal/env"
	"github.com/gitua-dev/purrmit/internal/env/envtest"
	"github.com/gitua-dev/purrmit/internal/formats"
	"github.com/gitua-dev/purrmit/internal/inventory"
	"github.com/gitua-dev/purrmit/internal/model"
	"github.com/gitua-dev/purrmit/internal/store"
	"github.com/gitua-dev/purrmit/internal/writer"
)

const codexServerConfig = `model = "example"

[mcp_servers.notes]
command = "notes"

[mcp_servers.notes.env]
KEY = "FIXTURE-SECRET-codex"

[mcp_servers.docs]
url = "https://example.com/mcp"
enabled = false # keep this comment
`

func codexWrite(t *testing.T, e *env.Env, path, content string) {
	t.Helper()
	if err := e.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := e.WriteFileAtomic(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

func codexUserConfig(e *env.Env) string {
	return filepath.Join(e.Home, ".codex", "config.toml")
}

func codexRecords(e *env.Env) []model.Extension {
	for _, app := range inventory.Load(e).Apps {
		if app.Spec.ID == "codex" {
			return app.Extensions
		}
	}
	return nil
}

func codexRecord(t *testing.T, e *env.Env, name string, scope model.Scope) *model.Extension {
	t.Helper()
	for _, ext := range codexRecords(e) {
		if ext.Name == name && ext.Scope == scope {
			return &ext
		}
	}
	t.Fatalf("missing Codex record %s (%v)", name, scope)
	return nil
}

func codexByID(e *env.Env, id string) *model.Extension {
	for _, ext := range codexRecords(e) {
		if ext.ID == id {
			return &ext
		}
	}
	return nil
}

func codexToml(t *testing.T, content string) *formats.Node {
	t.Helper()
	doc, err := formats.Parse([]byte(content), formats.TOML)
	if err != nil {
		t.Fatal("fixture TOML is invalid")
	}
	return doc.Root
}

func codexOffered(t *testing.T, e *env.Env, ext *model.Extension, want ...actions.Action) {
	t.Helper()
	if got := actions.Offered(e, ext); !slices.Equal(got, want) {
		t.Fatalf("offered %v, want %v", got, want)
	}
}

func codexRoundTrip(t *testing.T, e *env.Env, file string, ext *model.Extension, act actions.Action, wantHow string, wantMiddle string) {
	t.Helper()
	before := readFile(t, file)
	row := do(t, e, ext, act)
	if row.How != wantHow || row.State != store.StateDone || !row.Copy {
		t.Fatalf("unexpected change status or method: %s, %s, %t", row.State, row.How, row.Copy)
	}
	wantAction := map[actions.Action]string{actions.Off: store.ActionOff, actions.On: store.ActionOn, actions.Remove: store.ActionRemove}
	if row.Action != wantAction[act] {
		t.Fatalf("history action %s, want %s", row.Action, wantAction[act])
	}
	if wantMiddle != "" && readFile(t, file) != wantMiddle {
		t.Fatal("switch changed bytes outside the expected edit")
	}
	mid := codexByID(e, ext.ID)
	switch act {
	case actions.Off:
		if mid == nil || mid.State != model.StateDisabled {
			t.Fatal("discovery did not see a disabled entry")
		}
	case actions.On:
		if mid == nil || mid.State != model.StateEnabled {
			t.Fatal("discovery did not see an enabled entry")
		}
	case actions.Remove:
		if mid != nil {
			t.Fatal("discovery still sees the removed entry")
		}
	}
	undo(t, e, row.ID, false)
	restored := codexByID(e, ext.ID)
	if restored == nil || restored.State != ext.State {
		t.Fatal("discovery did not see the original entry and state")
	}
	after := readFile(t, file)
	if act == actions.Remove || ext.Kind == model.KindHook {
		if !sameTree(codexToml(t, before), codexToml(t, after)) {
			t.Fatal("undo did not restore the original TOML tree")
		}
	} else if after != before {
		t.Fatal("undo did not restore the file byte for byte")
	}
	envtest.AssertNoSecrets(t, "history.json", readFile(t, filepath.Join(e.StateDir(), "history.json")))
}

func TestCodexServerActions(t *testing.T) {
	for _, tc := range []struct {
		name, goos, nl string
		scope          model.Scope
	}{
		{"user", "linux", "\n", model.ScopeUser},
		{"project", "darwin", "\n", model.ScopeProject},
		{"crlf", "windows", "\r\n", model.ScopeUser},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e := envtest.Home(t, "", envtest.OS(tc.goos), envtest.InProject("work"))
			file := codexUserConfig(e)
			if tc.scope == model.ScopeProject {
				trust := "[projects." + strconv.Quote(filepath.ToSlash(e.Cwd)) + "]\ntrust_level = \"trusted\"\n"
				codexWrite(t, e, file, trust)
				file = filepath.Join(e.Cwd, ".codex", "config.toml")
			}
			withNL := func(s string) string { return strings.ReplaceAll(s, "\n", tc.nl) }
			codexWrite(t, e, file, withNL(codexServerConfig))
			notes := codexRecord(t, e, "notes", tc.scope)
			docs := codexRecord(t, e, "docs", tc.scope)
			codexOffered(t, e, notes, actions.Off, actions.Remove)
			codexOffered(t, e, docs, actions.On, actions.Remove)

			middle := strings.Replace(codexServerConfig, "command = \"notes\"", "enabled = false\ncommand = \"notes\"", 1)
			codexRoundTrip(t, e, file, notes, actions.Off, store.HowSwitch, withNL(middle))
			middle = strings.Replace(codexServerConfig, "enabled = false", "enabled = true", 1)
			codexRoundTrip(t, e, file, docs, actions.On, store.HowSwitch, withNL(middle))
			codexRoundTrip(t, e, file, notes, actions.Remove, store.HowTakeOut, "")
		})
	}
}

func TestCodexServerRefusals(t *testing.T) {
	t.Run("managed", func(t *testing.T) {
		e := envtest.Home(t, "", envtest.OS("linux"))
		codexWrite(t, e, filepath.Join(e.SysRoot, "etc", "codex", "config.toml"), codexServerConfig)
		ext := codexRecord(t, e, "notes", model.ScopeManaged)
		codexOffered(t, e, ext)
		if _, err := actions.Prepare(e, ext, actions.Off); !errors.Is(err, actions.ErrNotOffered) {
			t.Fatalf("managed prepare: %v", err)
		}
	})
	for _, tc := range []struct{ name, config string }{
		{"inline", `mcp_servers = { notes = { command = "notes", enabled = true } }`},
		{"dotted", "mcp_servers.notes.command = \"notes\"\nmcp_servers.notes.enabled = true\n"},
		{"ambiguous", "[mcp_servers.\"n\\u0007otes\"]\ncommand = \"notes\"\n[mcp_servers.notes]\ncommand = \"notes\"\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e := envtest.Home(t, "")
			file := codexUserConfig(e)
			codexWrite(t, e, file, tc.config)
			ext := codexRecord(t, e, "notes", model.ScopeUser)
			for _, act := range []actions.Action{actions.Off, actions.Remove} {
				if _, err := actions.Prepare(e, ext, act); !errors.Is(err, writer.ErrUnsafe) {
					t.Fatalf("prepare %v: %v", act, err)
				}
			}
			if readFile(t, file) != tc.config || len(history(t, e)) != 0 || len(copiesLeft(t, e)) != 0 {
				t.Fatal("refused action left a change")
			}
		})
	}
	t.Run("no-longer-trusted", func(t *testing.T) {
		e := envtest.Home(t, "", envtest.InProject("work"))
		trust := "[projects." + strconv.Quote(filepath.ToSlash(e.Cwd)) + "]\ntrust_level = \"trusted\"\n"
		user := codexUserConfig(e)
		codexWrite(t, e, user, trust)
		codexWrite(t, e, filepath.Join(e.Cwd, ".codex", "config.toml"), codexServerConfig)
		ext := codexRecord(t, e, "notes", model.ScopeProject)
		codexWrite(t, e, user, strings.Replace(trust, "\"trusted\"", "\"untrusted\"", 1))
		if _, err := actions.Prepare(e, ext, actions.Off); !errors.Is(err, actions.ErrGone) {
			t.Fatalf("prepare after revoking trust: %v", err)
		}
	})
}

const codexSkillText = "---\nname: sample\ndescription: A writing sample\n---\n"

func codexSetupSkill(t *testing.T, content string, scope model.Scope, opts ...envtest.Option) (*env.Env, string, *model.Extension) {
	t.Helper()
	e := envtest.Home(t, "", append(opts, envtest.InProject("work"))...)
	root := e.Home
	if scope == model.ScopeProject {
		root = e.Cwd
	}
	skill := filepath.Join(root, ".agents", "skills", "sample", "SKILL.md")
	codexWrite(t, e, skill, codexSkillText)
	config, _ := e.Expand("{env:CODEX_HOME}/config.toml || {home}/.codex/config.toml")
	codexWrite(t, e, config, content)
	return e, config, codexRecord(t, e, "sample", scope)
}

func TestCodexSkillRules(t *testing.T) {
	const prefix = "model = \"example\"\n"
	for _, tc := range []struct {
		name, before, selector string
		scope                  model.Scope
		opts                   []envtest.Option
	}{
		{"first-user-rule", prefix, "", model.ScopeUser, nil},
		{"first-project-rule", prefix, "", model.ScopeProject, nil},
		{"relative-rule", prefix + "\n[[skills.config]]\npath = \"../.agents/skills/sample/SKILL.md\"\nenabled = true # preserve\n", "", model.ScopeUser, nil},
		{"tilde-rule", prefix + "\n[[skills.config]]\npath = \"~/.agents/skills/sample/SKILL.md\"\nenabled = true # preserve\n", "", model.ScopeUser, nil},
		{"adopt-tilde", prefix + "\n[[skills.config]]\npath = \"~/somewhere/else/SKILL.md\"\nenabled = true\n", "~/work/.agents/skills/sample/SKILL.md", model.ScopeProject, nil},
		{"windows-tilde-rule", prefix + "\n[[skills.config]]\npath = '~\\.agents/skills/sample/SKILL.md'\nenabled = true # preserve\n", "", model.ScopeUser, []envtest.Option{envtest.OS("windows")}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e, file, ext := codexSetupSkill(t, tc.before, tc.scope, tc.opts...)
			codexOffered(t, e, ext, actions.Off, actions.Remove)
			var middle string
			if strings.Contains(tc.before, "# preserve") {
				middle = strings.Replace(tc.before, "enabled = true", "enabled = false", 1)
			} else {
				selector := tc.selector
				if selector == "" {
					selector = filepath.Join(ext.File, "SKILL.md")
				}
				middle = tc.before + "\n[[skills.config]]\npath = " + strconv.Quote(filepath.FromSlash(selector)) + "\nenabled = false\n"
			}
			codexRoundTrip(t, e, file, ext, actions.Off, store.HowRule, middle)
		})
	}

	t.Run("name-rule-no-on", func(t *testing.T) {
		e, _, ext := codexSetupSkill(t, "[[skills.config]]\nname = \"sample\"\nenabled = false\n", model.ScopeUser)
		if ext.State != model.StateDisabled {
			t.Fatal("name rule did not disable the skill")
		}
		codexOffered(t, e, ext, actions.Remove)
		if _, err := actions.Prepare(e, ext, actions.On); !errors.Is(err, actions.ErrNotOffered) {
			t.Fatalf("prepare On with a name rule: %v", err)
		}
	})
	t.Run("lossy-undo-refused", func(t *testing.T) {
		before := strings.TrimSuffix(prefix, "\n")
		e, file, ext := codexSetupSkill(t, before, model.ScopeUser)
		if _, err := actions.Prepare(e, ext, actions.Off); !errors.Is(err, writer.ErrUnsafe) {
			t.Fatalf("prepare with no final line break: %v", err)
		}
		if readFile(t, file) != before || len(history(t, e)) != 0 {
			t.Fatal("the refused plan left a change")
		}
	})
	t.Run("unrepresentable-path", func(t *testing.T) {
		if runtime.GOOS != "linux" {
			t.Skip("requires a filesystem that preserves a non-UTF-8 path")
		}
		e := envtest.Home(t, "")
		file := codexUserConfig(e)
		codexWrite(t, e, file, prefix)
		codexWrite(t, e, filepath.Join(e.Home, ".agents", "skills", "sample\xff", "SKILL.md"), codexSkillText)
		for _, ext := range codexRecords(e) {
			if ext.Kind == model.KindSkill {
				if _, err := actions.Prepare(e, &ext, actions.Off); !errors.Is(err, writer.ErrUnsafe) {
					t.Fatalf("prepare with a non-UTF-8 skill path: %v", err)
				}
				return
			}
		}
		t.Fatal("discovery did not find the fixture skill")
	})
}

func TestCodexSkillUndoSelector(t *testing.T) {
	const prefix = "model = \"example\"\n"
	const otherRule = "\n[[skills.config]]\nname = \"other\"\nenabled = true\n"
	for _, tc := range []struct {
		name    string
		changed bool
	}{{"index-shift", false}, {"changed-rule", true}} {
		t.Run(tc.name, func(t *testing.T) {
			e, file, ext := codexSetupSkill(t, prefix, model.ScopeUser)
			row := do(t, e, ext, actions.Off)
			after := readFile(t, file)
			reordered := prefix + otherRule + strings.TrimPrefix(after, prefix)
			if tc.changed {
				reordered = strings.Replace(reordered, "enabled = false", "enabled = true", 1)
			}
			codexWrite(t, e, file, reordered)
			if tc.changed {
				if _, err := actions.PrepareUndo(e, row.ID, false); !errors.Is(err, actions.ErrConflict) {
					t.Fatalf("undo a changed rule: %v", err)
				}
			}
			undo(t, e, row.ID, tc.changed)
			if readFile(t, file) != prefix+otherRule {
				t.Fatal("undo did not delete just the selected rule after its index changed")
			}
			if got := codexByID(e, ext.ID); got == nil || got.State != model.StateEnabled {
				t.Fatal("skill did not come back on")
			}
		})
	}
}

func TestCodexPluginActions(t *testing.T) {
	const cfg = "[plugins.\"example@market\"]\nenabled = true\n\n[plugins.\"example@other\"]\nenabled = false\n"
	e := envtest.Home(t, "")
	file := codexUserConfig(e)
	codexWrite(t, e, file, cfg)
	cache := filepath.Join(e.Home, ".codex", "plugins", "cache")
	if err := e.MkdirAll(filepath.Join(cache, "account", "sync", "local"), 0o700); err != nil {
		t.Fatal(err)
	}
	account := codexRecord(t, e, "sync", model.ScopeUser)
	if account.Synced == nil {
		t.Fatal("account plugin did not come from discovery as synced")
	}
	codexOffered(t, e, account)
	configured := 0
	for _, ext := range codexRecords(e) {
		if ext.Kind != model.KindPlugin || ext.Name != "example" {
			continue
		}
		act := actions.Off
		middle := strings.Replace(cfg, "enabled = true", "enabled = false", 1)
		if ext.State == model.StateDisabled {
			act = actions.On
			middle = strings.Replace(cfg, "enabled = false", "enabled = true", 1)
		}
		codexOffered(t, e, &ext, act)
		codexRoundTrip(t, e, file, &ext, act, store.HowSwitch, middle)
		configured++
	}
	if configured != 2 {
		t.Fatalf("discovered %d configured plugins, want 2", configured)
	}
	// Even if a cache-only record loses its Sync annotation, Prepare requires a real table.
	account.Synced = nil
	if _, err := actions.Prepare(e, account, actions.Off); !errors.Is(err, actions.ErrNotOffered) {
		t.Fatalf("cache-only prepare: %v", err)
	}
}

func TestCodexFailedWriteLeavesNothing(t *testing.T) {
	e := envtest.Home(t, "")
	file := codexUserConfig(e)
	codexWrite(t, e, file, codexServerConfig)
	ext := codexRecord(t, e, "notes", model.ScopeUser)
	change, err := actions.Prepare(e, ext, actions.Remove)
	if err != nil {
		t.Fatal(err)
	}
	current := codexServerConfig + "# a concurrent edit\n"
	codexWrite(t, e, file, current)
	if _, err := change.Apply(e); !errors.Is(err, writer.ErrChanged) {
		t.Fatalf("apply: %v", err)
	}
	if readFile(t, file) != current || len(history(t, e)) != 0 || len(copiesLeft(t, e)) != 0 {
		t.Fatal("failed write changed the file or left history or a copy")
	}
}

func TestCodexRealConfigRoundTrips(t *testing.T) {
	for _, tc := range []struct{ set, goos string }{
		{"macos", "darwin"},
		{"windows", "windows"},
	} {
		t.Run(tc.set, func(t *testing.T) {
			e := envtest.Home(t, "", envtest.OS(tc.goos))
			src := filepath.Join(envtest.RepoRoot(t), "tests", "fixtures", "real", tc.set, "home")
			for _, dir := range []string{".codex", ".agents"} {
				if err := os.CopyFS(filepath.Join(e.Home, dir), os.DirFS(filepath.Join(src, dir))); err != nil {
					t.Fatal(err)
				}
			}
			file := codexUserConfig(e)
			original := strings.ReplaceAll(readFile(t, file), "{home}", filepath.ToSlash(e.Home))
			codexWrite(t, e, file, original)
			seen := map[model.Kind]int{}
			for _, ext := range codexRecords(e) {
				for _, act := range actions.Offered(e, &ext) {
					how := store.HowSwitch
					switch {
					case act == actions.Remove && ext.Kind == model.KindSkill:
						how = store.HowMove // the folder moves; config.toml stays as it is
					case act == actions.Remove:
						how = store.HowTakeOut
					case ext.Kind == model.KindSkill:
						how = store.HowRule
					}
					t.Run(ext.Kind.Code()+"/"+ext.Name+"/"+strconv.Itoa(int(act)), func(t *testing.T) {
						codexRoundTrip(t, e, file, &ext, act, how, "")
					})
					seen[ext.Kind]++
					if act == actions.Remove || ext.Kind == model.KindHook {
						// These round trips can change table order or blank lines.
						codexWrite(t, e, file, original)
					}
				}
			}
			if seen[model.KindSkill] == 0 || seen[model.KindPlugin] == 0 || seen[model.KindHook] == 0 ||
				seen[model.KindLocalServer]+seen[model.KindRemoteServer] == 0 {
				t.Fatalf("fixture did not exercise servers, skills, plugins and hooks: %v", seen)
			}
		})
	}
}
