package present

import (
	"strings"

	"github.com/gitua-dev/purrmit/internal/checks"
	"github.com/gitua-dev/purrmit/internal/i18n"
	"github.com/gitua-dev/purrmit/internal/model"
)

// notReadNames is how many names the line of what was not read shows.
const notReadNames = 3

// maxNotReadName bounds one name on that line.
const maxNotReadName = 60

// NotRead is the one line that says what was not read of a checked or installed thing: how many
// files and up to three names ("Не прочитав: 2 файли (venv/, setup.bin)."), programs first. ""
// when everything was read. A hidden character of a name is spelled out, never printed.
func NotRead(loc i18n.Loc, unread []model.UnreadEntry) string {
	if len(unread) == 0 {
		return ""
	}
	n, more := (&model.Bundle{Unread: unread}).UnreadFiles()
	// Programs first: they are what the line is about.
	ordered := make([]model.UnreadEntry, 0, len(unread))
	for _, u := range unread {
		if u.Program {
			ordered = append(ordered, u)
		}
	}
	for _, u := range unread {
		if !u.Program {
			ordered = append(ordered, u)
		}
	}
	var names []string
	for _, u := range ordered[:min(len(ordered), notReadNames)] {
		names = append(names, Truncate(checks.SpelledName(u.Path), maxNotReadName))
	}
	list := strings.Join(names, ", ")
	if len(ordered) > notReadNames {
		list = loc.T(i18n.NotReadNamesMore, i18n.Args{"names": list})
	}
	msg := i18n.NotRead
	if more {
		msg = i18n.NotReadMore
	}
	return loc.N(msg, n, i18n.Args{"names": list})
}

// skillUnreadWhat is what a skill whose files were not all read holds, in the words of a row:
// never "лише текст". "" when everything was read.
func skillUnreadWhat(loc i18n.Loc, b *model.Bundle, scripts int) string {
	if b == nil || len(b.Unread) == 0 {
		return ""
	}
	if scripts > 0 {
		return loc.T(i18n.RowSkillNotAllRead, i18n.Args{"text": loc.N(i18n.RowSkillScripts, scripts)})
	}
	n, more := b.UnreadFiles()
	if more {
		return loc.T(i18n.RowSkillUnreadMore)
	}
	return loc.N(i18n.RowSkillUnread, n)
}
