package writeui_test

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gitua-dev/purrmit/internal/check"
	"github.com/gitua-dev/purrmit/internal/checks"
	"github.com/gitua-dev/purrmit/internal/clients"
	"github.com/gitua-dev/purrmit/internal/env"
	"github.com/gitua-dev/purrmit/internal/env/envtest"
	"github.com/gitua-dev/purrmit/internal/inventory"
	"github.com/gitua-dev/purrmit/internal/model"
	"github.com/gitua-dev/purrmit/internal/tui"
	"github.com/gitua-dev/purrmit/internal/verdict"
	"github.com/gitua-dev/purrmit/internal/writeui"
)

// testKey is the key typed in the key step: it ends up in the apps' files and nowhere in purrmit's.
const testKey = "sk-test-seam-5a6b7c8d9e"

const fsPackage = "@modelcontextprotocol/server-filesystem"

// serverReport is a finished check of the reference's filesystem server: a fresh release with a
// release before it, a key, a required plain variable and an optional one.
func serverReport(version string) *check.Report {
	return &check.Report{
		Address: "npmjs.com/package/" + fsPackage,
		Ext: model.Extension{Kind: model.KindLocalServer, Name: "server-filesystem", Findings: []model.Finding{{
			ID: checks.FreshRelease, Outcome: model.OutcomeWorthALook, Params: map[string]string{checks.ParamHours: "5", checks.ParamPrevious: "2025.7.1"},
		}}},
		Package: &check.Package{Registry: "npm", Name: fsPackage, Version: version, LooksLikeServer: true},
		// The shape check.npmCommand gives this package (its one program is mcp-server-filesystem).
		Command: &model.Launch{Command: "npx", Args: []string{"-y", fsPackage + "@" + version}},
		Program: "mcp-server-filesystem",
		Keys: []check.Key{
			{Name: "NOTES_TOKEN", Secret: true, Required: true},
			{Name: "NOTES_MODE", Required: true},
			{Name: "NOTES_DEBUG"},
		},
	}
}

// skillReport is a finished check of a skill with a binary file.
func skillReport() *check.Report {
	return &check.Report{
		Address: "github.com/kvitka-labs/skills/tree/main/notes-seam",
		Ext: model.Extension{Kind: model.KindSkill, Name: "notes-seam", Bundle: &model.Bundle{
			Files: []model.BundleFile{
				{Path: "SKILL.md", Data: []byte("---\nname: notes-seam\ndescription: Notes helper.\n---\nUse the notes.\n")},
				{Path: "scripts/run.py", Data: []byte("print('notes')\n")},
			},
			Binary: []model.BundleFile{{Path: "fonts/a.ttf", Data: []byte{0, 1, 2, 0xff}}},
			Unread: []model.UnreadEntry{{Path: "fonts/a.ttf", Reason: model.UnreadBinary, Inert: true}},
		}},
		Commit: "4f2a91c0000000000000000000000000000000000",
	}
}

func TestInstallOffer(t *testing.T) {
	o := writeui.New(envtest.Home(t, "empty")).Install.Offer(serverReport("2025.8.21"))
	if o.Not != 0 || o.Name != "filesystem" || o.Folders != tui.FolderAskOneOrHome || o.Unread != "" {
		t.Errorf("server offer %+v", o)
	}
	if len(o.Keys) != 2 || o.Keys[0].Name != "NOTES_TOKEN" || o.Keys[1].Name != "NOTES_MODE" {
		t.Errorf("keys asked %+v, want the key and the required variable", o.Keys)
	}
	if o.Previous != "https://www.npmjs.com/package/"+fsPackage+"/v/2025.7.1" {
		t.Errorf("previous %q", o.Previous)
	}

	r := serverReport("2025.8.21")
	r.Ext.Findings = nil
	if o := writeui.New(envtest.Home(t, "empty")).Install.Offer(r); o.Previous != "" {
		t.Errorf("a release that is not fresh offers %q", o.Previous)
	}
	r.Package.LooksLikeServer = false
	if o := writeui.New(envtest.Home(t, "empty")).Install.Offer(r); o.Not != check.NotServer || o.Name != "" {
		t.Errorf("not a server: %+v", o)
	}
	o = writeui.New(envtest.Home(t, "empty")).Install.Offer(skillReport())
	// A font is known: nothing is said of it.
	if o.Not != 0 || o.Name != "notes-seam" || o.Unread != "" || o.Folders != tui.FolderAskNone {
		t.Errorf("skill offer %+v", o)
	}
	r = skillReport()
	r.Ext.Bundle.Binary = append(r.Ext.Bundle.Binary, model.BundleFile{Path: "helper.exe", Data: []byte("MZ\x00")}, model.BundleFile{Path: "data.bin2", Data: []byte{0}})
	r.Ext.Bundle.Unread = append(r.Ext.Bundle.Unread,
		model.UnreadEntry{Path: "data.bin2", Reason: model.UnreadBinary}, model.UnreadEntry{Path: "helper.exe", Reason: model.UnreadBinary, Program: true})
	if o = writeui.New(envtest.Home(t, "empty")).Install.Offer(r); o.Not != 0 || o.Unread != "helper.exe, data.bin2" {
		t.Errorf("a skill with a program: %+v", o)
	}
}

// files is every file under the home but purrmit's own state, by path.
func files(t *testing.T, e *env.Env) map[string]string {
	t.Helper()
	out := map[string]string{}
	state := e.StateDir()
	_ = filepath.WalkDir(e.Home, func(p string, d os.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if d.IsDir() && p == state {
			return filepath.SkipDir
		}
		if d.Type().IsRegular() {
			data, _ := os.ReadFile(p)
			out[p] = string(data)
		}
		return nil
	})
	return out
}

func stateHolds(e *env.Env, text string) string {
	found := ""
	_ = filepath.WalkDir(e.StateDir(), func(p string, d os.DirEntry, err error) error {
		if err == nil && d.Type().IsRegular() {
			if data, _ := os.ReadFile(p); strings.Contains(string(data), text) {
				found = p
			}
		}
		return nil
	})
	return found
}

// scanned is a scan judged by s, as the interface's Load gives it.
func scanned(e *env.Env, s *verdict.Session) []clients.AppResult {
	apps := inventory.Load(e).Apps
	s.Judge(apps)
	return apps
}

// written applies every plan of inst, then scans again and acknowledges what the plans say was
// seen, the way the interface does after a write (tui.seenAfter).
func written(t *testing.T, e *env.Env, s *verdict.Session, inst *tui.Install) []clients.AppResult {
	t.Helper()
	var plans []*tui.Plan
	for _, a := range inst.Apps {
		if a.Err != nil {
			t.Fatalf("%s: planned with %v", a.App, a.Err)
		}
		if err := a.Plan.Apply(); err != nil {
			t.Fatalf("%s: %v", a.App, err)
		}
		plans = append(plans, a.Plan)
	}
	apps := scanned(e, s)
	for _, p := range plans {
		seen := map[string]map[string]string{}
		for id, fp := range p.Seen {
			seen[id] = fp
		}
		if p.Added != nil {
			ids := p.Added(apps)
			if len(ids) != 1 {
				t.Fatalf("plan finds %d added records, want 1: %q", len(ids), ids)
			}
			seen[ids[0]] = nil
		}
		if err := s.Acknowledge(apps, seen); err != nil {
			t.Fatal(err)
		}
	}
	return apps
}

func ticked(targets []tui.InstallTarget) []tui.InstallTarget {
	var out []tui.InstallTarget
	for _, t := range targets {
		if t.Tickable() {
			out = append(out, t)
		}
	}
	return out
}

// TestInstallThroughTheSeam runs an install the way the interface does: step 1's folder, step 2
// on a fresh scan, the plans of the ticked apps, the write, the scan after it; then «Скасувати
// встановлення» by the install's rows. The installed records read neither new nor checked, the
// key is in no file of purrmit's, and the undo gives every file back.
func TestInstallThroughTheSeam(t *testing.T) {
	for _, goos := range []string{"linux", "windows"} {
		for _, home := range []string{"real-shapes", "vscode-basic"} {
			t.Run(goos+"/"+home, func(t *testing.T) {
				e := envtest.Home(t, home, envtest.OS(goos))
				if err := os.MkdirAll(filepath.Join(e.Home, "Notes"), 0o700); err != nil {
					t.Fatal(err)
				}
				w := writeui.New(e)
				in := w.Install
				s := verdict.Open(e)
				apps := scanned(e, s)
				before := files(t, e)

				var we *tui.WriteError
				if _, err := in.Folder("~/Nope"); !errors.As(err, &we) || we.Fail != tui.FailNoFolder || we.Path != "~/Nope" {
					t.Errorf("missing folder: %v", err)
				}
				folder, err := in.Folder("~/Notes")
				if err != nil || folder != filepath.Join(e.Home, "Notes") {
					t.Fatalf("folder %q %v", folder, err)
				}

				r := serverReport("2025.8.21")
				targets := in.Targets(r, tui.InstallChoice{}, apps)
				var order []string
				for _, tg := range targets {
					order = append(order, string(tg.App))
					if tg.Tickable() && tg.Name != "filesystem" {
						t.Errorf("%s gets the name %q", tg.App, tg.Name)
					}
				}
				want := map[string]string{
					"real-shapes":  "claude-code claude-desktop codex antigravity",
					"vscode-basic": "vscode",
				}[home]
				if strings.Join(order, " ") != want {
					t.Errorf("step 2 lists %q, want %q", order, want)
				}
				if last := targets[len(targets)-1]; home == "real-shapes" && last.State != tui.InstallReadOnly {
					t.Errorf("antigravity %+v, want read-only", last)
				}

				c := tui.InstallChoice{Folder: folder, Values: map[string]string{"NOTES_TOKEN": "a\x07b"}}
				if _, err := in.Prepare(r, c, ticked(targets)); !errors.As(err, &we) || we.Fail != tui.FailKeyChars {
					t.Errorf("a key with a control character: %v", err)
				}
				// A pasted key often ends in a line break: it is trimmed, not refused.
				c.Values = map[string]string{"NOTES_TOKEN": testKey + "\r\n", "NOTES_MODE": "fast"}
				inst, err := in.Prepare(r, c, ticked(targets))
				if err != nil {
					t.Fatal(err)
				}
				if len(inst.Apps) != len(ticked(targets)) || inst.ID == "" {
					t.Fatalf("install %+v", inst)
				}
				apps = written(t, e, s, inst)

				for _, a := range inst.Apps {
					var rec *model.Extension
					for i := range apps {
						for j := range apps[i].Extensions {
							x := &apps[i].Extensions[j]
							if x.Client == a.App && x.Name == a.Name && x.Scope == model.ScopeUser {
								rec = x
							}
						}
					}
					if rec == nil {
						t.Fatalf("%s: %q not listed", a.App, a.Name)
					}
					// The key in plain text stays a finding: only "new", "changed" and
					// "checked before it was installed" are purrmit's own install.
					if j := rec.Judgement; memoryReason(j) != "" || !j.Checked.IsZero() {
						t.Errorf("%s: installed record reads %s, checked %v", a.App, memoryReason(j), j.Checked)
					}
					raw, _ := os.ReadFile(rec.File)
					if has := strings.Contains(string(raw), testKey); has == (a.App == "vscode") || strings.Contains(string(raw), testKey+`\r`) {
						t.Errorf("%s: key in its file: %v", a.App, has)
					}
					if !strings.Contains(string(raw), "Notes") {
						t.Errorf("%s: the folder is not in the entry", a.App)
					}
				}
				if p := stateHolds(e, testKey); p != "" {
					t.Fatalf("the key is in purrmit's %s", p)
				}

				for _, tg := range in.Targets(r, tui.InstallChoice{}, apps) {
					if install := tg.App != "antigravity"; install && tg.State != tui.InstallSame {
						t.Errorf("%s after the install: %+v, want the same release", tg.App, tg)
					}
				}

				rows, err := in.Rows(inst.ID)
				if err != nil || len(rows) != len(inst.Apps) {
					t.Fatalf("rows %v %v", rows, err)
				}
				for _, row := range rows {
					p, err := w.Undo(row.ID, false)
					if err != nil {
						t.Fatalf("undo %s: %v", row.App, err)
					}
					if err := p.Apply(); err != nil {
						t.Fatalf("undo %s: %v", row.App, err)
					}
				}
				after := files(t, e)
				for p, was := range before {
					if after[p] != was {
						t.Errorf("%s differs after the undo:\n%s", p, lineDiff(was, after[p]))
					}
				}
				for p, now := range after {
					if _, ok := before[p]; !ok && strings.Contains(now, "filesystem") {
						t.Errorf("%s keeps the install: %s", p, now)
					}
				}
				if rows, _ := in.Rows(inst.ID); len(rows) != 0 {
					t.Errorf("rows still done after the undo: %v", rows)
				}
			})
		}
	}
}

// Another release in an app is replaced, and the replace is purrmit's own change: the
// record does not read "changed" afterwards.
func TestInstallReplaceThroughTheSeam(t *testing.T) {
	e := envtest.Home(t, "real-shapes")
	in := writeui.New(e).Install
	s := verdict.Open(e)
	apps := scanned(e, s)
	old := serverReport("2025.7.1")
	var cc []tui.InstallTarget
	for _, tg := range in.Targets(old, tui.InstallChoice{}, apps) {
		if tg.App == "claude-code" {
			cc = append(cc, tg)
		}
	}
	inst, err := in.Prepare(old, tui.InstallChoice{Home: true}, cc)
	if err != nil {
		t.Fatal(err)
	}
	apps = written(t, e, s, inst)

	r := serverReport("2025.8.21")
	cc = nil
	for _, tg := range in.Targets(r, tui.InstallChoice{}, apps) {
		if tg.App == "claude-code" {
			cc = append(cc, tg)
		}
	}
	if len(cc) != 1 || cc[0].State != tui.InstallReplace || cc[0].Was != "2025.7.1" || cc[0].Name != "filesystem" {
		t.Fatalf("claude-code %+v, want the replace of 2025.7.1", cc)
	}
	inst, err = in.Prepare(r, tui.InstallChoice{}, cc)
	if err != nil {
		t.Fatal(err)
	}
	apps = written(t, e, s, inst)
	if p := inst.Apps[0].Plan; p.Added != nil || len(p.Seen) != 1 {
		t.Fatalf("replace plan: added %v, seen %v", p.Added != nil, p.Seen)
	}
	for i := range apps {
		for j := range apps[i].Extensions {
			x := &apps[i].Extensions[j]
			if x.Client == "claude-code" && x.Name == "filesystem" && x.Scope == model.ScopeUser {
				if r := memoryReason(x.Judgement); r != "" {
					t.Errorf("replaced record reads %s", r)
				}
				if !strings.Contains(strings.Join(x.Launch.Args, " "), fsPackage+"@2025.8.21") {
					t.Errorf("args %q", x.Launch.Args)
				}
				return
			}
		}
	}
	t.Fatal("the replaced record is not listed")
}

// A skill goes to Claude Code and Codex with its binary file; the other apps say they take no
// skills; a file that cannot take a server makes its row say why.
func TestInstallSkillAndBrokenFile(t *testing.T) {
	e := envtest.Home(t, "real-shapes")
	in := writeui.New(e).Install
	s := verdict.Open(e)
	apps := scanned(e, s)
	r := skillReport()
	states := map[model.ClientID]tui.InstallState{}
	for _, tg := range in.Targets(r, tui.InstallChoice{}, apps) {
		states[tg.App] = tg.State
	}
	if states["claude-code"] != tui.InstallCan || states["codex"] != tui.InstallCan ||
		states["claude-desktop"] != tui.InstallNoSkills || states["antigravity"] != tui.InstallReadOnly {
		t.Fatalf("skill states %v", states)
	}
	inst, err := in.Prepare(r, tui.InstallChoice{}, ticked(in.Targets(r, tui.InstallChoice{}, apps)))
	if err != nil || len(inst.Apps) != 2 {
		t.Fatalf("skill install %+v %v", inst, err)
	}
	apps = written(t, e, s, inst)
	for _, tg := range in.Targets(r, tui.InstallChoice{}, apps) {
		if (tg.App == "claude-code" || tg.App == "codex") && tg.State != tui.InstallSame {
			t.Errorf("%s after the install: %+v", tg.App, tg)
		}
	}
	for _, a := range inst.Apps {
		for i := range apps {
			for j := range apps[i].Extensions {
				x := &apps[i].Extensions[j]
				if x.Client == a.App && x.Kind == model.KindSkill && x.Name == "notes-seam" && (memoryReason(x.Judgement) != "" || !x.Judgement.Checked.IsZero()) {
					t.Errorf("%s: installed skill reads %s", a.App, memoryReason(x.Judgement))
				}
			}
		}
	}

	e = envtest.Home(t, "codex-broken")
	in = writeui.New(e).Install
	for _, tg := range in.Targets(serverReport("2025.8.21"), tui.InstallChoice{}, inventory.Load(e).Apps) {
		if tg.App == "codex" && (tg.Fail == nil || tg.Tickable()) {
			t.Errorf("codex with a broken file: %+v", tg)
		}
	}
}

func lineDiff(a, b string) string {
	la, lb := strings.Split(a, "\n"), strings.Split(b, "\n")
	var out []string
	for i := 0; i < max(len(la), len(lb)); i++ {
		var x, y string
		if i < len(la) {
			x = la[i]
		}
		if i < len(lb) {
			y = lb[i]
		}
		if x != y {
			out = append(out, fmt.Sprintf("%d: -%q +%q", i+1, x, y))
		}
	}
	if len(out) == 0 {
		out = append(out, fmt.Sprintf("same lines; %d vs %d bytes, ends %q vs %q", len(a), len(b), a[max(len(a)-40, 0):], b[max(len(b)-40, 0):]))
	}
	return strings.Join(out, "\n")
}

// memoryReason is the first reason of j that comes from the memory of what was seen: "new" or
// "changed"; "" when there is none.
func memoryReason(j model.Judgement) string {
	for _, r := range j.Reasons {
		if r.ID == model.ReasonNew || r.ID == model.ReasonChanged {
			return r.ID
		}
	}
	return ""
}
