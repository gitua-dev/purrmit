package clients

import (
	"path/filepath"
	"strconv"
	"strings"

	"github.com/gitua-dev/purrmit/internal/formats"
	"github.com/gitua-dev/purrmit/internal/model"
)

// Codex switches skills off in the user's config.toml (a skill was once listed as
// on that the file had switched off). Read on 2026-12-05 in github.com/openai/codex, main at dac6ca8:
//   - codex-rs/config/src/skills_config.rs: [[skills.config]] entries hold `path` or `name` (one
//     of the two; both or neither and the entry is ignored) and `enabled`. Only the user's
//     config.toml (and flags of a session) give rules, not a project's or the system's file. The
//     rules apply in order and a later one wins; a repeated selector replaces the earlier one;
//   - a `path` is an AbsolutePathBuf (codex-rs/utils/absolute-path/src/lib.rs): "~", "~/" (and
//     "~\" on Windows) mean the home folder, a relative path is relative to the folder of the
//     config file (config/src/loader/layer_io.rs), and the path is canonicalized when it exists.
//     It is compared with the path of the skill's SKILL.md file and nothing else
//     (ext/skills/src/host_outcome.rs, `disabled_paths.contains(&skill.path_to_skills_md)`), so a
//     path to the skill's folder switches nothing off. A path no skill has changes nothing;
//   - a `name` is compared with the skill's name, which is the `name` of its frontmatter
//     (ext/skills/src/loader); a skill of a plugin is named "<plugin>:<skill>", which purrmit does
//     not build, so a name rule is applied to the skills outside plugins only;
//   - [skills.bundled] enabled = false leaves out the skills Codex ships with (the System root
//     <codex home>/skills/.system: skills/src/lib.rs system_cache_root_dir; ext/skills/src/
//     host_service.rs drops that root). They are still on disk: purrmit lists them as off.

// codexSkillRule is one [[skills.config]] entry that selects something.
type codexSkillRule struct {
	path, name string
	enabled    bool
}

// applyCodexSkillSwitches switches off the Codex skills the user's config.toml switches off.
func applyCodexSkillSwitches(ctx *Context, userDoc *formats.Doc, userCfg string) {
	if userDoc == nil {
		return
	}
	skills := userDoc.Root.Get("skills")
	if !codexSkillsTableValid(skills) {
		return
	}
	rules, valid := codexSkillRules(ctx, skills.Get("config"), filepath.Dir(userCfg))
	if !valid {
		return
	}
	bundledOff := false
	if on := skills.Path("bundled", "enabled"); on != nil && on.Kind == formats.Bool && !on.Bool {
		bundledOff = true
	}
	if len(rules) == 0 && !bundledOff {
		return
	}
	system := ""
	if paths, _ := ctx.Paths("skills", "user"); len(paths) > 0 {
		system = filepath.Join(paths[0], codexSystemSkills)
	}
	for i := range ctx.res.Extensions {
		ext := &ctx.res.Extensions[i]
		if ext.Kind != model.KindSkill {
			continue
		}
		if bundledOff && system != "" && filepath.Dir(ext.File) == system {
			ext.State = model.StateDisabled
			continue
		}
		file := ctx.Env.RealPath(filepath.Join(ext.File, SkillFile))
		name := ""
		on := true
		matched := false
		for _, r := range rules {
			switch {
			case r.path != "":
				if r.path != file {
					continue
				}
			case ext.Scope == model.ScopePlugin:
				continue
			default:
				if name == "" {
					name = codexSkillName(ctx, ext)
				}
				if r.name != name {
					continue
				}
			}
			on, matched = r.enabled, true
		}
		if matched && !on {
			ext.State = model.StateDisabled
		}
	}
}

// codexSkillsTableValid reports whether Codex can read the [skills] table as a whole, apart from
// its `config` list (codexSkillRules checks that one). Codex reads the table into SkillsConfig
// (codex-rs/config/src/skills_config.rs at dac6ca8) and on any error warns and takes nothing of it:
// no rule and the default for the shipped skills. Its fields: `bundled` a table whose `enabled`,
// when written, is a boolean; `include_instructions` a boolean; `max_context_tokens` a whole
// number above zero (NonZeroUsize). Other keys are ignored: deny_unknown_fields there is an
// attribute of the JSON schema (schemars), not of reading (serde). No table: nothing to apply,
// false.
func codexSkillsTableValid(skills *formats.Node) bool {
	if skills == nil || skills.Kind != formats.Object {
		return false
	}
	if b := skills.Get("bundled"); b != nil {
		if b.Kind != formats.Object {
			return false
		}
		if on := b.Get("enabled"); on != nil && on.Kind != formats.Bool {
			return false
		}
	}
	if v := skills.Get("include_instructions"); v != nil && v.Kind != formats.Bool {
		return false
	}
	if v := skills.Get("max_context_tokens"); v != nil {
		if v.Kind != formats.Number {
			return false
		}
		n, err := strconv.ParseInt(v.Text, 0, 64)
		if err != nil || n <= 0 {
			return false
		}
	}
	return true
}

// codexSkillRules reads the [[skills.config]] entries in order. A repeated selector moves to the
// place of its last entry, as in Codex (skill_config_rules_from_stack). valid is false when Codex
// could not read the [skills] table at all: an entry that is not a table, `enabled` missing (it
// has no default) or not a boolean, `path` or `name` not text. Codex then warns and applies no
// rule of the file and keeps its shipped skills, and so does purrmit.
func codexSkillRules(ctx *Context, list *formats.Node, base string) (rules []codexSkillRule, valid bool) {
	if list == nil {
		return nil, true
	}
	if list.Kind != formats.Array {
		return nil, false
	}
	for _, entry := range list.Items {
		if entry == nil || entry.Kind != formats.Object {
			return nil, false
		}
		on := entry.Get("enabled")
		if on == nil || on.Kind != formats.Bool {
			return nil, false
		}
		path, hasPath := entry.Get("path").Str()
		name, hasName := entry.Get("name").Str()
		if p := entry.Get("path"); p != nil && !hasPath || entry.Get("name") != nil && !hasName {
			return nil, false
		}
		var r codexSkillRule
		switch {
		case hasPath && !hasName:
			r.path = codexRulePath(ctx, path, base)
		case hasName && !hasPath && strings.TrimSpace(name) != "":
			r.name = strings.TrimSpace(name)
		default:
			continue
		}
		if r.path == "" && r.name == "" {
			continue
		}
		r.enabled = on.Bool
		kept := rules[:0]
		for _, old := range rules {
			if old.path != r.path || old.name != r.name {
				kept = append(kept, old)
			}
		}
		rules = append(kept, r)
	}
	return rules, true
}

// codexRulePath resolves the path of a rule the way Codex does (see the top of the file). A path
// that does not lead into the home folder or the working folder is compared as written: purrmit
// does not follow it out of the places it reads.
func codexRulePath(ctx *Context, path, base string) string {
	e := ctx.Env
	switch {
	case path == "~":
		path = e.Home
	case strings.HasPrefix(path, "~/"):
		path = filepath.Join(e.Home, strings.TrimLeft(path[2:], "/"))
	case e.OS == "windows" && strings.HasPrefix(path, `~\`):
		path = filepath.Join(e.Home, strings.TrimLeft(path[2:], `\`))
	case !filepath.IsAbs(path) && !isAbsPath(path):
		if base == "" || base == "." {
			return ""
		}
		path = filepath.Join(base, path)
	}
	path = filepath.Clean(filepath.FromSlash(path))
	for _, root := range []string{e.Home, e.Cwd} {
		if root != "" && (path == root || strings.HasPrefix(path, root+string(filepath.Separator))) {
			return e.RealPath(path)
		}
	}
	return path
}

// codexSkillName is the name Codex knows a skill by: its frontmatter's, else its folder's.
func codexSkillName(ctx *Context, ext *model.Extension) string {
	if data, err := ctx.Env.ReadFile(filepath.Join(ext.File, SkillFile)); err == nil {
		if meta, _, _ := ParseSkill(data); meta.Name != "" {
			return meta.Name
		}
	}
	return filepath.Base(ext.File)
}
