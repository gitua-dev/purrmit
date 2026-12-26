package check

import (
	"path"
	"slices"
	"strings"

	"github.com/gitua-dev/purrmit/internal/clients"
	"github.com/gitua-dev/purrmit/internal/formats"
	"github.com/gitua-dev/purrmit/internal/model"
)

// The agents and the commands of a plugin are Markdown the agent is given as orders, like the
// SKILL.md of a skill: a check names them as such.

// agentTextKeys are the keys of a manifest that name agents and commands, and the folders a
// plugin keeps them in without naming them.
var agentTextKeys = []string{"agents", "commands"}

// maxDeclaredTexts bounds the paths taken from the manifests of one plugin.
const maxDeclaredTexts = 256

// agentFiles lists the Markdown files of the agents and commands of the plugin: those of agents/
// and commands/, and those the manifests name, without the SKILL.md files listed as skills. They
// are taken from all of the plugin's files, since a skill at its root holds those folders too. A
// file that was not read is listed too: it is an order for the agent all the same.
func agentFiles(whole *model.Bundle, skillFiles []string, made []pluginMade) []string {
	places := slices.Clone(agentTextKeys)
	for _, m := range made {
		places = append(places, declaredTexts(m.manifest)...)
	}
	var out []string
	add := func(p string) {
		if !strings.EqualFold(path.Ext(p), ".md") || slices.Contains(skillFiles, p) {
			return
		}
		for _, place := range places {
			if p == place || strings.HasPrefix(p, strings.TrimSuffix(place, "/")+"/") {
				out = append(out, p)
				return
			}
		}
	}
	for _, f := range whole.Files {
		add(f.Path)
	}
	for _, u := range whole.Unread {
		add(u.Path)
	}
	slices.Sort(out)
	return slices.Compact(out)
}

// declaredTexts are the files and folders a manifest names as agents or commands, relative to
// the plugin root: a path, a list of paths, or a map whose entries are a path or carry one in
// "source".
func declaredTexts(manifest *formats.Node) []string {
	var out []string
	add := func(n *formats.Node) {
		s, ok := n.Str()
		if !ok || len(out) >= maxDeclaredTexts {
			return
		}
		if rel, ok := clients.LooseRel(strings.TrimSpace(s)); ok && rel != "" {
			out = append(out, rel)
		}
	}
	for _, key := range agentTextKeys {
		n := manifest.Get(key)
		if n == nil {
			continue
		}
		items := []*formats.Node{n}
		if n.Kind == formats.Array {
			items = n.Items
		}
		for _, item := range items {
			if item.Kind != formats.Object {
				add(item)
				continue
			}
			item.Each(func(_ string, v *formats.Node) {
				add(v)
				add(v.Get("source"))
			})
		}
	}
	return out
}
