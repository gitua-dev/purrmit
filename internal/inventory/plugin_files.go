package inventory

import (
	"path/filepath"
	"slices"
	"strings"

	"github.com/gitua-dev/purrmit/internal/clients"
	"github.com/gitua-dev/purrmit/internal/formats"
	"github.com/gitua-dev/purrmit/internal/model"
)

// PluginFiles is the part of the bundle of a plugin's folder that is the plugin's own: every file
// and every entry not read outside the folders of its skills (partDirs, relative to the plugin's
// folder with forward slashes, "" for the folder itself). Each skill keeps its files; whatever
// no skill holds (commands, agents, hook and server files, scripts) is read and checked as the
// plugin's. An entry not read that the manifest names as a part (declared, from
// clients.PluginDeclaredParts), lies in a folder it names or holds one, is marked
// (model.UnreadEntry.Part). A check of a plugin's folder and a scan of an installed plugin both
// take the plugin's own files from here.
func PluginFiles(b *model.Bundle, partDirs, declared []string) *model.Bundle {
	if b == nil {
		return nil
	}
	inside := func(p string) bool {
		for _, dir := range partDirs {
			if dir == "" || strings.HasPrefix(p, dir+"/") {
				return true
			}
		}
		return false
	}
	own := &model.Bundle{Truncated: b.Truncated, Skipped: b.Skipped}
	for _, f := range b.Files {
		if !inside(f.Path) {
			own.Files = append(own.Files, f)
		}
	}
	for _, f := range b.Views {
		if !inside(f.Path) {
			own.Views = append(own.Views, f)
		}
	}
	for _, f := range b.Dependencies {
		if !inside(f.Path) {
			own.Dependencies = append(own.Dependencies, f)
		}
	}
	for _, u := range b.Unread {
		if !inside(u.Path) {
			u.Part = u.Part || namedPart(u.Path, declared)
			own.Unread = append(own.Unread, u)
		}
	}
	for _, u := range b.Unfollowed {
		if !inside(u) {
			own.Unfollowed = append(own.Unfollowed, u)
		}
	}
	return own
}

// namedPart reports an entry (a folder ends in "/") that is a path the manifest names, lies in a
// folder it names, or is a folder that holds one.
func namedPart(entry string, declared []string) bool {
	e := strings.TrimSuffix(entry, "/")
	for _, d := range declared {
		d = strings.TrimSuffix(d, "/")
		if e == d || strings.HasPrefix(e, d+"/") || strings.HasPrefix(d, e+"/") {
			return true
		}
	}
	return false
}

// pluginManifest is the manifest of a plugin among the files of its folder (the first of
// clients.PluginManifests that was read and is JSON); nil when there is none.
func pluginManifest(b *model.Bundle) *formats.Node {
	if b == nil {
		return nil
	}
	for _, rel := range clients.PluginManifests {
		if f := b.File(rel); f != nil {
			if doc, err := formats.Parse(f.Data, formats.JSON); err == nil && doc.Root != nil {
				return doc.Root
			}
		}
	}
	return nil
}

// pluginBundles gives every plugin of an app whose record names its folder the plugin's own
// files (PluginFiles), read the way a skill's folder is: its commands and agents are text the
// agent reads, checked like a skill's. The folders of the plugin's skills are left to the
// skills. A plugin whose record names a file, or a folder that is not there, keeps no bundle.
func (w *work) pluginBundles(exts []model.Extension) {
	for i := range exts {
		plugin := &exts[i]
		if plugin.Kind != model.KindPlugin || plugin.Bundle != nil || plugin.File == "" {
			continue
		}
		if info, err := w.env.Stat(plugin.File); err != nil || !info.IsDir() {
			continue
		}
		var dirs []string
		var skills []*model.Extension
		var hooks []model.Extension
		for j := range exts {
			part := &exts[j]
			if part.Parent == plugin.ID && part.Kind == model.KindHook {
				hooks = append(hooks, *part)
			}
			if part.Parent != plugin.ID || part.Kind != model.KindSkill {
				continue
			}
			rel, err := filepath.Rel(plugin.File, part.File)
			if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
				continue
			}
			if rel = filepath.ToSlash(rel); rel == "." {
				rel = ""
			}
			dirs, skills = append(dirs, rel), append(skills, part)
		}
		b := w.bundle(plugin.File)
		if b == nil {
			continue
		}
		parts := clients.PluginDeclaredParts(pluginManifest(b))
		if plugin.Client == clients.ClaudeCodeID {
			d := plugin.Declares
			if d == nil {
				d = clients.BundleDeclares(b, nil)
			}
			parts = d.Parts
			whole := *b
			whole.Files = slices.Clone(b.Files)
			b = &whole
			if plugin.Starts = clients.MarkPluginStarts(b, d, dirs, hooks); plugin.Starts == nil {
				plugin.Starts = &model.Starts{}
			}
			for j, skill := range skills {
				if skill.Bundle != nil {
					continue
				}
				alone := w.bundle(skill.File)
				if marked := clients.CarryMarks(b, alone, dirs[j]); marked != alone {
					skill.Bundle = w.settle(bundleKey{dir: skill.File, plugin: plugin.ID}, marked)
				}
			}
		}
		own := PluginFiles(b, dirs, parts)
		plugin.Bundle = w.settle(bundleKey{dir: plugin.File, plugin: plugin.ID}, own)
	}
}
