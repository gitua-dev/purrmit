package present

import (
	"strconv"
	"strings"
	"testing"

	"github.com/gitua-dev/purrmit/internal/checks"
	"github.com/gitua-dev/purrmit/internal/model"
)

func TestNotReadLine(t *testing.T) {
	file := func(p string, program bool) model.UnreadEntry {
		return model.UnreadEntry{Path: p, Reason: model.UnreadBinary, Files: 1, Program: program}
	}
	venv := model.UnreadEntry{Path: "venv/", Reason: model.UnreadSkippedFolder, Files: 1, Program: true}
	for _, tc := range []struct {
		unread []model.UnreadEntry
		uk, en string
	}{
		{nil, "", ""},
		{[]model.UnreadEntry{venv, file("setup.bin", true)},
			"Не прочитав: 2 файли (venv/, setup.bin).", "Not read: 2 files (venv/, setup.bin)."},
		{[]model.UnreadEntry{file("logo.png", false)},
			"Не прочитав: 1 файл (logo.png).", "Not read: 1 file (logo.png)."},
		// A picture or a font that is known is not "not read".
		{[]model.UnreadEntry{{Path: "logo.png", Reason: model.UnreadBinary, Files: 1, Inert: true}}, "", ""},
		{[]model.UnreadEntry{{Path: "logo.png", Reason: model.UnreadBinary, Files: 1, Inert: true}, file("run.exe", true)},
			"Не прочитав: 1 файл (run.exe).", "Not read: 1 file (run.exe)."},
		// Each entry stands in one part of the line.
		{[]model.UnreadEntry{
			{Path: "big.md", Reason: model.UnreadTooBig, Files: 1},
			{Path: "node_modules/", Reason: model.UnreadSkippedFolder, Files: 1000, More: true, Program: true, Searched: model.SearchedWhole},
			{Path: "venv/", Reason: model.UnreadSkippedFolder, Files: 9, Program: true, Searched: model.SearchedCut},
			file("x.dat", false),
		},
			"Прочитав не до кінця: big.md. У node_modules шукав лише схований код. У venv шукав лише схований код, і то в частині файлів. Не прочитав: 1 файл (x.dat).",
			"Read only in part: big.md. In node_modules I looked only for hidden code. In venv I looked only for hidden code, and only in some of the files. Not read: 1 file (x.dat)."},
		// Nobody knows how many files a folder that did not open holds, or what comes after a stop.
		{[]model.UnreadEntry{{Path: "b.md", Reason: model.UnreadFailed, Files: 1}, {Path: "sub/", Reason: model.UnreadFailed, Files: 1, More: true}},
			"Не прочитав: b.md, sub/.", "Not read: b.md, sub/."},
		{[]model.UnreadEntry{{Path: "deep/f907.txt", Reason: model.UnreadLimit, Files: 1, More: true}, {Path: "z", Reason: model.UnreadLimit, Files: 1, More: true}},
			"Файлів забагато, зупинився на deep/f907.txt. Що далі, невідомо.", "Too many files, I stopped at deep/f907.txt. What comes after is unknown."},
		// Programs first, three names at most.
		{[]model.UnreadEntry{file("a.png", false), file("b.png", false), file("c.png", false), file("d.png", false), file("run.exe", true)},
			"Не прочитав: 5 файлів (run.exe, a.png, b.png, …).", "Not read: 5 files (run.exe, a.png, b.png, …)."},
		{[]model.UnreadEntry{{Path: "node_modules/", Reason: model.UnreadSkippedFolder, Files: 1000, More: true, Program: true}},
			"Не прочитав: понад 1000 файлів (node_modules/).", "Not read: more than 1000 files (node_modules/)."},
		{[]model.UnreadEntry{{Path: "vendor/", Reason: model.UnreadLimit, Files: 21}, file("x.so", true)},
			"Не прочитав: 22 файли (x.so, vendor/).", "Not read: 22 files (x.so, vendor/)."},
		// A hidden character is spelled out, never printed.
		{[]model.UnreadEntry{{Path: "set\u200Bup.sh", Reason: model.UnreadHiddenName, Files: 1, Program: true}},
			"Не прочитав: 1 файл (set<U+200B>up.sh).", "Not read: 1 file (set<U+200B>up.sh)."},
	} {
		if got := NotRead(uk, tc.unread); got != tc.uk {
			t.Errorf("uk: %q, want %q", got, tc.uk)
		}
		if got := NotRead(en, tc.unread); got != tc.en {
			t.Errorf("en: %q, want %q", got, tc.en)
		}
	}
}

// A skill whose files were not all read never reads as "лише текст" in a row.
func TestSkillRowWithFilesNotRead(t *testing.T) {
	skill := func(b *model.Bundle, scripts ...string) *model.Extension {
		ext := &model.Extension{Kind: model.KindSkill, Bundle: b}
		if len(scripts) > 0 {
			ext.Access[model.LineCommands] = model.AccessLine{Level: model.LevelWide, Source: model.SourceFiles,
				Detail: model.Detail{Kind: model.DetailScripts, Values: scripts}}
		}
		return ext
	}
	some := func(n int) []model.UnreadEntry {
		out := []model.UnreadEntry{{Path: "logo.png", Reason: model.UnreadBinary, Files: 1, Inert: true}}
		for i := range n {
			out = append(out, model.UnreadEntry{Path: "data" + strconv.Itoa(i), Reason: model.UnreadBinary, Files: 1})
		}
		return out
	}
	one, three, five := some(1), some(3), some(5)
	venv := []model.UnreadEntry{{Path: "venv/", Reason: model.UnreadSkippedFolder, Files: 1}}
	part := []model.UnreadEntry{{Path: "big.md", Reason: model.UnreadTooBig, Files: 1}}
	more := []model.UnreadEntry{{Path: "node_modules/", Reason: model.UnreadSkippedFolder, Files: 1000, More: true}}
	for _, tc := range []struct {
		ext    *model.Extension
		uk, en string
	}{
		{skill(&model.Bundle{}), "лише текст", "text only"},
		{skill(&model.Bundle{Unread: one}), "текст і 1 файл, якого я не прочитав", "text and 1 file I did not read"},
		{skill(&model.Bundle{Unread: three}), "текст і 3 файли, яких я не прочитав", "text and 3 files I did not read"},
		{skill(&model.Bundle{Unread: five}), "текст і 5 файлів, яких я не прочитав", "text and 5 files I did not read"},
		{skill(&model.Bundle{Unread: some(0)}), "лише текст", "text only"},
		// A folder is not a file.
		{skill(&model.Bundle{Unread: venv}), "текст і файли, яких я не прочитав", "text and files I did not read"},
		{skill(&model.Bundle{Unread: part}), "текст, прочитано не все", "text, not all read"},
		{skill(&model.Bundle{Unread: more}), "текст і файли, яких я не прочитав", "text and files I did not read"},
		{skill(&model.Bundle{Unread: one}, "a.sh", "b.sh"), "текст і 2 скрипти, прочитано не все", "text and 2 scripts, not all read"},
	} {
		if got := What(uk, nil, nil, tc.ext); got != tc.uk {
			t.Errorf("uk: %q, want %q", got, tc.uk)
		}
		if got := What(en, nil, nil, tc.ext); got != tc.en {
			t.Errorf("en: %q, want %q", got, tc.en)
		}
	}
}

// The findings of what was not read, in both languages.
func TestUnreadFindingTexts(t *testing.T) {
	f := model.Finding{ID: checks.ProgramNotRead, Params: map[string]string{checks.ParamFile: "venv/, setup.bin", checks.ParamCount: "2"}}
	if got := Finding(uk, f, "").Text; got != "Скрипти або програми, яких я не прочитав: venv/, setup.bin. Що вони роблять, невідомо, а агент може їх запустити." {
		t.Errorf("uk: %q", got)
	}
	if got := Finding(en, f, "").Short; got != "has scripts that were not read" {
		t.Errorf("en short: %q", got)
	}
	h := model.Finding{ID: checks.HiddenName, Params: map[string]string{checks.ParamName: "set<U+200B>up.sh"}}
	if got := Finding(en, h, "").Text; !strings.Contains(got, "\"set<U+200B>up.sh\"") {
		t.Errorf("en: %q", got)
	}
}
