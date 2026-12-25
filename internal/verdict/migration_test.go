package verdict

import (
	"bytes"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/gitua-dev/purrmit/internal/env/envtest"
	"github.com/gitua-dev/purrmit/internal/model"
	"github.com/gitua-dev/purrmit/internal/store"
)

// TestEpochUpgradeNamesNothingNew checks that modified times do not make items new on upgrade.
// The upgrade treats first sightings as known, clears obsolete new marks and preserves
// answers and open changes. First sightings after the upgrade appear as new again.
func TestEpochUpgradeNamesNothingNew(t *testing.T) {
	for _, goos := range []string{"linux", "darwin", "windows"} {
		for _, from := range []int{1, 2, legacyNewEpoch - 1} {
			t.Run(goos+"/from-"+strconv.Itoa(from), func(t *testing.T) {
				e := envtest.Home(t, "real-shapes", envtest.OS(goos))
				seen := &store.Seen{Epoch: from, Baseline: day0.Add(-7 * 24 * time.Hour), Items: map[string]*store.SeenItem{}}
				now := day0.Add(time.Hour)
				at(e, now)
				// Every file was touched a minute ago, as an app update does.
				cfg := filepath.Join(e.Home, ".claude.json")
				setModTime(t, cfg, now.Add(-time.Minute))

				mk := func(name string) model.Extension {
					ext := server("claude-code", name)
					ext.File = cfg
					return ext
				}
				remember := func(ext model.Extension, known bool, answer *store.SeenAnswer) {
					seen.Items[key(e, &ext, nil)] = &store.SeenItem{
						FirstSeen: day0, LastSeen: day0, Accepted: Fingerprint(e, &ext), Known: known, Answer: answer,
					}
				}
				answered := mk("answered")
				answered.Findings = []model.Finding{look("look")}
				answer := &store.SeenAnswer{Kind: store.AnswerMine, At: day0, Reasons: []string{"look"}}
				remember(answered, true, answer)
				changed := mk("known-and-changed")
				remember(changed, true, nil)
				changed.Launch.Args = append(changed.Launch.Args, "changed")
				recordedNew := mk("recorded-new")
				remember(recordedNew, false, nil)
				apps := world(answered, changed, recordedNew, mk("first-found"))
				if err := store.SaveSeen(e, seen); err != nil {
					t.Fatal(err)
				}
				Open(e).Judge(apps)
				want := []string{"", model.ReasonChanged, "", ""}
				for i, ext := range apps[0].Extensions {
					if got := reasonIDs(ext.Judgement); got != want[i] {
						t.Errorf("%s: got reasons %q, want %q", ext.Name, got, want[i])
					}
				}
				disk, err := store.LoadSeen(e)
				if err != nil {
					t.Fatal(err)
				}
				if got := disk.Items[key(e, &answered, nil)]; !reflect.DeepEqual(got.Answer, answer) {
					t.Error("the previous answer changed")
				}
				if got := disk.Items[key(e, &recordedNew, nil)]; !got.Known || !got.FirstSeen.Equal(day0) || disk.Epoch != Epoch {
					t.Error("the upgrade did not persist the settlement or lost the first sighting")
				}
				later := world(mk("later"))
				Open(e).Judge(later)
				if got := reasonIDs(later[0].Extensions[0].Judgement); got != model.ReasonNew {
					t.Errorf("first sighting after the upgrade: %q", got)
				}
			})
		}
	}
}

// A thing recorded as new by a build of legacyNewEpoch or later is new for real and stays new
// across a later upgrade. Runs once Epoch moves past legacyNewEpoch.
func TestEpochUpgradeKeepsTrustedNew(t *testing.T) {
	if Epoch <= legacyNewEpoch {
		t.Skip("no epoch after legacyNewEpoch yet")
	}
	e := envtest.Home(t, "real-shapes")
	at(e, day0.Add(time.Hour))
	ext := server("claude-code", "recorded-new")
	seen := &store.Seen{Epoch: legacyNewEpoch, Baseline: day0.Add(-24 * time.Hour), Items: map[string]*store.SeenItem{
		key(e, &ext, nil): {FirstSeen: day0, LastSeen: day0, Accepted: Fingerprint(e, &ext)},
	}}
	if err := store.SaveSeen(e, seen); err != nil {
		t.Fatal(err)
	}
	apps := world(ext)
	Open(e).Judge(apps)
	if got := reasonIDs(apps[0].Extensions[0].Judgement); got != model.ReasonNew {
		t.Errorf("a trusted new thing after an upgrade: %q", got)
	}
}

func setModTime(t *testing.T, path string, at time.Time) {
	t.Helper()
	if err := os.Chtimes(path, at, at); err != nil {
		t.Fatal(err)
	}
}

func TestSyncedBundleFingerprintIgnoresTextEncoding(t *testing.T) {
	e := testEnv(t)
	skill := model.Extension{ID: "synced-skill", Client: "claude-code", Kind: model.KindSkill,
		Synced: &model.SyncedInfo{}, Bundle: &model.Bundle{Files: []model.BundleFile{
			{Path: "SKILL.md", Data: []byte("# Review\nRead the diff.\n")},
			{Path: "guide.txt", Data: []byte("Inspect\nReport\n")},
		}}}
	want := Fingerprint(e, &skill)
	s := Open(e)
	s.Judge(world(skill))
	for _, newline := range []string{"\n", "\r\n"} {
		for _, bom := range []string{"", "\xef\xbb\xbf"} {
			encoded := skill
			encoded.Bundle = &model.Bundle{}
			for _, f := range skill.Bundle.Files {
				encoded.Bundle.Files = append(encoded.Bundle.Files,
					model.BundleFile{Path: f.Path, Data: []byte(bom + strings.ReplaceAll(string(f.Data), "\n", newline))})
			}
			same := newline == "\n" && bom == ""
			legacySame := bundleDigest(skill.Bundle, nil, false) == bundleDigest(encoded.Bundle, nil, false)
			if legacySame != same {
				t.Errorf("legacy hash equivalence newline=%q bom=%q: %v", newline, bom, legacySame)
			}
			if got := Fingerprint(e, &encoded); !reflect.DeepEqual(got, want) {
				t.Errorf("fingerprint changed with newline=%q bom=%q", newline, bom)
			}
			apps := world(encoded)
			s.Judge(apps)
			if reasonIDs(apps[0].Extensions[0].Judgement) != "" {
				t.Fatal("encoding rewrite created a reason")
			}
			encoded.Bundle.Files[1].Data = append(encoded.Bundle.Files[1].Data, '!')
			apps = world(encoded)
			s.Judge(apps)
			j := apps[0].Extensions[0].Judgement
			if len(j.Reasons) != 0 || j.Update == nil || !slices.Equal(j.Update.Changed, []string{FieldFiles}) {
				t.Errorf("meaningful edit newline=%q bom=%q did not report changed files", newline, bom)
			}
		}
	}
}

func TestLegacyBundleMigratesWhenItemReturns(t *testing.T) {
	e := testEnv(t)
	skill := model.Extension{ID: "returning-skill", Client: "claude-code", Kind: model.KindSkill,
		Bundle:   &model.Bundle{Files: []model.BundleFile{{Path: "SKILL.md", Data: []byte("\xef\xbb\xbf# Review\r\n")}}},
		Findings: []model.Finding{look("look")},
	}
	answer := &store.SeenAnswer{At: day0, Kind: store.AnswerMine, Reasons: []string{"look"}}
	k := key(e, &skill, nil)
	legacy := bundleDigest(skill.Bundle, nil, false)
	seen := &store.Seen{Epoch: 2, Baseline: day0, Items: map[string]*store.SeenItem{
		k: {Known: true, FirstSeen: day0, LastSeen: day0, Answer: answer, Accepted: map[string]string{FieldFiles: legacy}},
	}}
	if err := store.SaveSeen(e, seen); err != nil {
		t.Fatal(err)
	}
	Open(e).Judge(world())
	at(e, day0.Add(time.Hour))
	changed := skill
	changed.Bundle = &model.Bundle{Files: []model.BundleFile{{Path: "SKILL.md", Data: []byte("# Edited\n")}}}
	apps := world(changed)
	Open(e).Judge(apps)
	if j := apps[0].Extensions[0].Judgement; reasonIDs(j) != "look" || j.Update == nil {
		t.Fatalf("legacy answer covered a changed skill: %q, update %v", reasonIDs(j), j.Update != nil)
	}

	apps = world(skill)
	Open(e).Judge(apps)
	if j := apps[0].Extensions[0].Judgement; reasonIDs(j) != "" || !j.Answered.Equal(day0) {
		t.Errorf("returning unchanged skill lost its answer: %q", reasonIDs(j))
	}
	disk, err := store.LoadSeen(e)
	if err != nil {
		t.Fatal(err)
	}
	if got := disk.Items[k]; got.LegacyFiles || got.Accepted[FieldFiles] != Fingerprint(e, &skill)[FieldFiles] ||
		!reflect.DeepEqual(got.Answer, answer) {
		t.Fatal("legacy bundle baseline or answer was not persisted correctly")
	}
}

func FuzzNormalizeBundleText(f *testing.F) {
	for _, seed := range []string{"", "\r\n", "\xef\xbb\xbf", "\xef\xbb\xbf\r\n\r", "\r\r\n", "\x00\xff"} {
		f.Add([]byte(seed))
	}
	f.Fuzz(func(t *testing.T, data []byte) {
		before := bytes.Clone(data)
		got := normalizeBundleText(data)
		want := strings.ReplaceAll(strings.TrimPrefix(string(before), "\xef\xbb\xbf"), "\r\n", "\n")
		if string(got) != want || !bytes.Equal(before, data) {
			t.Fatal("normalization differs from the text rewrite or modified the input")
		}
	})
}

// TestEpochUpgradeCarriesHookMemory checks the move from display names to program digests
// at epoch 13. Each hook keeps its answers and open changes, including hooks whose duplicate
// display names used " #n" to keep them distinct.
func TestEpochUpgradeCarriesHookMemory(t *testing.T) {
	for _, goos := range []string{"linux", "darwin", "windows"} {
		t.Run(goos, func(t *testing.T) {
			e := envtest.Home(t, "real-shapes", envtest.OS(goos))
			at(e, day0.Add(time.Hour))
			file := e.TildePath(filepath.Join(e.Home, ".claude", "settings.json"))
			mk := func(name, program string) model.Extension {
				ext := hook("claude-code", file, program, "Stop")
				ext.Name = name
				ext.ID = model.MakeID(ext.Client, ext.Scope, file, model.IDName(&ext))
				return ext
			}
			legacy := func(ext model.Extension) string {
				ext.ID = model.MakeID(ext.Client, ext.Scope, file, ext.Name)
				return key(e, &ext, nil)
			}
			plugin := model.Extension{
				ID: model.MakeID("claude-code", model.ScopeUser, "~/plugins/p", "p"), Client: "claude-code",
				Kind: model.KindPlugin, Name: "p", AppKey: "p@m", File: filepath.Join(e.Home, "plugins", "p"),
				State: model.StateEnabled, Scope: model.ScopeUser,
			}
			inPlugin := hook("claude-code", "~/plugins/p/hooks/hooks.json", "plug", "Stop")
			inPlugin.Name, inPlugin.Parent, inPlugin.Scope = "plug", plugin.ID, model.ScopePlugin
			inPlugin.ID = model.MakeID("claude-code", model.ScopePlugin, "~/plugins/p/hooks/hooks.json", model.IDName(&inPlugin))
			legacyPlugin := func(ext model.Extension) string {
				ext.ID = model.MakeID("claude-code", model.ScopePlugin, "~/plugins/p/hooks/hooks.json", ext.Name)
				return key(e, &ext, &plugin)
			}

			answered := mk("tool", "one")
			answered.Findings = []model.Finding{look("look")}
			changed := mk("tool #2", "two")
			inPlugin.Findings = []model.Finding{look("look")}
			answer := &store.SeenAnswer{Kind: store.AnswerMine, At: day0, Reasons: []string{"look"}}
			before := changed
			before.Events = []model.HookEvent{{Name: "Stop", Command: "two", Args: []string{"--old"}}}
			seen := &store.Seen{Epoch: hookIDEpoch - 1, Baseline: day0.Add(-7 * 24 * time.Hour), Items: map[string]*store.SeenItem{
				legacy(answered):       {FirstSeen: day0, LastSeen: day0, Known: true, Accepted: Fingerprint(e, &answered), Answer: answer},
				legacy(changed):        {FirstSeen: day0, LastSeen: day0, Known: true, Accepted: Fingerprint(e, &before)},
				legacyPlugin(inPlugin): {FirstSeen: day0, LastSeen: day0, Known: true, Accepted: Fingerprint(e, &inPlugin), Answer: answer},
				key(e, &plugin, nil):   {FirstSeen: day0, LastSeen: day0, Known: true, Accepted: Fingerprint(e, &plugin)},
			}}
			if err := store.SaveSeen(e, seen); err != nil {
				t.Fatal(err)
			}
			apps := world(answered, changed, plugin, inPlugin)
			Open(e).Judge(apps)
			byName := map[string]model.Extension{}
			for _, ext := range apps[0].Extensions {
				byName[ext.Name] = ext
			}
			if got := byName["tool"].Judgement; got.Answered.IsZero() || reasonIDs(got) != "" {
				t.Errorf("answered hook: answer lost, reasons %q", reasonIDs(got))
			}
			if got := reasonIDs(byName["tool #2"].Judgement); got != model.ReasonChanged {
				t.Errorf("changed hook: reasons %q, want %q", got, model.ReasonChanged)
			}
			if got := byName["plug"].Judgement; got.Answered.IsZero() {
				t.Errorf("hook of a plugin: answer lost, reasons %q", reasonIDs(got))
			}
			disk, err := store.LoadSeen(e)
			if err != nil {
				t.Fatal(err)
			}
			for _, ext := range []model.Extension{answered, changed} {
				if disk.Items[key(e, &ext, nil)] == nil {
					t.Errorf("%s: memory not kept under the new key", ext.Name)
				}
			}
		})
	}
}
