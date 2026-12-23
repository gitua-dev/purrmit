package cli

import (
	"github.com/gitua-dev/purrmit/internal/checks"
	"github.com/gitua-dev/purrmit/internal/model"
)

// listUnread is one entry that was not read, or not read in full. Path ends in "/" for a folder
// and spells out any hidden character of the name as <U+XXXX>; Files is how many files it
// stands for, More that there may be more; Program that it is (or holds) a program or script.
type listUnread struct {
	Path    string `json:"path"`
	Reason  string `json:"reason"`
	Files   int    `json:"files"`
	More    bool   `json:"more,omitempty"`
	Program bool   `json:"program,omitempty"`
}

// unreadJSON is the JSON of the unread entries, without those known to be no part of what the
// extension does (a picture, a font): the text output does not call them unread either. Nil when
// there are none.
func unreadJSON(entries []model.UnreadEntry) []listUnread {
	var out []listUnread
	for _, u := range entries {
		if !u.CouldChange() {
			continue
		}
		out = append(out, listUnread{
			Path: checks.SpelledName(u.Path), Reason: u.Reason.Code(), Files: max(u.Files, 1), More: u.More, Program: u.Program,
		})
	}
	return out
}
