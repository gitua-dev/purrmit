package clients

import (
	"testing"

	"github.com/gitua-dev/purrmit/internal/env/envtest"
	"github.com/gitua-dev/purrmit/internal/model"
)

// codexSkillRows lists the skill records of Codex.
func codexSkillRows(t *testing.T, app AppResult) map[string]string {
	t.Helper()
	out := map[string]string{}
	for _, ext := range app.Extensions {
		if ext.Kind == model.KindSkill {
			out[ext.Name] = ext.State.Code()
		}
	}
	return out
}

// A skill switched off in config.toml was once listed as
// on). [[skills.config]] switches a skill off by the path of its SKILL.md (with ~ and relative to
// the config's folder) or by its frontmatter name; the later entry wins; a folder path, a path
// no skill has and an entry with both selectors change nothing.
func TestCodexSkillsConfigSwitchesOff(t *testing.T) {
	e := envtest.Home(t, "codex-skills-config")
	app := discoverApp(t, e, "codex")
	got := codexSkillRows(t, app)
	want := map[string]string{
		"hatch-pet":   "disabled", // ~/…/SKILL.md, enabled = false
		"folder-only": "enabled",  // the rule names its folder, not its SKILL.md
		"by-name":     "disabled", // name = "renamed-skill", the name of its frontmatter
		"shipped":     "enabled",  // .system, [skills.bundled] not set
		"re-enabled":  "enabled",  // off, then on
		"relative":    "disabled", // ../.agents/… from ~/.codex
	}
	for name, state := range want {
		if got[name] != state {
			t.Errorf("%s: %q, want %q (all: %v)", name, got[name], state, got)
		}
	}
	if len(got) != len(want) {
		t.Errorf("skills %v, want %v", got, want)
	}
	if len(app.Problems) != 0 {
		t.Errorf("problems %v", app.Problems)
	}
}

// [skills.bundled] enabled = false leaves out the skills Codex ships with; a [skills] table that
// Codex cannot read (an entry without `enabled`) applies no rule at all.
func TestCodexSkillsConfigBundledAndInvalid(t *testing.T) {
	e := envtest.Home(t, "codex-skills-config")
	write(t, e, at(e, ".codex/config.toml"), "[skills.bundled]\nenabled = false\n\n[[skills.config]]\npath = \"~/.codex/skills/hatch-pet/SKILL.md\"\nenabled = false\n")
	got := codexSkillRows(t, discoverApp(t, e, "codex"))
	if got["shipped"] != "disabled" || got["hatch-pet"] != "disabled" || got["folder-only"] != "enabled" {
		t.Errorf("bundled off: %v", got)
	}

	write(t, e, at(e, ".codex/config.toml"), "[skills.bundled]\nenabled = false\n\n[[skills.config]]\npath = \"~/.codex/skills/hatch-pet/SKILL.md\"\nenabled = false\n\n[[skills.config]]\nname = \"folder-only\"\n")
	got = codexSkillRows(t, discoverApp(t, e, "codex"))
	for name, state := range got {
		if state != "enabled" {
			t.Errorf("an unreadable [skills] table switched %s off", name)
		}
	}

	// A rule in a project's config.toml is not Codex's: only the user's file gives rules.
	e = envtest.Home(t, "codex-skills-config", startIn("proj"))
	write(t, e, at(e, ".codex/config.toml"), "[projects.\""+at(e, "proj")+"\"]\ntrust_level = \"trusted\"\n")
	write(t, e, at(e, "proj/.codex/config.toml"), "[[skills.config]]\npath = \"~/.codex/skills/hatch-pet/SKILL.md\"\nenabled = false\n")
	if got := codexSkillRows(t, discoverApp(t, e, "codex")); got["hatch-pet"] != "enabled" {
		t.Errorf("a project's rule applied: %v", got)
	}
}

// A plugin of the account (openai-curated-remote, named nowhere in config.toml) and
// a bundled plugin of the same name are two records, one per marketplace, both on. Codex loads
// the remote one when the account lists it as installed (codex-rs/core-plugins/src/loader.rs,
// remote_installed_plugins_to_config), which the files do not say, and drops the bundled twin
// only while the remote catalog is active (merge_configured_plugins_with_remote_installed): not
// decidable from the files, so both stay and the key tells them apart.
func TestCodexSameNameInTwoMarketplaces(t *testing.T) {
	e := envtest.Home(t, "empty")
	write(t, e, at(e, ".codex/config.toml"), "[plugins.\"visualize@openai-bundled\"]\nenabled = true\n")
	write(t, e, at(e, ".codex/plugins/cache/openai-bundled/visualize/1.0.114/.codex-plugin/plugin.json"), `{"name": "visualize"}`)
	write(t, e, at(e, ".codex/plugins/cache/openai-curated-remote/visualize/1.0.109/.codex-plugin/plugin.json"), `{"name": "visualize"}`)
	app := discoverApp(t, e, "codex")
	var keys []string
	for _, ext := range app.Extensions {
		if ext.Kind != model.KindPlugin {
			continue
		}
		keys = append(keys, ext.AppKey)
		if ext.Name != "visualize" || ext.State != model.StateEnabled {
			t.Errorf("%s: %q %s", ext.AppKey, ext.Name, ext.State.Code())
		}
		if remote := ext.AppKey == "visualize@openai-curated-remote"; remote != (ext.Synced != nil) {
			t.Errorf("%s: synced %v", ext.AppKey, ext.Synced)
		}
	}
	if len(keys) != 2 || keys[0] != "visualize@openai-bundled" || keys[1] != "visualize@openai-curated-remote" {
		t.Errorf("plugins %v", keys)
	}
}
