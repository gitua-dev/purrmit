package verdict

import (
	"regexp"
	"strings"

	"github.com/gitua-dev/purrmit/internal/model"
	"github.com/gitua-dev/purrmit/internal/store"
)

// Claude Code keeps notes of its own in the folder of a plugin while it works: a file per running
// process in .in_use, named by the process number, and in .orphaned_at the time a version went out
// of use. They come and go with every session and are not files the plugin came with, so they are
// no part of what is remembered of it: counted, each session would show the plugin as updated.
// The checks read them like any file. Only a file that holds such a note and nothing else is
// one: the same path with any other content is a file of the plugin.
const (
	inUseDir     = ".in_use/"
	orphanedFile = ".orphaned_at"
)

var (
	processNumber = regexp.MustCompile(`^[0-9]{1,10}$`)
	// The start of the process is a number or a short date. Its key has an ending of its own on
	// some systems (procStart on Linux, procStartFt on Windows).
	inUseNote    = regexp.MustCompile(`^\{"pid":([0-9]{1,10})(?:,"procStart[A-Za-z]{0,8}":(?:null|[0-9.]{1,24}|"[0-9A-Za-z :.,/+-]{0,40}")){0,2}\}\s*$`)
	orphanedNote = regexp.MustCompile(`^[0-9]{1,16}\s*$`)
)

// sessionNote reports a file of a bundle that is a note of the running app.
func sessionNote(f *model.BundleFile) bool {
	if f.Path == orphanedFile {
		return orphanedNote.Match(f.Data)
	}
	number, ok := strings.CutPrefix(f.Path, inUseDir)
	if !ok || !processNumber.MatchString(number) {
		return false
	}
	note := inUseNote.FindSubmatch(f.Data)
	return note != nil && string(note[1]) == number
}

// ownFiles are the files a bundle came with: all but the notes of the running app.
func ownFiles(b *model.Bundle) []model.BundleFile {
	out := make([]model.BundleFile, 0, len(b.Files))
	for i := range b.Files {
		if !sessionNote(&b.Files[i]) {
			out = append(out, b.Files[i])
		}
	}
	return out
}

// notesEpoch is the first epoch that leaves the notes of the running app out of the files.
const notesEpoch = 23

// forgetNotes takes, on the scan that upgrades the memory, the files of a plugin as they are now
// when all of them are what the user accepted and the memory only holds some more: the notes an
// older build counted. The memory keeps digests, so a note cannot be told there from a file the
// plugin lost since; that a file is gone is then not said, once.
func forgetNotes(item *store.SeenItem, ext *model.Extension, fp map[string]string) bool {
	current, has := fp[FieldFiles]
	accepted, had := item.Accepted[FieldFiles]
	if ext.Client != "claude-code" || ext.Kind != model.KindPlugin || !has || !had || accepted == current || item.AcceptedFiles == nil {
		return false
	}
	now := FileDigests(ext.Bundle)
	for k, d := range now {
		if item.AcceptedFiles[k] != d {
			return false
		}
	}
	item.Accepted[FieldFiles], item.AcceptedFiles = current, now
	return true
}
