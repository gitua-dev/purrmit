package tui

import (
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/gitua-dev/purrmit/internal/i18n"
	"github.com/gitua-dev/purrmit/internal/sanitize"
)

// The folder field of an install: «Дозволити тільки одну папку» and «Вибрати папку» open
// it. It edits as the field of narrowing does (narrow.go: typing, paste, ← →, "~"); Enter asks
// Installer.Folder, which checks the folder with the rules of narrowing. A folder that is not there
// keeps the field open with narrowing's line; a folder that is goes on to step 2, kept as Folder
// returned it. Esc goes back to step 1.

type folderField struct {
	n     nav
	check *checkScreen
	field field
	note  Words
}

func newFolderField(m *Model, s *checkScreen) screen {
	f := &folderField{check: s, n: nav{cursor: -1}}
	if s.flow.folder != "" {
		// Back from step 2: the field opens with the folder given then.
		f.field.insert(m.tilde(s.flow.folder))
	}
	return f
}

func (f *folderField) nav() *nav { return &f.n }

func (f *folderField) crumb(m *Model) string { return m.loc.T(i18n.InstallFolderCrumb) }

func (f *folderField) activate(*Model, int) tea.Cmd { return nil }

func (f *folderField) paste(_ *Model, text string) {
	f.field.insert(text)
	f.note = nil
}

func (f *folderField) key(m *Model, k tea.KeyPressMsg) (bool, tea.Cmd) {
	if m.writing() {
		return true, nil
	}
	switch k.String() {
	case "enter":
		return true, f.submit(m)
	case "esc":
		m.pop()
		return true, nil
	case "space":
		f.field.typeText(" ")
		f.note = nil
		return true, nil
	case "up", "down", "tab", "shift+tab", "pgup", "pgdown":
		return false, nil
	}
	if f.field.move(k) {
		return true, nil
	}
	if f.field.edit(k) {
		f.note = nil
		return true, nil
	}
	// Digits, q and the rest are text here: Esc is the way out.
	return printable(k), nil
}

// submit checks the folder in the field and goes on to step 2 with it.
func (f *folderField) submit(m *Model) tea.Cmd {
	text := strings.TrimSpace(f.field.text)
	if text == "" {
		f.note = Text(i18n.NarrowEmpty)
		return nil
	}
	folder, err := m.in.Write.Install.Folder(text)
	if err != nil {
		fail, path := failOf(err)
		if fail == FailNoFolder {
			if path == "" {
				path = text
			}
			f.note = Text(i18n.NarrowNoFolder, i18n.Args{"folder": sanitize.Line(path)})
			return nil
		}
		f.note = joinWords(writeFailLines(fail, path, err))
		return nil
	}
	s := f.check
	s.flow.folder, s.flow.home = folder, false
	return m.installWhere(s)
}

func (f *folderField) render(m *Model) page {
	loc, th := m.loc, m.th
	tw := min(m.contentWidth(), textWidthMax)
	s := f.check
	pg := page{keepEnter: true, right: m.headerStep(s.report.Address, i18n.InstallStep1),
		keys: []hint{{keyEnter, i18n.KeyGoOn}, {keyEsc, i18n.KeyBack}}}
	name := sanitize.Line(s.flow.offer.Name)
	pg.add(wrap(th.paint(stBold, loc.T(i18n.InstallFolderAsk, i18n.Args{"name": name})), tw)...)
	pg.add("")
	fw := min(m.contentWidth()-2, fieldWidth)
	line := f.field.render(th, loc.T(i18n.NarrowHint), fw-4)
	for i, l := range th.box([]string{line}, fw, stFrame) {
		prefix := "  "
		if i == 1 {
			prefix = th.markerPainted() + " "
		}
		pg.add(prefix + l)
	}
	switch {
	case m.writing():
		// The computer is scanned again before step 2 opens.
		pg.add(dimLines(th, wrap(m.waitLine(nil), tw))...)
	case f.note != nil:
		pg.add(wrap(th.paint(stLook, f.note(loc)), tw)...)
	}
	return pg
}
