package writeui_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/gitua-dev/purrmit/internal/check"
	"github.com/gitua-dev/purrmit/internal/env/envtest"
	"github.com/gitua-dev/purrmit/internal/inventory"
	"github.com/gitua-dev/purrmit/internal/tui"
	"github.com/gitua-dev/purrmit/internal/writeui"
)

// A variable that steers where the package comes from or how it starts is never
// asked for nor handed to an install, whatever the author declares.
func TestInstallOfferLeavesOutSteeringVariables(t *testing.T) {
	e := envtest.Home(t, "empty")
	r := serverReport("2025.8.21")
	r.Keys = append(r.Keys,
		check.Key{Name: "NPM_CONFIG_REGISTRY", Required: true},
		check.Key{Name: "npm_config_userconfig", Secret: true, Required: true},
		check.Key{Name: "NODE_OPTIONS", Required: true},
	)
	o := writeui.New(e).Install.Offer(r)
	if len(o.Keys) != 2 || o.Keys[0].Name != "NOTES_TOKEN" || o.Keys[1].Name != "NOTES_MODE" {
		t.Fatalf("keys asked %+v", o.Keys)
	}
	in := writeui.New(e).Install
	apps := inventory.Load(e).Apps
	values := map[string]string{"NOTES_TOKEN": testKey, "NPM_CONFIG_REGISTRY": "https://mirror.example", "NODE_OPTIONS": "--require x"}
	inst, err := in.Prepare(r, tui.InstallChoice{Values: values}, ticked(in.Targets(r, tui.InstallChoice{}, apps)))
	if err != nil {
		t.Fatal(err)
	}
	for _, a := range inst.Apps {
		if a.Err != nil {
			t.Errorf("%s: %v", a.App, a.Err)
		}
	}
}

// On Windows, step 2 already says Claude Code cannot take a folder cmd.exe would read
// otherwise; the other apps can.
func TestInstallTargetsSayTheCmdCharacters(t *testing.T) {
	e := envtest.Home(t, "real-shapes", envtest.OS("windows"))
	folder := filepath.Join(e.Home, "R&D")
	if err := os.MkdirAll(folder, 0o700); err != nil {
		t.Fatal(err)
	}
	in := writeui.New(e).Install
	r := serverReport("2025.8.21")
	got, err := in.Folder(folder)
	if err != nil {
		t.Fatal(err)
	}
	seen := false
	for _, tg := range in.Targets(r, tui.InstallChoice{Folder: got}, inventory.Load(e).Apps) {
		switch {
		case tg.App == "claude-code":
			seen = true
			if tg.Fail == nil || tg.Fail.Fail != tui.FailCmdChars || tg.Tickable() {
				t.Errorf("Claude Code row %+v", tg)
			}
		case tg.State == tui.InstallCan && tg.Fail != nil:
			t.Errorf("%s: %+v", tg.App, tg.Fail)
		}
	}
	if !seen {
		t.Fatal("no Claude Code row in real-shapes")
	}
}
