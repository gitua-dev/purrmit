package checks

import (
	"slices"

	"github.com/gitua-dev/purrmit/internal/model"
)

// MarkSending corrects the internet line of a label by the findings: a script that sends keys or
// variables, or opens this computer to someone outside, goes online even where no address was
// found, and even where the reference of known servers says "none" (it describes another server
// than these files). An address or a wider level that is already known stays.
func MarkSending(ext *model.Extension) {
	line := &ext.Access[model.LineInternet]
	if line.Level != model.LevelUnknown && line.Level != model.LevelNone {
		return
	}
	var source model.Source
	switch {
	case hasFinding(ext, SecretToNetwork, EnvToNetwork, FileRemoteShell):
		source = model.SourceFiles
	case hasFinding(ext, LaunchRemoteShell):
		source = model.SourceConfig
	default:
		return
	}
	*line = model.AccessLine{Level: model.LevelWide, Source: source, Detail: model.Detail{Kind: model.DetailSomewhere}}
}

func hasFinding(ext *model.Extension, ids ...string) bool {
	return slices.ContainsFunc(ext.Findings, func(f model.Finding) bool { return slices.Contains(ids, f.ID) })
}
