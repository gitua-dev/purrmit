package checks

import (
	"strings"

	"github.com/gitua-dev/purrmit/internal/model"
)

// CommandsInView reports a byte view (textfile.ByteView) with a line the command rules find
// something in, read as a line of a script: download-and-run, or a decoded command being run.
// The readers ask it of every file that is not plain text, whatever points at the file: a file
// with such a line is never inert, and a data file of git with one is not git's.
func CommandsInView(view []byte) bool {
	found := false
	for line := range strings.SplitSeq(string(view), "\n") {
		if len(line) >= minCommandLine {
			checkCommandRules(line, true, "", func(string, model.Outcome, string, map[string]string) { found = true })
		}
		if found {
			return true
		}
	}
	return false
}
