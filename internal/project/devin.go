package project

import (
	"path"
	"strings"
)

// Devin's folder of a project (docs.devin.ai/cli/extensibility/hooks/overview: hooks in
// .devin/hooks.v1.json and config.json; read 2026-12-26) is not read. Its texts and
// .devin/wiki.json, which only says how the vendor's service writes documentation of a repository
// (docs.devin.ai/work-with-devin/deepwiki, the same day), start nothing.
const devinDir = ".devin"

func (p *Project) devin() {
	var texts []string
	for _, f := range p.files(Devin, devinDir) {
		if strings.EqualFold(f.Path, devinDir+"/wiki.json") || strings.EqualFold(path.Ext(f.Path), ".md") {
			texts = append(texts, f.Path)
			continue
		}
		p.known(Devin, f.Path, true)
		return
	}
	for _, file := range texts {
		p.known(Devin, file, false)
	}
}
