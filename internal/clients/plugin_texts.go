package clients

import (
	"path"
	"slices"
	"strings"

	"github.com/gitua-dev/purrmit/internal/checks"
	"github.com/gitua-dev/purrmit/internal/formats"
	"github.com/gitua-dev/purrmit/internal/model"
	"github.com/gitua-dev/purrmit/internal/sanitize"
)

// Which texts of a Claude Code plugin are its skills and its commands. A plugin is read in three
// places: checked before it is installed, installed, and lying in somebody's project. All of them
// take the texts from here, so that one plugin is never judged in two ways.

// PluginWithEntry is the manifest of a plugin together with the entry of the catalog that lists it
// (code.claude.com/docs/en/plugins/manifest-reference, "Marketplace entries and the manifest",
// read 2026-12-30). Without a manifest the entry is the manifest. With one, the texts and hooks of the entry
// are added to its own. The app lets the hooks of the entry take the place of the manifest's for the
// same event, and refuses a plugin whose entry says "strict": false and names parts: here all of them
// count, since what is told is then never too little.
func PluginWithEntry(manifest, entry *formats.Node) *formats.Node {
	if manifest == nil || manifest.Kind != formats.Object {
		if entry != nil && entry.Kind == formats.Object {
			return entry
		}
		return manifest
	}
	out := *manifest
	out.Members = slices.Clone(manifest.Members)
	for _, key := range []string{"commands", "agents", "skills", "outputStyles", "hooks"} {
		more := declared(entry.Get(key))
		if len(more) == 0 {
			continue
		}
		both := &formats.Node{Kind: formats.Array, Items: slices.Concat(declared(manifest.Get(key)), more)}
		out.Members = slices.DeleteFunc(out.Members, func(m formats.Member) bool { return m.Key == key })
		out.Members = append(out.Members, formats.Member{Key: key, Value: both})
	}
	return &out
}

// DeclaresOf is what a manifest says about the texts of its plugin.
func DeclaresOf(manifest *formats.Node) *model.PluginDeclares {
	d := &model.PluginDeclares{Parts: PluginDeclaredParts(manifest), SkillsKey: manifest.Get("skills") != nil}
	d.Skills, d.Elsewhere = CheckedSkillDirs(manifest)
	place := func(n *formats.Node) {
		if s, ok := n.Str(); ok {
			if rel, ok := LooseRel(strings.TrimSpace(s)); ok {
				d.Commands = append(d.Commands, rel)
			}
		}
	}
	d.Agents = namedPaths(manifest.Get("agents"))
	for _, item := range declared(manifest.Get("commands")) {
		place(item)
		if item.Kind != formats.Object {
			continue
		}
		item.Each(func(name string, v *formats.Node) {
			place(v)
			place(v.Get("source"))
			if text, ok := v.Get("content").Str(); ok {
				d.Written = append(d.Written, model.BundleFile{Path: PluginManifest + "#" + sanitize.Line(name), Data: []byte(text)})
			}
		})
	}
	return d
}

// PluginSkills are the skill folders among the files of a plugin (paths relative to its root), as the
// app reads them: those under skills/ and under every folder the manifest names (a named folder may be
// one skill itself), and the root of the plugin when it holds a SKILL.md and there is neither a skills/
// folder nor a "skills" key. Each folder once, outermost only.
func PluginSkills(d *model.PluginDeclares, files []string) (dirs []string) {
	if d == nil {
		d = DeclaresOf(nil)
	}
	var all []string
	for _, f := range files {
		if strings.EqualFold(path.Base(f), SkillFile) {
			all = append(all, folderOf(f))
		}
	}
	slices.Sort(all)
	within := func(p, dir string) bool { return dir == "" || p == dir || strings.HasPrefix(p, dir+"/") }
	add := func(dir string) {
		if !slices.ContainsFunc(dirs, func(have string) bool { return within(dir, have) }) {
			dirs = append(dirs, dir)
		}
	}
	for _, base := range d.Skills {
		for _, dir := range all {
			if within(dir, base) {
				add(dir)
			}
		}
	}
	own := slices.ContainsFunc(files, func(f string) bool { return strings.HasPrefix(f, "skills/") })
	if !d.SkillsKey && !own && slices.Contains(all, "") {
		add("")
	}
	return dirs
}

// folderOf is the folder of a file, "" for the plugin itself.
func folderOf(f string) string {
	if dir := path.Dir(f); dir != "." {
		return dir
	}
	return ""
}

// PluginAgents are the texts of the agents of a plugin: those of agents/ and those the manifest names.
func PluginAgents(d *model.PluginDeclares, files []string) (out []string) {
	for _, f := range files {
		if strings.EqualFold(path.Ext(f), ".md") && slices.ContainsFunc(append([]string{"agents"}, d.Agents...), func(at string) bool {
			return f == at || strings.HasPrefix(f, at+"/")
		}) {
			out = append(out, f)
		}
	}
	return out
}

// MarkPluginStarts gives what a plugin runs by itself from its commands, and marks the files its texts
// start: a command or a skill can start a file that lies with another part of the plugin, and that part
// is judged by itself. b holds every file of the plugin, skillDirs are its skills, hooks those of the
// plugin itself.
func MarkPluginStarts(b *model.Bundle, d *model.PluginDeclares, skillDirs []string, hooks []model.Extension) *model.Starts {
	if b == nil {
		return nil
	}
	in := func(p, dir string) bool { return dir == "" || strings.HasPrefix(p, dir+"/") }
	commands := CommandStarts(b, d)
	checks.MarkStarted(b, commands, func(p string) bool {
		return !slices.ContainsFunc(skillDirs, func(dir string) bool { return in(p, dir) })
	})
	checks.MarkStarted(b, &model.Starts{Hooks: hooks}, func(string) bool { return false })
	for _, dir := range skillDirs {
		skill := &model.Bundle{}
		for _, f := range b.Files {
			if in(f.Path, dir) {
				f.Path = strings.TrimPrefix(strings.TrimPrefix(f.Path, dir), "/")
				skill.Files = append(skill.Files, f)
			}
		}
		checks.MarkStarted(b, SkillStarts(skill), func(p string) bool { return in(p, dir) })
	}
	return commands
}

// CarryMarks gives the files of a skill, read by themselves, the marks of the whole plugin: a command, a
// hook or another skill can start a file of theirs. It is skill itself when there is nothing to mark.
func CarryMarks(whole, skill *model.Bundle, dir string) *model.Bundle {
	if whole == nil || skill == nil {
		return skill
	}
	runs := map[string]bool{}
	for _, f := range whole.Files {
		if f.Runs {
			runs[f.Path] = true
		}
	}
	files := slices.Clone(skill.Files)
	marked := false
	for i := range files {
		if at := path.Join(dir, files[i].Path); runs[at] && !files[i].Runs {
			files[i].Runs, marked = true, true
		}
	}
	if !marked {
		return skill
	}
	out := *skill
	out.Files = files
	return &out
}

// PluginCommands are the command files among the files of a plugin: the texts of commands/ and those
// the manifest names, by themselves or by their folder. The folder may be the plugin itself. A SKILL.md
// there is a command too, unless it is one of the skills.
func PluginCommands(d *model.PluginDeclares, files []string) (out []string) {
	if d == nil {
		d = DeclaresOf(nil)
	}
	named := map[string]bool{"commands": true}
	for _, at := range d.Commands {
		named[at] = true
	}
	skills := map[string]bool{}
	for _, dir := range PluginSkills(d, files) {
		skills[dir] = true
	}
	for _, f := range files {
		if !strings.EqualFold(path.Ext(f), ".md") {
			continue
		}
		if strings.EqualFold(path.Base(f), SkillFile) && skills[folderOf(f)] {
			continue
		}
		for at := f; ; {
			if named[at] {
				out = append(out, f)
				break
			}
			if at == "" {
				break
			}
			if at = path.Dir(at); at == "." {
				at = ""
			}
		}
	}
	return out
}
