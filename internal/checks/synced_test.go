package checks_test

import (
	"reflect"
	"testing"

	"github.com/gitua-dev/purrmit/internal/checks"
	"github.com/gitua-dev/purrmit/internal/clients"
	"github.com/gitua-dev/purrmit/internal/env/envtest"
	"github.com/gitua-dev/purrmit/internal/model"
)

// pluginReasons runs discovery on a fixture home and the checks on every plugin: the reasons of each
// plugin by its name, and the value of the count parameter.
func pluginReasons(t *testing.T, set string) (found map[string]string, plugins []string) {
	t.Helper()
	e := envtest.Home(t, set, envtest.InProject("work/app"))
	found = map[string]string{}
	for _, app := range clients.Discover(e) {
		for i := range app.Extensions {
			ext := &app.Extensions[i]
			if ext.Kind != model.KindPlugin {
				continue
			}
			plugins = append(plugins, ext.Name)
			for _, f := range checks.Run(ext, checks.Context{Home: e.Home}) {
				if f.ID == checks.SyncedRemote {
					if f.Outcome != model.OutcomeNote {
						t.Errorf("%s: outcome %v, want a note", ext.Name, f.Outcome)
					}
					found[ext.Name] = f.Params[checks.ParamCount]
				}
			}
		}
	}
	return found, plugins
}

// The finding belongs to the synced plugin that has a remote server, with the count of its remote
// servers; never on a synced plugin with only skills or local servers (or nothing switched on), and
// never on a plugin installed on this computer, whatever servers it has.
func TestR2SyncedRemote(t *testing.T) {
	found, plugins := pluginReasons(t, "claude-code-synced")
	want := map[string]string{
		"acme-tools":      "2", // two remote servers; the local one and the one with no address do not count
		"also-installed":  "1",
		"broken-manifest": "1",
		"one-server-off":  "1", // alpha is switched off in the toggle list, beta is not
		"інструменти":     "1",
	}
	if !reflect.DeepEqual(found, want) {
		t.Errorf("synced-remote on %v, want %v (plugins %v)", found, want, plugins)
	}
	for _, none := range []string{"local-only", "skills-only", "switched-off", "broken-servers", "empty-listed", "extra"} {
		if _, bad := found[none]; bad {
			t.Errorf("%s: no remote server that is on, no reason", none)
		}
	}
}

func TestR2SyncedRemoteNeverOnInstalledPlugins(t *testing.T) {
	for _, set := range []string{"claude-code-plugin", "codex-plugins", "antigravity-plugins"} {
		found, plugins := pluginReasons(t, set)
		if len(plugins) == 0 {
			t.Errorf("%s: no plugin found, the test checks nothing", set)
		}
		// The one plugin of the Codex fixture that came from the account (a marketplace the
		// config names nowhere) connects a service; no installed plugin gets the reason.
		want := map[string]string{}
		if set == "codex-plugins" {
			want["stray"] = "1"
		}
		if !reflect.DeepEqual(found, want) {
			t.Errorf("%s: synced-remote on %v, want %v", set, found, want)
		}
	}
}

// The check on its own: the record is all it sees.
func TestR2SyncedRemoteRecord(t *testing.T) {
	cases := []struct {
		name string
		ext  model.Extension
		want string
	}{
		{"remote servers", model.Extension{Kind: model.KindPlugin, Synced: &model.SyncedInfo{RemoteServers: 3}}, "3"},
		{"none", model.Extension{Kind: model.KindPlugin, Synced: &model.SyncedInfo{}}, ""},
		{"not synced", model.Extension{Kind: model.KindPlugin}, ""},
		{"a part is not judged", model.Extension{Kind: model.KindSkill, Synced: &model.SyncedInfo{RemoteServers: 1}}, ""},
	}
	for _, c := range cases {
		ext := c.ext
		got := ""
		for _, f := range checks.Run(&ext, checks.Context{}) {
			if f.ID == checks.SyncedRemote {
				got = f.Params[checks.ParamCount]
			}
		}
		if got != c.want {
			t.Errorf("%s: count %q, want %q", c.name, got, c.want)
		}
	}
}

// The two records that exist only to be told about carry their reason: the switch of an app that
// allows the mode without questions, and an allow rule whose server is gone.
func TestSwitchAndAllowRuleReasons(t *testing.T) {
	got := checks.Run(&model.Extension{Kind: model.KindSetting, Name: model.SettingBypassMode}, checks.Context{})
	if len(got) != 1 || got[0].ID != checks.AppNoConfirmations || got[0].Outcome != model.OutcomeWorthALook {
		t.Errorf("switch: %+v", got)
	}
	if got := checks.Run(&model.Extension{Kind: model.KindSetting, Name: "some-other-switch"}, checks.Context{}); len(got) != 0 {
		t.Errorf("a switch nobody knows has no reason: %+v", got)
	}
	got = checks.Run(&model.Extension{Kind: model.KindAllowRule, Name: "gone"}, checks.Context{})
	if len(got) != 1 || got[0].ID != checks.AllowWithoutServer || got[0].Outcome != model.OutcomeWorthALook || got[0].Params[checks.ParamServer] != "gone" {
		t.Errorf("allow rule: %+v", got)
	}
}
