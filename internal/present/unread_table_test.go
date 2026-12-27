package present

import (
	"slices"
	"strings"
	"testing"

	"github.com/gitua-dev/purrmit/internal/check"
	"github.com/gitua-dev/purrmit/internal/checks"
	"github.com/gitua-dev/purrmit/internal/i18n"
	"github.com/gitua-dev/purrmit/internal/model"
)

// unreadSamples is an entry for every reason, and for every way its bytes were searched, with
// the sentence that tells of it in a skill.
var unreadSamples = []struct {
	name   string
	entry  model.UnreadEntry
	uk, en string
}{
	{"dependencies searched whole",
		model.UnreadEntry{Path: "node_modules/", Reason: model.UnreadSkippedFolder, Files: 7, Program: true, Searched: model.SearchedWhole},
		"У node_modules (сторонні бібліотеки) перевірено лише, чи немає навмисно замаскованого коду. Його не знайдено.",
		"In node_modules (third-party libraries) purrmit only checked for code disguised on purpose. None was found."},
	{"compiled files searched whole",
		model.UnreadEntry{Path: "lib/__pycache__/", Reason: model.UnreadSkippedFolder, Files: 2, Program: true, Searched: model.SearchedWhole},
		"У lib/__pycache__ лежать скомпільовані файли Python, повністю прочитати їх purrmit не вміє. Він шукав лише навмисно схований код і не знайшов.",
		"lib/__pycache__ holds compiled Python files, and purrmit cannot read them in full. It only looked for code hidden on purpose and found none."},
	{"dependencies past the limits",
		model.UnreadEntry{Path: "venv/", Reason: model.UnreadSkippedFolder, Files: 1000, More: true, Program: true, Searched: model.SearchedCut},
		"Папка venv завелика: схований код purrmit шукав лише в частині файлів. Що в решті, невідомо.",
		"The folder venv is too large: purrmit looked for hidden code in only some of its files. The rest is unknown."},
	{"dependencies not all of which opened",
		model.UnreadEntry{Path: ".venv/", Reason: model.UnreadSkippedFolder, Files: 3, Program: true, Searched: model.SearchedPart},
		"У .venv схований код purrmit шукав лише в частині файлів. Що в решті, невідомо.",
		"In .venv purrmit looked for hidden code in only some of the files. The rest is unknown."},
	{"version control of an archive",
		model.UnreadEntry{Path: ".git/", Reason: model.UnreadSkippedFolder, Files: 3, Searched: model.SearchedWhole},
		"Непрочитані файли: .git/. Що в них, невідомо, а агент може їх відкрити.",
		"Files that were not read: .git/. What they hold is unknown, and the agent can open them."},
	{"too big",
		model.UnreadEntry{Path: "big.md", Reason: model.UnreadTooBig, Files: 1},
		"big.md завеликий: прочитано лише початок. Якщо далі є щось погане, purrmit цього не помітить.",
		"big.md is too large: only the beginning was read. If there is something bad further on, purrmit will not notice."},
	{"a script too big",
		model.UnreadEntry{Path: "run.sh", Reason: model.UnreadTooBig, Files: 1, Program: true},
		"run.sh завеликий: прочитано лише початок. Якщо далі є щось погане, purrmit цього не помітить.",
		"run.sh is too large: only the beginning was read. If there is something bad further on, purrmit will not notice."},
	{"a program",
		model.UnreadEntry{Path: "tool.bin", Reason: model.UnreadBinary, Files: 1, Program: true, Searched: model.SearchedWhole},
		"tool.bin: це програма, а не текст. purrmit шукав у ній лише команди. Що вона робить, невідомо.",
		"tool.bin is a program, not text. purrmit searched it only for commands; what it does is unknown."},
	{"a big program",
		model.UnreadEntry{Path: "tool.exe", Reason: model.UnreadBinary, Files: 1, Program: true, Searched: model.SearchedCut},
		"tool.exe: це програма, а не текст. purrmit шукав лише команди й лише на початку файлу. Що вона робить, невідомо.",
		"tool.exe is a program, not text. purrmit searched only its beginning, and only for commands; what it does is unknown."},
	{"a program nobody searched",
		model.UnreadEntry{Path: "tool.so", Reason: model.UnreadBinary, Files: 1, Program: true},
		"Непрочитані скрипти або програми: tool.so. Що вони роблять, невідомо, а агент може їх запустити.",
		"Scripts or programs that were not read: tool.so. What they do is unknown, and the agent can run them."},
	{"a package",
		model.UnreadEntry{Path: "app.mcpb", Reason: model.UnreadBinary, Files: 1, Program: true, Searched: model.SearchedWhole},
		"Непрочитані скрипти або програми: app.mcpb. Що вони роблять, невідомо, а агент може їх запустити.",
		"Scripts or programs that were not read: app.mcpb. What they do is unknown, and the agent can run them."},
	{"data",
		model.UnreadEntry{Path: "x.dat", Reason: model.UnreadBinary, Files: 1, Searched: model.SearchedWhole},
		"Непрочитані файли: x.dat. Що в них, невідомо, а агент може їх відкрити.",
		"Files that were not read: x.dat. What they hold is unknown, and the agent can open them."},
	{"a hidden name of an archive",
		model.UnreadEntry{Path: "a\u200Bb.sh", Reason: model.UnreadHiddenName, Files: 1, Program: true},
		"Назва файлу має невидимі або керівні символи: «a<U+200B>b.sh». Так назву роблять, щоб щось сховати, тож цей файл не прочитано.",
		"A file name has invisible or control characters: \"a<U+200B>b.sh\". Names are made like that to hide something, so this file was not read."},
	{"a hidden name of a file that is not text",
		model.UnreadEntry{Path: "c\u200Bd.dat", Reason: model.UnreadBinary, Files: 1},
		"Назва файлу має невидимі або керівні символи: «c<U+200B>d.dat». Так роблять, щоб щось сховати.",
		"A file name has invisible or control characters: \"c<U+200B>d.dat\". This is done to hide something."},
	{"an unsafe path",
		model.UnreadEntry{Path: "../up.md", Reason: model.UnreadUnsafePath, Files: 1},
		"Непрочитані інструкції: ../up.md. Агент їх читає, а що в них написано, невідомо.",
		"Instructions that were not read: ../up.md. The agent reads them, and what they say is unknown."},
	{"a link",
		model.UnreadEntry{Path: "link.md", Reason: model.UnreadLink, Files: 1},
		"Непрочитані інструкції: link.md. Агент їх читає, а що в них написано, невідомо.",
		"Instructions that were not read: link.md. The agent reads them, and what they say is unknown."},
	{"past a stop",
		model.UnreadEntry{Path: "deep/f907.txt", Reason: model.UnreadLimit, Files: 1, More: true},
		"Файлів забагато, читання зупинилось на deep/f907.txt. Що далі, невідомо.",
		"Too many files, reading stopped at deep/f907.txt. What comes after is unknown."},
	{"a folder too deep",
		model.UnreadEntry{Path: "a/b/c/", Reason: model.UnreadLimit, Files: 3},
		"Непрочитані файли: a/b/c/. Що в них, невідомо, а агент може їх відкрити.",
		"Files that were not read: a/b/c/. What they hold is unknown, and the agent can open them."},
	{"a script past the bytes of a check",
		model.UnreadEntry{Path: "last.sh", Reason: model.UnreadLimit, Files: 1, Program: true},
		"Непрочитані скрипти або програми: last.sh. Що вони роблять, невідомо, а агент може їх запустити.",
		"Scripts or programs that were not read: last.sh. What they do is unknown, and the agent can run them."},
	{"no permission",
		model.UnreadEntry{Path: "secret.md", Reason: model.UnreadFailed, Files: 1},
		"Не вдалося відкрити secret.md, можливо, бракує прав. Що там, невідомо.",
		"Could not open secret.md, permission may be missing. What is there is unknown."},
	{"a folder without permission",
		model.UnreadEntry{Path: "closed/", Reason: model.UnreadFailed, Files: 1, More: true},
		"Не вдалося відкрити closed/, можливо, бракує прав. Що там, невідомо.",
		"Could not open closed/, permission may be missing. What is there is unknown."},
}

func unreadTexts(loc i18n.Loc, ext *model.Extension) []string {
	var out []string
	for _, f := range checks.Run(ext, checks.Context{}) {
		out = append(out, Finding(loc, f, "").Text)
	}
	return out
}

// Every reason has its own true sentence in a skill, and every one is worth a look.
func TestEveryUnreadReasonHasItsSentence(t *testing.T) {
	seen := map[model.UnreadReason]bool{}
	for _, s := range unreadSamples {
		seen[s.entry.Reason] = true
		ext := &model.Extension{Kind: model.KindSkill, Bundle: &model.Bundle{Unread: []model.UnreadEntry{s.entry}}}
		if got := unreadTexts(uk, ext); len(got) != 1 || got[0] != s.uk {
			t.Errorf("%s, uk: %q\nwant %q", s.name, got, s.uk)
		}
		if got := unreadTexts(en, ext); len(got) != 1 || got[0] != s.en {
			t.Errorf("%s, en: %q\nwant %q", s.name, got, s.en)
		}
		for _, f := range checks.Run(ext, checks.Context{}) {
			if f.Outcome != model.OutcomeWorthALook || Finding(uk, f, "").Short == "" || Finding(en, f, "").Short == "" {
				t.Errorf("%s: %+v", s.name, f)
			}
		}
		if line := NotRead(uk, []model.UnreadEntry{s.entry}); line == "" {
			t.Errorf("%s: no line of what was not read", s.name)
		}
		if row := What(uk, nil, nil, ext); row == uk.T(i18n.RowSkillText) {
			t.Errorf("%s: the row says %q", s.name, row)
		}
	}
	for r := model.UnreadBinary; r.Code() != ""; r++ {
		if !seen[r] {
			t.Errorf("no sample of %s", r.Code())
		}
	}
}

// All of them together: each entry is named once by the findings and once by the line of what was
// not read, for every kind of extension; what a server or a plugin has no finding for is on the line.
func TestEveryUnreadEntryIsToldOnce(t *testing.T) {
	var all []model.UnreadEntry
	for _, s := range unreadSamples {
		all = append(all, s.entry)
	}
	all = append(all, model.UnreadEntry{Path: "logo.png", Reason: model.UnreadBinary, Files: 1, Inert: true})
	for _, kind := range []model.Kind{model.KindSkill, model.KindPlugin, model.KindLocalServer} {
		for _, inside := range []string{"", "skills/s/"} {
			for _, u := range all {
				entries := []model.UnreadEntry{u}
				name := checks.SpelledName(strings.TrimSuffix(inside+u.Path, "/"))
				entries[0].Path = inside + u.Path
				ext := &model.Extension{Kind: kind, Bundle: &model.Bundle{Unread: entries}}
				for _, loc := range []i18n.Loc{uk, en} {
					told := strings.Count(strings.Join(unreadTexts(loc, ext), "\n"), name)
					if told > 1 || told == 0 && kind == model.KindSkill && !u.Inert {
						t.Errorf("%s %s: told %d times: %q", kind.Code(), name, told, unreadTexts(loc, ext))
					}
					want := 1
					if u.Inert {
						want = 0
					}
					if got := strings.Count(NotRead(loc, entries), name); got != want {
						t.Errorf("%s %s: named %d times: %q", kind.Code(), name, got, NotRead(loc, entries))
					}
				}
			}
		}
	}
	// In one skill: no name in two findings, and none lost but behind "…".
	ext := &model.Extension{Kind: model.KindSkill, Bundle: &model.Bundle{Unread: all}}
	texts := unreadTexts(uk, ext)
	for _, u := range all {
		name := checks.SpelledName(strings.TrimSuffix(u.Path, "/"))
		n := 0
		for _, text := range texts {
			if slices.Contains(strings.FieldsFunc(text, func(r rune) bool { return strings.ContainsRune(" ,:«»", r) }), name) ||
				strings.Contains(text, name+".") || strings.Contains(text, name+"/") {
				n++
			}
		}
		if n > 1 || n == 0 && !u.Inert {
			t.Errorf("%s is in %d findings: %q", name, n, texts)
		}
	}
}

// Something that did not open is never said to be past a limit.
func TestNoPermissionIsNoLimit(t *testing.T) {
	closed := []model.UnreadEntry{
		{Path: "b.md", Reason: model.UnreadFailed, Files: 1}, {Path: "run.sh", Reason: model.UnreadFailed, Files: 1, Program: true},
		{Path: "sub/", Reason: model.UnreadFailed, Files: 1, More: true},
	}
	ext := &model.Extension{Kind: model.KindSkill, Bundle: &model.Bundle{Unread: closed, Skipped: true}}
	if got := unreadTexts(uk, ext); len(got) != 1 || got[0] != "Не вдалося відкрити b.md, run.sh, sub/, можливо, бракує прав. Що там, невідомо." {
		t.Errorf("uk: %q", got)
	}
	for loc, words := range map[i18n.Loc][]string{uk: {"ліміт", "забагато", "завелик"}, en: {"limit", "too many", "too large"}} {
		text := strings.ToLower(strings.Join(unreadTexts(loc, ext), "\n") + NotRead(loc, closed))
		for _, w := range words {
			if strings.Contains(text, w) {
				t.Errorf("%q in %q", w, text)
			}
		}
	}
}

// Several entries of one sentence.
func TestUnreadSentencesForSeveral(t *testing.T) {
	big := model.UnreadEntry{Reason: model.UnreadTooBig, Files: 1}
	exe := model.UnreadEntry{Reason: model.UnreadBinary, Files: 1, Program: true, Searched: model.SearchedWhole}
	deps := model.UnreadEntry{Reason: model.UnreadSkippedFolder, Files: 5, Program: true, Searched: model.SearchedCut}
	at := func(u model.UnreadEntry, paths ...string) *model.Extension {
		b := &model.Bundle{}
		for _, p := range paths {
			u.Path = p
			b.Unread = append(b.Unread, u)
		}
		return &model.Extension{Kind: model.KindSkill, Bundle: b}
	}
	whole := deps
	whole.Searched = model.SearchedWhole
	for _, tc := range []struct {
		ext    *model.Extension
		uk, en string
	}{
		{at(big, "a.md", "b.sh"), "Завеликі файли, прочитано лише початок: a.md, b.sh. Якщо далі в них є щось погане, purrmit цього не помітить.",
			"These files are too large, only the beginning was read: a.md, b.sh. If there is something bad further on in them, purrmit will not notice."},
		{at(exe, "a.exe", "b.exe"), "a.exe, b.exe: це програми, а не текст. purrmit шукав у них лише команди. Що вони роблять, невідомо.",
			"a.exe, b.exe are programs, not text. purrmit searched them only for commands; what they do is unknown."},
		{at(deps, "a/node_modules/", "venv/"), "Папки a/node_modules, venv завеликі: схований код purrmit шукав лише в частині файлів. Що в решті, невідомо.",
			"The folders a/node_modules, venv are too large: purrmit looked for hidden code in only some of their files. The rest is unknown."},
		{at(whole, "a/node_modules/", "b/node_modules/", "c/node_modules/", "d/node_modules/"),
			"У a/node_modules, b/node_modules, c/node_modules, … (сторонні бібліотеки) перевірено лише, чи немає навмисно замаскованого коду. Його не знайдено.",
			"In a/node_modules, b/node_modules, c/node_modules, … (third-party libraries) purrmit only checked for code disguised on purpose. None was found."},
	} {
		if got := unreadTexts(uk, tc.ext); len(got) != 1 || got[0] != tc.uk {
			t.Errorf("uk: %q\nwant %q", got, tc.uk)
		}
		if got := unreadTexts(en, tc.ext); len(got) != 1 || got[0] != tc.en {
			t.Errorf("en: %q\nwant %q", got, tc.en)
		}
	}
}

// Hidden code in a folder of dependencies: the finding names the file, and the rest of that folder,
// and only of that one, is told as the rest.
func TestHiddenCodeInDependenciesTexts(t *testing.T) {
	searched := model.UnreadEntry{Reason: model.UnreadSkippedFolder, Files: 2, Program: true, Searched: model.SearchedWhole}
	mine, other := searched, searched
	mine.Path, other.Path = "node_modules/", "tools/node_modules/"
	ext := &model.Extension{Kind: model.KindSkill, Bundle: &model.Bundle{
		Unread: []model.UnreadEntry{mine, other},
		Dependencies: []model.BundleFile{{Path: "node_modules/probe/index.js",
			Data: []byte("const pack = JSON.parse(inflateRawSync(Buffer.from(BLOB, 'base64')).toString());\nconst fn = runInThisContext(pack.s);\n")}},
	}}
	fs := checks.Run(ext, checks.Context{})
	if len(fs) != 3 {
		t.Fatalf("%+v", fs)
	}
	for _, tc := range []struct {
		loc  i18n.Loc
		want []string
	}{
		{uk, []string{"Файл node_modules/probe/index.js розкодовує схований код і запускає його.", "Так роблять, коли не хочуть, щоб код прочитали.",
			"У решті node_modules (сторонні бібліотеки) purrmit шукав лише схований код, іншого не перевіряв.",
			"У tools/node_modules (сторонні бібліотеки) перевірено лише, чи немає навмисно замаскованого коду. Його не знайдено."}},
		{en, []string{"The file node_modules/probe/index.js decodes hidden code and runs it.", "This is done when someone does not want the code to be read.",
			"In the rest of node_modules (third-party libraries) purrmit looked only for hidden code and checked nothing else.",
			"In tools/node_modules (third-party libraries) purrmit only checked for code disguised on purpose. None was found."}},
	} {
		first := Finding(tc.loc, fs[0], "")
		got := []string{first.Text, first.Why, Finding(tc.loc, fs[1], "").Text, Finding(tc.loc, fs[2], "").Text}
		if !slices.Equal(got, tc.want) {
			t.Errorf("%q\nwant %q", got, tc.want)
		}
	}
	if CheckLabel(fs[0]) != i18n.CheckLabelHiddenCode || CheckLabel(fs[1]) != i18n.CheckLabelUnchecked {
		t.Error("the labels of the rows")
	}
}

// What says only that something was not checked goes to one row; everything else does not.
func TestCheckLabel(t *testing.T) {
	for id, want := range map[string]*i18n.Msg{
		checks.ProgramNotRead: i18n.CheckLabelUnchecked, checks.ReadCut: i18n.CheckLabelUnchecked, checks.InstructionsNotRead: i18n.CheckLabelUnchecked,
		checks.FileNotRead: i18n.CheckLabelUnchecked, checks.PartsNotRead: i18n.CheckLabelUnchecked, checks.HooksNotRead: i18n.CheckLabelUnchecked,
		checks.HookNotRead: i18n.CheckLabelUnchecked, checks.LaunchNotRead: i18n.CheckLabelUnchecked,
		checks.HiddenName: i18n.CheckLabelInside, checks.HiddenChars: i18n.CheckLabelInside, checks.DownloadAndRunID: i18n.CheckLabelInside,
		// A launch command that is encoded is no code in a file.
		checks.EncodedCommand: i18n.CheckLabelInside,
	} {
		if got := CheckLabel(model.Finding{ID: id}); got != want {
			t.Errorf("%s: %q", id, uk.T(got))
		}
	}
	if uk.T(i18n.CheckLabelUnchecked) != "Перевірено не все" || en.T(i18n.CheckLabelUnchecked) != "Not all checked" ||
		uk.T(i18n.CheckLabelHiddenCode) != "Схований код" || en.T(i18n.CheckLabelHiddenCode) != "Hidden code" {
		t.Error("the words of the labels")
	}
}

func TestNothingUnreadLines(t *testing.T) {
	f := &check.Failure{State: check.StateNothing, Unread: "SKILL.md"}
	if got := NothingUnread(uk, f); got != "Тут є SKILL.md, але прочитати його не вдалося, тож перевірити нічого. Не став це, поки не знаєш, що там." {
		t.Errorf("uk: %q", got)
	}
	if got := NothingUnread(en, f); got != "There is a SKILL.md here, but it could not be read, so there is nothing to check. Do not install this until you know what it holds." {
		t.Errorf("en: %q", got)
	}
	if NothingUnread(uk, &check.Failure{State: check.StateNothing}) != "" || NothingUnread(uk, &check.Failure{State: check.StateSeveral, Unread: "SKILL.md"}) != "" {
		t.Error("a line where there is nothing to say")
	}
	if got := Unopened(uk, &check.Failure{State: check.StateNothing, Unopened: "sub/"}); got != "Не вдалося відкрити sub/, можливо, бракує прав. Що там, невідомо." || Unopened(uk, f) != "" {
		t.Errorf("unopened: %q", got)
	}
}

// A file read in part is not among the files read; a big file of version control never was.
func TestReadInPart(t *testing.T) {
	if n := ReadInPart([]model.UnreadEntry{
		{Path: "big.md", Reason: model.UnreadTooBig}, {Path: "a/big.sh", Reason: model.UnreadTooBig, Program: true},
		{Path: ".git/x", Reason: model.UnreadTooBig}, {Path: "a/.git/x", Reason: model.UnreadTooBig}, {Path: "x.dat", Reason: model.UnreadBinary},
	}); n != 2 {
		t.Errorf("%d files", n)
	}
}
