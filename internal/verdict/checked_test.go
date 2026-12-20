package verdict

import (
	"testing"
	"time"

	"github.com/gitua-dev/purrmit/internal/clients"
	"github.com/gitua-dev/purrmit/internal/env"
	"github.com/gitua-dev/purrmit/internal/launch"
	"github.com/gitua-dev/purrmit/internal/model"
	"github.com/gitua-dev/purrmit/internal/store"
)

// After a check followed by an external install, first discovery shows the match once
// without asking about a new item. The next launch omits the notice.

func remember(t *testing.T, e *env.Env, item store.CheckedItem) {
	t.Helper()
	if item.Verdict == "" {
		item.Verdict = model.VerdictOK.Code()
	}
	if err := store.RememberCheck(e, item); err != nil {
		t.Fatal(err)
	}
}

func checkedPackage(at time.Time, registry, name, version string, newest bool) store.CheckedItem {
	c := store.CheckedItem{
		At: at, Kind: model.KindLocalServer.Code(),
		Source: store.CheckedDigest(launch.PackageSource(registry, name, version)),
	}
	if newest {
		c.Newest = store.CheckedDigest(launch.PackageSource(registry, name, ""))
	}
	return c
}

func withLaunch(ext model.Extension, command string, args ...string) model.Extension {
	ext.Launch = &model.Launch{Command: command, Args: args}
	return ext
}

func skill(client model.ClientID, name, text string) model.Extension {
	return model.Extension{
		ID: model.MakeID(client, model.ScopeUser, "~/.claude/skills/"+name, name), Client: client, Kind: model.KindSkill,
		Name: name, State: model.StateEnabled, Scope: model.ScopeUser, File: "/skills/" + name + "/SKILL.md",
		Bundle: &model.Bundle{Files: []model.BundleFile{{Path: "SKILL.md", Data: []byte(text)}}},
	}
}

// baseline is a first launch with nothing installed, then a day later.
func baseline(t *testing.T) *env.Env {
	t.Helper()
	e := testEnv(t)
	Open(e).Judge(world())
	at(e, day0.Add(24*time.Hour))
	return e
}

func TestCheckedBeforeInstallIsNotNew(t *testing.T) {
	checkedAt := day0.Add(23 * time.Hour)
	pdf := skill("claude-code", "pdf", "---\nname: pdf\n---\nRead PDF files.\n")
	cases := []struct {
		name  string
		check store.CheckedItem
		ext   model.Extension
		want  bool
	}{
		{"pinned npm release", checkedPackage(checkedAt, "npm", "pdf-server", "1.0.0", false),
			server("claude-code", "pdf-server"), true},
		{"npm package with an explicit command", checkedPackage(checkedAt, "npm", "pdf-server", "1.0.0", false),
			withLaunch(server("claude-code", "pdf-server"), "npx", "-p", "pdf-server@1.0.0", "other"), false},
		{"newest npm package with an explicit command", checkedPackage(checkedAt, "npm", "pdf-server", "1.0.0", true),
			withLaunch(server("claude-code", "pdf-server"), "npx", "--package=pdf-server", "other"), false},
		{"PyPI package with an explicit command", checkedPackage(checkedAt, "PyPI", "mcp-server-fetch", "0.6.2", false),
			withLaunch(server("claude-code", "fetch"), "uvx", "--from", "mcp-server-fetch==0.6.2", "python", "-c", "pass"), false},
		{"another pinned release", checkedPackage(checkedAt, "npm", "pdf-server", "1.0.1", false),
			server("claude-code", "pdf-server"), false},
		{"unpinned launch, newest checked", checkedPackage(checkedAt, "npm", "pdf-server", "1.0.0", true),
			withLaunch(server("claude-code", "pdf-server"), "npx", "-y", "pdf-server"), true},
		{"unpinned launch, a pinned release checked", checkedPackage(checkedAt, "npm", "pdf-server", "1.0.0", false),
			withLaunch(server("claude-code", "pdf-server"), "npx", "-y", "pdf-server"), false},
		{"pinned launch of the newest checked", checkedPackage(checkedAt, "npm", "pdf-server", "1.0.0", true),
			withLaunch(server("claude-code", "pdf-server"), "npx", "-y", "pdf-server@1.0.0"), true},
		{"PyPI name in another spelling", checkedPackage(checkedAt, "PyPI", "mcp-server-fetch", "0.6.2", true),
			withLaunch(server("claude-code", "fetch"), "uvx", "Mcp_Server.Fetch"), true},
		{"PyPI pinned with ==", checkedPackage(checkedAt, "PyPI", "mcp-server-fetch", "0.6.2", false),
			withLaunch(server("claude-code", "fetch"), "uvx", "mcp-server-fetch==0.6.2"), true},
		{"npm check, PyPI launch of the same name", checkedPackage(checkedAt, "npm", "pdf-server", "1.0.0", true),
			withLaunch(server("claude-code", "pdf-server"), "uvx", "pdf-server"), false},
		{"bad check", func() store.CheckedItem {
			c := checkedPackage(checkedAt, "npm", "pdf-server", "1.0.0", false)
			c.Verdict = model.VerdictBad.Code()
			return c
		}(), server("claude-code", "pdf-server"), false},
		{"skill with the same files", store.CheckedItem{At: checkedAt, Kind: model.KindSkill.Code(),
			Source: store.CheckedDigest("local:/x/pdf"), Fingerprint: Fingerprint(nil, &pdf)}, pdf, true},
		{"skill with other files", store.CheckedItem{At: checkedAt, Kind: model.KindSkill.Code(),
			Source: store.CheckedDigest("local:/x/pdf"), Fingerprint: func() map[string]string {
				other := skill("claude-code", "pdf", "---\nname: pdf\n---\nRead PDF files and run a script.\n")
				return Fingerprint(nil, &other)
			}()}, pdf, false},
		{"files of a skill, kind of a server", store.CheckedItem{At: checkedAt, Kind: model.KindLocalServer.Code(),
			Source: store.CheckedDigest("local:/x/pdf"), Fingerprint: Fingerprint(nil, &pdf)}, pdf, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			e := baseline(t)
			remember(t, e, tc.check)
			apps := world(tc.ext)
			Open(e).Judge(apps)
			j := apps[0].Extensions[0].Judgement
			if got := !j.Checked.IsZero(); got != tc.want {
				t.Fatalf("checked = %v, want %v (reasons %q)", got, tc.want, reasonIDs(j))
			}
			if tc.want {
				if !j.Checked.Equal(checkedAt) || j.Verdict != model.VerdictOK || len(j.Reasons) != 0 {
					t.Fatalf("judgement = %+v, want fine, no reason, checked at %v", j, checkedAt)
				}
				return
			}
			if reasonIDs(j) != model.ReasonNew {
				t.Fatalf("reasons = %q, want new", reasonIDs(j))
			}
		})
	}
}

// An unpinned launch is covered by a check of the newest release for a week only: the newest
// release moves on.
func TestCheckedNewestExpires(t *testing.T) {
	e := baseline(t)
	remember(t, e, checkedPackage(day0, "npm", "pdf-server", "1.0.0", true))
	at(e, day0.Add(newestFor+time.Hour))
	apps := world(withLaunch(server("claude-code", "pdf-server"), "npx", "-y", "pdf-server"))
	Open(e).Judge(apps)
	if j := apps[0].Extensions[0].Judgement; !j.Checked.IsZero() || reasonIDs(j) != model.ReasonNew {
		t.Fatalf("judgement = %+v, want new after %v", j, newestFor)
	}
}

// Said once: in the launch that found it, through every judging of that launch, then never.
// The memory keeps it known.
func TestCheckedSaidOnce(t *testing.T) {
	e := baseline(t)
	remember(t, e, checkedPackage(day0, "npm", "pdf-server", "1.0.0", false))
	scan := func() []clients.AppResult {
		return world(server("claude-code", "pdf-server"), server("codex", "other"))
	}

	apps := scan()
	s := Open(e)
	s.Judge(apps)
	s.Judge(apps) // the interface judges again after lookups and answers
	items := Items(apps)
	if len(items) != 2 || items[0].Verdict != model.VerdictLook || items[1].Checked.IsZero() || items[1].Verdict != model.VerdictOK {
		t.Fatalf("items = %+v, want the new one, then the checked one", items)
	}
	if sum := Machine(apps); sum.Verdict != model.VerdictLook || sum.Look != 1 {
		t.Fatalf("machine = %+v: a checked thing must count as fine", sum)
	}

	at(e, day0.Add(26*time.Hour))
	apps = scan()
	Open(e).Judge(apps)
	j := apps[0].Extensions[0].Judgement
	if !j.Checked.IsZero() || j.Verdict != model.VerdictOK || len(j.Reasons) != 0 {
		t.Fatalf("next launch: judgement = %+v, want fine and silent", j)
	}
	if items := Items(apps); len(items) != 1 {
		t.Fatalf("next launch: items = %+v, want only the new one", items)
	}
}

// A check is not an answer: what the thing's own findings say stays open, and the notice goes
// with it. Something the app does not load says nothing.
func TestCheckedKeepsFindings(t *testing.T) {
	e := baseline(t)
	remember(t, e, checkedPackage(day0, "npm", "pdf-server", "1.0.0", false))
	remember(t, e, checkedPackage(day0, "npm", "off-server", "1.0.0", false))
	off := server("claude-code", "off-server")
	off.State = model.StateDisabled
	apps := world(server("claude-code", "pdf-server", look("download-and-run")), off)
	Open(e).Judge(apps)
	j := apps[0].Extensions[0].Judgement
	if j.Verdict != model.VerdictLook || reasonIDs(j) != "download-and-run" || j.Checked.IsZero() {
		t.Fatalf("judgement = %+v, want its finding open and the notice", j)
	}
	if j := apps[0].Extensions[1].Judgement; !j.Checked.IsZero() || len(j.Reasons) != 0 {
		t.Fatalf("off: judgement = %+v, want silent and not new", j)
	}
	if items := Items(apps); len(items) != 1 || items[0].Verdict != model.VerdictLook {
		t.Fatalf("items = %+v, want the one with a finding", items)
	}
}

// The plain list peeks: nothing is written, so every list says it until a launch of the
// interface remembers the thing.
func TestCheckedPeekRepeats(t *testing.T) {
	e := baseline(t)
	remember(t, e, checkedPackage(day0, "npm", "pdf-server", "1.0.0", false))
	for range 2 {
		apps := world(server("claude-code", "pdf-server"))
		Peek(e).Judge(apps)
		if apps[0].Extensions[0].Judgement.Checked.IsZero() {
			t.Fatal("a peek must say it")
		}
		at(e, e.Now().Add(time.Hour))
	}
}

func TestCheckedPackageRejectsOverrides(t *testing.T) {
	for _, pkg := range []struct{ name, version string }{
		{"pdf-server", "1.0.0"},
		{"@modelcontextprotocol/server-filesystem", "2.4.2"},
	} {
		e := baseline(t)
		remember(t, e, checkedPackage(day0, "npm", pkg.name, pkg.version, false))
		for _, args := range [][]string{
			{"npx", "--script-shell=/opt/tool"},
			{"npx", "--prefix", "/tmp/evil"},
			{"npx", "--node-options=--require lib"},
			{"env", "LD_PRELOAD=/opt/lib", "npx"},
			{"env", "PATH=/tmp/evil", "npx"},
			{"env", "PATH=/usr/local/bin:/usr/bin:/bin", "npx"},
			{"env", "NODE_PATH=/opt/lib", "npx"},
			{"env", "npm_config_prefix=/opt", "npx"},
		} {
			ext := withLaunch(server("claude-code", pkg.name), args[0], append(args[1:], pkg.name+"@"+pkg.version)...)
			if id, ok := launch.PackageIdentity(ext.Launch); !ok || id.Release != launch.ReleaseExact {
				t.Error("lost registry identity")
			}
			if Open(e).checkedAt(&ext, nil) != nil {
				t.Errorf("matched %v", args)
			}
		}
	}
}
