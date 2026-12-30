package present

import (
	"slices"
	"strings"

	"github.com/gitua-dev/purrmit/internal/check"
	"github.com/gitua-dev/purrmit/internal/checks"
	"github.com/gitua-dev/purrmit/internal/i18n"
	"github.com/gitua-dev/purrmit/internal/model"
	"github.com/gitua-dev/purrmit/internal/textfile"
)

// notReadNames is how many names the line of what was not read shows.
const notReadNames = 3

// maxNotReadName bounds one name on that line.
const maxNotReadName = 60

// NotRead is the line that says what was not read of a checked or installed thing, or not read in
// full. Each entry stands in one part of it: files whose beginning was read, folders searched only
// for hidden code, the place where a listing stopped, and what was not read at all, with how many
// files and up to three names ("Не прочитав: 2 файли (setup.bin, x.dat)."), programs first. An
// inert entry (a picture, a font) is known and is not named. "" when nothing is left to say. A
// hidden character of a name is spelled out, never printed.
func NotRead(loc i18n.Loc, unread []model.UnreadEntry) string {
	var part, searched, searchedCut, noCode, stopped, rest []model.UnreadEntry
	for _, u := range unread {
		switch {
		case !u.CouldChange():
		case u.Reason == model.UnreadTooBig:
			part = append(part, u)
		case searchedFolder(u) && u.Searched == model.SearchedWhole:
			searched = append(searched, u)
		case searchedFolder(u):
			searchedCut = append(searchedCut, u)
		case textfile.NoCodeSeen(u):
			noCode = append(noCode, u)
		case u.Stop():
			stopped = append(stopped, u)
		default:
			rest = append(rest, u)
		}
	}
	var out []string
	add := func(msg *i18n.Msg, entries []model.UnreadEntry) {
		if len(entries) > 0 {
			out = append(out, loc.T(msg, i18n.Args{"names": unreadNames(loc, entries)}))
		}
	}
	add(i18n.NotReadPart, part)
	add(i18n.NotReadSearched, searched)
	add(i18n.NotReadSearchedCut, searchedCut)
	if len(noCode) > 0 {
		out = append(out, loc.T(i18n.FindNoCode, i18n.Args{"dir": unreadNames(loc, noCode)}))
	}
	if len(rest) > 0 {
		n, more := (&model.Bundle{Unread: rest}).UnreadFiles()
		args := i18n.Args{"names": unreadNames(loc, rest)}
		switch {
		case unopenedFolder(rest):
			// How many files a folder nobody could open holds is not known.
			out = append(out, loc.T(i18n.NotReadNames, args))
		case more:
			out = append(out, loc.N(i18n.NotReadMore, n, args))
		default:
			out = append(out, loc.N(i18n.NotRead, n, args))
		}
	}
	if len(stopped) > 0 {
		// The listing stops once in each folder on the way up: the first names where it stopped.
		out = append(out, loc.T(i18n.FindStopped, i18n.Args{"file": unreadNames(loc, stopped[:1])}))
	}
	return strings.Join(out, " ")
}

// ReadInPart is how many of the files a check counts as read (check.Report.FilesRead) were read
// only in part: NotRead names them, so a count of the files read leaves them out.
func ReadInPart(unread []model.UnreadEntry) int {
	n := 0
	for _, u := range unread {
		// A big file of version control is searched, not read: it is not among the files.
		if u.Reason == model.UnreadTooBig && !strings.HasPrefix(u.Path, ".git/") && !strings.Contains(u.Path, "/.git/") {
			n++
		}
	}
	return n
}

// searchedFolder reports a folder of dependencies that was searched for hidden code.
func searchedFolder(u model.UnreadEntry) bool {
	return u.Reason == model.UnreadSkippedFolder && u.Searched != model.SearchedNone && textfile.DependencyDir(u.Path)
}

func unopenedFolder(unread []model.UnreadEntry) bool {
	for _, u := range unread {
		if u.Reason == model.UnreadFailed && strings.HasSuffix(u.Path, "/") {
			return true
		}
	}
	return false
}

// unreadNames names up to three entries, programs first: they are what the line is about. A
// folder of dependencies goes without its slash.
func unreadNames(loc i18n.Loc, unread []model.UnreadEntry) string {
	ordered := make([]model.UnreadEntry, 0, len(unread))
	for _, program := range []bool{true, false} {
		for _, u := range unread {
			if u.Program == program {
				ordered = append(ordered, u)
			}
		}
	}
	var names []string
	for _, u := range ordered[:min(len(ordered), notReadNames)] {
		p := u.Path
		if searchedFolder(u) || textfile.NoCodeSeen(u) {
			p = strings.TrimSuffix(p, "/")
		}
		names = append(names, Truncate(checks.SpelledName(p), maxNotReadName))
	}
	list := strings.Join(names, ", ")
	if len(ordered) > notReadNames {
		list = loc.T(i18n.NotReadNamesMore, i18n.Args{"names": list})
	}
	return list
}

// UnreadInstalled names the files of a skill that were not read and that an install writes with the
// rest: up to three, programs first. A picture or a font is known and is not named. "" when there
// are none.
func UnreadInstalled(b *model.Bundle) string {
	if b == nil {
		return ""
	}
	kept := map[string]bool{}
	for _, f := range b.Binary {
		kept[f.Path] = true
	}
	var unread []model.UnreadEntry
	for _, u := range b.Unread {
		if u.CouldChange() && kept[u.Path] {
			unread = append(unread, u)
		}
	}
	// The list of names reads the same in both languages.
	return unreadNames(i18n.Loc{}, unread)
}

// skillUnreadWhat is what a skill whose files were not all read holds, in the words of a row:
// never "лише текст". "" when everything that could matter was read.
func skillUnreadWhat(loc i18n.Loc, b *model.Bundle, scripts int) string {
	if !b.UnreadCouldChange() {
		return ""
	}
	if scripts > 0 {
		return loc.T(i18n.RowSkillNotAllRead, i18n.Args{"text": loc.N(i18n.RowSkillScripts, scripts)})
	}
	files, folders := 0, false
	for _, u := range b.Unread {
		switch {
		case !u.CouldChange() || u.Reason == model.UnreadTooBig:
		case u.More || strings.HasSuffix(u.Path, "/"):
			// A folder is no file, and past a stop nobody counted.
			folders = true
		default:
			files++
		}
	}
	switch {
	case folders:
		return loc.T(i18n.RowSkillUnreadMore)
	case files > 0:
		return loc.N(i18n.RowSkillUnread, files)
	}
	return loc.T(i18n.RowSkillTextInPart)
}

// unreadFinding words a finding of what was not read by what was done with its entries
// (checks.ParamHow); ok is false for one whose entries were not read at all.
func unreadFinding(loc i18n.Loc, f model.Finding, args i18n.Args) (t FindingText, ok bool) {
	one := f.Params[checks.ParamCount] == "1"
	pick := func(single, many *i18n.Msg) *i18n.Msg {
		if one {
			return single
		}
		return many
	}
	file := f.Params[checks.ParamFile]
	compiled := textfile.CompiledDir(strings.Split(file, ", ")[0])
	args["dir"] = strings.ReplaceAll(strings.TrimSuffix(file, "/"), "/, ", ", ")
	var text, short *i18n.Msg
	switch f.Params[checks.ParamHow] {
	case checks.HowNoCode:
		// The files of such a folder were not read, and nothing in them was searched.
		text, short = i18n.FindNoCode, i18n.ShortFileNotRead
	case checks.HowSearched:
		text, short = i18n.FindSearched, i18n.ShortSearched
		if compiled {
			text = i18n.FindSearchedCompiled
		}
	case checks.HowSearchedRest:
		text, short = i18n.FindSearchedRest, i18n.ShortSearched
		if compiled {
			text = i18n.FindSearchedCompiledRest
		}
	case checks.HowSearchedCut:
		text, short = pick(i18n.FindSearchedCut, i18n.FindSearchedCutMany), i18n.ShortSearched
	case checks.HowSearchedPart:
		text, short = i18n.FindSearchedPart, i18n.ShortSearched
	case checks.HowTooBig:
		text, short = pick(i18n.FindTooBig, i18n.FindTooBigMany), i18n.ShortReadCut
	case checks.HowStopped:
		text, short = i18n.FindStopped, i18n.ShortReadCut
	case checks.HowPast:
		text, short = i18n.FindFileNotRead, i18n.ShortReadCut
		if f.ID == checks.ProgramNotRead {
			text = i18n.FindProgramNotRead
		}
	case checks.HowFailed:
		text, short = i18n.FindFailed, i18n.ShortFailed
	case checks.HowProgram:
		text, short = pick(i18n.FindProgram, i18n.FindProgramMany), i18n.ShortProgram
	case checks.HowProgramCut:
		text, short = pick(i18n.FindProgramCut, i18n.FindProgramCutMany), i18n.ShortProgram
	case checks.HowNameOnly:
		text, short = i18n.FindHiddenNameOnly, i18n.ShortHiddenName
	default:
		return FindingText{}, false
	}
	return FindingText{Text: loc.T(text, args), Short: loc.T(short)}, true
}

// CheckLabel is the row a finding about the files of a thing belongs to on a check: what was not
// checked, code hidden in a file, or what is inside.
func CheckLabel(f model.Finding) *i18n.Msg {
	switch {
	case f.Params[checks.ParamStarts] != "":
		return i18n.ProjectLabelStarts
	case checks.Unchecked(f.ID):
		return i18n.CheckLabelUnchecked
	case f.ID == checks.EncodedCommand && f.Params[checks.ParamFile] != "" && f.Params[checks.ParamSelf] == "":
		return i18n.CheckLabelHiddenCode
	}
	return i18n.CheckLabelInside
}

// NothingUnread is the line of a check that found nothing to check where the file that would say
// what the place holds is there and could not be read (check.Failure.Unread). "" for any other
// failure.
func NothingUnread(loc i18n.Loc, f *check.Failure) string {
	if f.State != check.StateNothing || f.Unread == "" {
		return ""
	}
	return loc.T(i18n.CheckNothingUnread, i18n.Args{"file": f.Unread})
}

// Unopened is the line that follows the words of a folder in which nothing or several things
// were found, when a folder of it could not be opened (check.Failure.Unopened); "" when all were.
func Unopened(loc i18n.Loc, f *check.Failure) string {
	if f.Unopened == "" {
		return ""
	}
	return loc.T(i18n.FindFailed, i18n.Args{"file": f.Unopened})
}

// Unnamed are the entries that none of the findings names: what was not read is said once. A nil
// finding names nothing.
func Unnamed(unread []model.UnreadEntry, findings []*model.Finding) []model.UnreadEntry {
	named := map[string]bool{}
	stopped := false
	for _, f := range findings {
		if f == nil || !checks.Unchecked(f.ID) && f.ID != checks.HiddenName {
			continue
		}
		for _, name := range append(strings.Split(f.Params[checks.ParamFile], ", "), f.Params[checks.ParamName]) {
			named[strings.TrimSuffix(name, "/")] = true
		}
		// A listing stops once in each folder on the way up; the finding names the first.
		stopped = stopped || f.Params[checks.ParamHow] == checks.HowStopped
	}
	return slices.DeleteFunc(slices.Clone(unread), func(u model.UnreadEntry) bool {
		return stopped && u.Stop() || named[strings.TrimSuffix(checks.SpelledName(u.Path), "/")]
	})
}
