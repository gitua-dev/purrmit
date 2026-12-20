package access

import (
	"testing"

	"github.com/gitua-dev/purrmit/internal/model"
)

// What a skill's files did not let purrmit read never reads as "none": a line that what was not
// read could change is unknown, and a program not read leaves the commands unknown unless the
// scripts read already make them wide. An image and a clone's own version control change no
// line; a file that is not text and is no image, font, sound or video is not one of them.
func TestUnreadNeverReadsAsNone(t *testing.T) {
	text := model.BundleFile{Path: "SKILL.md", Data: []byte("---\nname: x\n---\nKeep notes.\n")}
	fence := model.BundleFile{Path: "SKILL.md", Data: []byte("---\nname: x\n---\n```bash\nls\n```\n")}
	script := model.BundleFile{Path: "scripts/run.sh", Data: []byte("echo ok\n")}
	image := model.UnreadEntry{Path: "logo.png", Reason: model.UnreadBinary, Files: 1, Inert: true}
	nulText := model.UnreadEntry{Path: "tools/setup", Reason: model.UnreadBinary, Files: 1}
	instructions := model.UnreadEntry{Path: "SKILL.md", Reason: model.UnreadBinary, Files: 1}
	git := model.UnreadEntry{Path: ".git/", Reason: model.UnreadSkippedFolder, Files: 30, Inert: true}
	program := model.UnreadEntry{Path: "setup.bin", Reason: model.UnreadBinary, Files: 1, Program: true}
	venv := model.UnreadEntry{Path: "venv/", Reason: model.UnreadSkippedFolder, Files: 3, Program: true}
	tooBig := model.UnreadEntry{Path: "notes.md", Reason: model.UnreadTooBig, Files: 1}
	U, N, L, W := model.LevelUnknown, model.LevelNone, model.LevelLimited, model.LevelWide
	for _, tc := range []struct {
		name                      string
		bundle                    model.Bundle
		commands, files, internet model.Level
	}{
		{"text only", model.Bundle{Files: []model.BundleFile{text}}, N, N, N},
		{"an image", model.Bundle{Files: []model.BundleFile{text}, Skipped: true, Unread: []model.UnreadEntry{image}}, N, N, N},
		{"a binary program", model.Bundle{Files: []model.BundleFile{text}, Skipped: true, Unread: []model.UnreadEntry{program}}, U, U, U},
		{"a folder of dependencies", model.Bundle{Files: []model.BundleFile{text}, Skipped: true, Unread: []model.UnreadEntry{venv}}, U, U, U},
		{"a text file read in part", model.Bundle{Files: []model.BundleFile{text}, Truncated: true, Unread: []model.UnreadEntry{tooBig}}, U, U, U},
		{"cut short", model.Bundle{Files: []model.BundleFile{text}, Truncated: true}, U, U, U},
		{"shell blocks and a program not read", model.Bundle{Files: []model.BundleFile{fence}, Unread: []model.UnreadEntry{program}}, U, U, U},
		{"shell blocks and an image", model.Bundle{Files: []model.BundleFile{fence}, Unread: []model.UnreadEntry{image}}, L, N, N},
		{"a file with a NUL byte", model.Bundle{Files: []model.BundleFile{text}, Skipped: true, Unread: []model.UnreadEntry{nulText}}, U, U, U},
		{"instructions with a NUL byte", model.Bundle{Skipped: true, Unread: []model.UnreadEntry{instructions}}, U, U, U},
		{"a clone's version control", model.Bundle{Files: []model.BundleFile{text}, Unread: []model.UnreadEntry{git}}, N, N, N},
		{"a script read and a program not read", model.Bundle{Files: []model.BundleFile{text, script}, Unread: []model.UnreadEntry{program}}, W, L, U},
	} {
		a := derive(&model.Extension{Kind: model.KindSkill, Bundle: &tc.bundle})
		if a[model.LineCommands].Level != tc.commands || a[model.LineFiles].Level != tc.files || a[model.LineInternet].Level != tc.internet {
			t.Errorf("%s: commands %v, files %v, internet %v; want %v %v %v", tc.name,
				a[model.LineCommands].Level, a[model.LineFiles].Level, a[model.LineInternet].Level, tc.commands, tc.files, tc.internet)
		}
		// Files never speak for accounts or keys.
		if a[model.LineAccounts].Level != N || a[model.LineSecrets].Level != N {
			t.Errorf("%s: accounts %v, secrets %v", tc.name, a[model.LineAccounts].Level, a[model.LineSecrets].Level)
		}
		if !a.Valid() {
			t.Errorf("%s: %+v", tc.name, a)
		}
	}
}
