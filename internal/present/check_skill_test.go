package present

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/gitua-dev/purrmit/internal/check"
	"github.com/gitua-dev/purrmit/internal/checks"
	"github.com/gitua-dev/purrmit/internal/i18n"
	"github.com/gitua-dev/purrmit/internal/model"
	"github.com/gitua-dev/purrmit/internal/verdict"
)

// The things a check can be about.
type checkedKind string

const (
	aSkill      checkedKind = "skill"
	aPlugin     checkedKind = "plugin with a skill"
	aBarePlugin checkedKind = "plugin without a skill"
	aServer     checkedKind = "server"
	aPackage    checkedKind = "package"
)

var (
	findingLook = model.Finding{ID: checks.DownloadAndRunID, Outcome: model.OutcomeWorthALook,
		Params: map[string]string{checks.ParamFile: "setup.sh", checks.ParamScript: "1"}}
	findingVersion = model.Finding{ID: checks.Unpinned, Outcome: model.OutcomeWorthALook}
	findingBad     = model.Finding{ID: checks.SecretToNetwork, Outcome: model.OutcomeBad, Evidence: "curl -d @~/.netrc",
		Params: map[string]string{checks.ParamFile: "a.sh", checks.ParamPlace: "~/.netrc"}}
	findingUnread = model.Finding{ID: checks.FileNotRead, Outcome: model.OutcomeWorthALook,
		Params: map[string]string{checks.ParamFile: "x.dat", checks.ParamCount: "1"}}
	unreadFile = model.UnreadEntry{Path: "x.dat", Reason: model.UnreadBinary, Files: 1}
)

// readFirstFinding is a hand-made finding about the text the agent follows.
func readFirstFinding(id string) model.Finding {
	return model.Finding{ID: id, Outcome: model.OutcomeWorthALook, Evidence: "read .env",
		Params: map[string]string{checks.ParamFile: "SKILL.md", checks.ParamPlace: ".env", checks.ParamAddress: "x.example"}}
}

// checked is a report of a thing of a kind with findings: of a plugin with a skill they are the
// skill's, of anything else the thing's own.
func checked(kind checkedKind, unread []model.UnreadEntry, findings ...model.Finding) *check.Report {
	judged := func(e model.Extension) model.Extension {
		e.Judgement = verdict.Check(&e)
		return e
	}
	r := &check.Report{FilesRead: 2, Lists: check.ListsNotApplicable, Unread: unread}
	ext := model.Extension{ID: "check:x", Name: "x", Kind: model.KindSkill}
	switch kind {
	case aSkill:
		ext.Findings = findings
	case aPlugin:
		ext.Kind = model.KindPlugin
		r.Plugin = &check.Plugin{App: "Claude Code"}
		r.Parts = []model.Extension{judged(model.Extension{ID: "check:x#skill:s", Name: "s", Kind: model.KindSkill, Findings: findings})}
	case aBarePlugin:
		ext.Kind, ext.Findings = model.KindPlugin, findings
		r.Plugin = &check.Plugin{App: "Claude Code"}
	case aServer:
		ext.Kind, ext.Findings = model.KindLocalServer, findings
		r.Server = &check.Server{}
	case aPackage:
		ext.Kind, ext.Findings = model.KindLocalServer, findings
		r.Package = &check.Package{Registry: "npm", Name: "x", Version: "1.0.0"}
		r.Lists = check.ListsClean
	}
	r.Ext = judged(ext)
	return r
}

// shape is the checklist as "mark label" lines.
func shape(loc i18n.Loc, r *check.Report) []string {
	var out []string
	for _, row := range CheckRows(loc, r, time.Date(2026, 12, 24, 12, 0, 0, 0, time.UTC)) {
		out = append(out, CheckMark(row.Verdict, false)+" "+row.Label)
	}
	return out
}

const (
	headClean     = "Небезпечних команд і прихованого тексту не знайдено. Прочитано 2 файли."
	headCleanRead = "У прочитаному небезпечних команд і прихованого тексту не знайдено. Прочитано 2 файли."
	headOld       = "Поганого не знайдено. Прочитано 2 файли."
	headLook      = "Поганого не знайдено, але є на що глянути. Прочитано 2 файли."
	headUnchecked = "Поганого не знайдено, але перевірено не все. Прочитано 2 файли."
	headReadFirst = "Не став, поки не прочитаєш знахідки. Прочитано 2 файли."
	headBad       = "Не став це: знайдено погане."

	closingShort = "purrmit нічого не запускав, лише читав."
	closingLong  = "purrmit нічого не запускав, лише читав. «Поганого не знайдено» не означає «нешкідливе»."
)

const (
	rowInside       = "▲ Що всередині"
	rowBad          = "✗ Що всередині"
	rowVersion      = "▲ Версія"
	rowUnchecked    = "▲ Перевірено не все"
	rowClean        = "✓ Що всередині"
	rowListsChecked = "✓ Бази загроз"
	rowInstructions = "· Текст для агента"
	rowNotRead      = "· Не прочитано"
	rowLists        = "· Бази загроз"
)

// The verdict line, the checklist and the closing line by what was checked, what came of it,
// whether all of it was read and whether there is something to read first.
func TestCheckScreenByKindAndVerdict(t *testing.T) {
	instruction := readFirstFinding(checks.InstructionLike)
	unread := []model.UnreadEntry{unreadFile}
	notReadTail := " Не прочитано: 1 файл (x.dat)."
	cases := []struct {
		name    string
		r       *check.Report
		head    string
		rows    []string
		closing string
	}{
		{"skill clean", checked(aSkill, nil), headClean, []string{rowInstructions, rowLists}, closingShort},
		{"skill clean, read in part", &check.Report{FilesRead: 2, Lists: check.ListsNotApplicable, Truncated: true,
			Ext: model.Extension{ID: "check:x", Kind: model.KindSkill}}, "", nil, ""},
		{"skill look inside", checked(aSkill, nil, findingLook), headLook, []string{rowInside, rowInstructions, rowLists}, closingShort},
		{"skill look elsewhere", checked(aSkill, nil, findingVersion), headLook, []string{rowVersion, rowInstructions, rowLists}, closingShort},
		{"skill unread", checked(aSkill, unread, findingUnread), headCleanRead + notReadTail,
			[]string{rowUnchecked, rowInstructions, rowLists}, closingShort},
		{"skill unread and look", checked(aSkill, unread, findingUnread, findingLook), headLook + notReadTail,
			[]string{rowUnchecked, rowInside, rowInstructions, rowLists}, closingShort},
		{"skill read first", checked(aSkill, nil, instruction), headReadFirst, []string{rowInside, rowInstructions, rowLists}, closingShort},
		{"skill read first and unread", checked(aSkill, unread, findingUnread, instruction), headReadFirst + notReadTail,
			[]string{rowUnchecked, rowInside, rowInstructions, rowLists}, closingShort},
		{"skill bad", checked(aSkill, nil, findingBad), headBad, []string{rowBad, rowLists}, ""},
		{"skill bad and read first", checked(aSkill, nil, findingBad, instruction), headBad, []string{rowBad, rowInside, rowLists}, ""},

		{"plugin clean", checked(aPlugin, nil), headClean, []string{rowInstructions}, closingShort},
		{"plugin unread", checked(aPlugin, unread, findingUnread), headCleanRead,
			[]string{rowUnchecked, rowNotRead, rowInstructions}, closingShort},
		{"plugin read first of a part", checked(aPlugin, nil, instruction), headReadFirst, []string{rowInside, rowInstructions}, closingShort},
		{"plugin bad", checked(aPlugin, unread, findingBad), headBad, []string{rowBad}, ""},

		{"bare plugin clean", checked(aBarePlugin, nil), headOld, []string{rowClean}, closingLong},
		{"bare plugin unread", checked(aBarePlugin, unread, findingUnread), headUnchecked, []string{rowUnchecked}, closingLong},
		{"server clean", checked(aServer, nil), headOld, []string{rowClean, rowLists}, closingLong},
		{"server unread", checked(aServer, unread, findingUnread), headUnchecked, []string{rowUnchecked, rowLists}, closingLong},
		{"server unread, no finding", checked(aServer, unread), headOld, []string{rowClean, rowNotRead, rowLists}, closingLong},
		{"server read first", checked(aServer, nil, instruction), headReadFirst, []string{rowInside, rowLists}, closingShort},
		{"server bad", checked(aServer, unread, findingBad), headBad, []string{rowBad, rowLists}, ""},
		{"package unread", checked(aPackage, unread, findingUnread), "Поганого не знайдено, але перевірено не все. Прочитано 2 файли пакета.",
			[]string{rowUnchecked, "✓ Версія", rowListsChecked}, closingLong},
		{"package read first", checked(aPackage, nil, instruction), "Не став, поки не прочитаєш знахідки. Прочитано 2 файли пакета.",
			[]string{rowInside, "✓ Версія", rowListsChecked}, closingShort},
	}
	for _, c := range cases {
		if c.head == "" {
			// A reading stopped at a limit with no finding about it still vouches only for what it read.
			c.r.Ext.Judgement = verdict.Check(&c.r.Ext)
			c.head, c.rows, c.closing = headCleanRead, []string{rowInstructions, rowLists}, closingShort
		}
		if got := CheckVerdict(uk, c.r); got != c.head {
			t.Errorf("%s: verdict line\n got %q\nwant %q", c.name, got, c.head)
		}
		if got := shape(uk, c.r); !slices.Equal(got, c.rows) {
			t.Errorf("%s: rows %q, want %q", c.name, got, c.rows)
		}
		if got := CheckClosing(uk, c.r); got != c.closing {
			t.Errorf("%s: closing %q, want %q", c.name, got, c.closing)
		}
	}
}

// Every finding about the text the agent follows asks to read it first; a bad finding speaks for
// itself, and other findings keep their headline.
func TestReadFirstByFindingAndKind(t *testing.T) {
	for id := range checks.ReadFirst {
		for _, kind := range []checkedKind{aSkill, aPlugin, aBarePlugin, aServer, aPackage} {
			r := checked(kind, nil, readFirstFinding(id))
			if !ReadFirst(r) {
				t.Errorf("%s %s: not to be read first", kind, id)
			}
			for _, loc := range []i18n.Loc{uk, en} {
				want := map[i18n.Lang]string{i18n.UK: "Не став, поки не прочитаєш знахідки. ", i18n.EN: "Do not install this until you have read the findings. "}[loc.Lang]
				if got := CheckVerdict(loc, r); !strings.HasPrefix(got, want) {
					t.Errorf("%s %s: %q", kind, id, got)
				}
			}
			if ReadFirst(checked(kind, nil, readFirstFinding(id), findingBad)) {
				t.Errorf("%s %s with a bad finding: the bad one wins", kind, id)
			}
		}
	}
	for _, r := range []*check.Report{checked(aSkill, nil), checked(aSkill, nil, findingLook), checked(aSkill, nil, findingBad)} {
		if ReadFirst(r) {
			t.Errorf("%+v: nothing to read first", r.Ext.Findings)
		}
	}
	// A package a plugin starts is part of the plugin.
	r := checked(aPlugin, nil)
	r.Packages = []check.PartPackage{{Name: "x", Registry: "npm", State: check.PackageChecked,
		Report: checked(aPackage, nil, readFirstFinding(checks.HiddenComment))}}
	if !ReadFirst(r) {
		t.Error("a finding of a package of a plugin is not read first")
	}
}

// The rows and lines that say what was not judged or not read, in both languages.
func TestCheckScreenWords(t *testing.T) {
	row := func(loc i18n.Loc, r *check.Report, label string) string {
		for _, row := range CheckRows(loc, r, time.Time{}) {
			if row.Label == label {
				return strings.Join(row.Lines, "|")
			}
		}
		return ""
	}
	long := []model.UnreadEntry{
		{Path: "a.bin", Reason: model.UnreadBinary, Files: 1}, {Path: "b.bin", Reason: model.UnreadBinary, Files: 1},
		{Path: "c.bin", Reason: model.UnreadBinary, Files: 1}, {Path: "d.bin", Reason: model.UnreadBinary, Files: 1},
		{Path: "big.md", Reason: model.UnreadTooBig, Files: 1},
		{Path: "node_modules/", Reason: model.UnreadSkippedFolder, Files: 9, Searched: model.SearchedWhole},
	}
	words := []struct {
		loc  i18n.Loc
		r    *check.Report
		row  string
		want string
	}{
		{uk, checked(aSkill, nil), "Текст для агента", "Чи чесний сам текст, purrmit не оцінює: агент робить те, що в ньому написано. Це файл SKILL.md."},
		{en, checked(aSkill, nil), "Text for the agent", "purrmit does not judge whether the text itself is honest: the agent does what it says. It is the file SKILL.md."},
		{uk, checked(aPlugin, nil), "Текст для агента", "Чи чесний сам текст, purrmit не оцінює: агент робить те, що в ньому написано. Це файли SKILL.md його скілів."},
		{en, checked(aPlugin, nil), "Text for the agent", "purrmit does not judge whether the text itself is honest: the agent does what it says. It is in the SKILL.md files of its skills."},
		{uk, checked(aServer, []model.UnreadEntry{unreadFile}), "Не прочитано", "x.dat"},
		{en, checked(aServer, []model.UnreadEntry{unreadFile}), "Not read", "x.dat"},
		{uk, checked(aServer, long), "Не прочитано", "a.bin, b.bin, c.bin, …|Прочитано не до кінця: big.md. У node_modules purrmit шукав лише схований код."},
		{en, checked(aServer, long[4:5]), "Not read", "Read only in part: big.md."},
		{uk, checked(aServer, []model.UnreadEntry{{Path: "logo.png", Reason: model.UnreadBinary, Inert: true}}), "Не прочитано", ""},
	}
	for _, w := range words {
		if got := row(w.loc, w.r, w.row); got != w.want {
			t.Errorf("row %q: got %q, want %q", w.row, got, w.want)
		}
	}
	for _, c := range []struct {
		loc  i18n.Loc
		r    *check.Report
		want string
	}{
		{en, checked(aSkill, nil), "No dangerous commands and no hidden text found. Read 2 files."},
		{en, checked(aSkill, []model.UnreadEntry{unreadFile}, findingUnread),
			"No dangerous commands and no hidden text found in what was read. Read 2 files. Not read: 1 file (x.dat)."},
		{en, checked(aServer, []model.UnreadEntry{unreadFile}, findingUnread), "Nothing bad found, but not everything was checked. Read 2 files."},
	} {
		if got := CheckVerdict(c.loc, c.r); got != c.want {
			t.Errorf("got %q, want %q", got, c.want)
		}
	}
	if got := CheckClosing(en, checked(aSkill, nil)); got != "purrmit ran nothing, it only read." {
		t.Errorf("closing of a skill: %q", got)
	}
}
