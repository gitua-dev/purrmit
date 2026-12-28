package tui

import (
	"fmt"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"

	"github.com/gitua-dev/purrmit/internal/i18n"
	"github.com/gitua-dev/purrmit/internal/model"
)

// cellsOf is what a drawn line shows, without its styles and the mark of its background.
func cellsOf(line string) string {
	if strings.HasPrefix(line, "\x00") {
		line = line[2:]
	}
	return strings.TrimRight(ansi.Strip(line), " ")
}

// What changed in an updated thing, the state of a thing that is off and what the answer for all
// updates does are never cut: a row that has no room for them goes on below, under the name.
func TestRowsOfUpdatesAndOffAreNeverCut(t *testing.T) {
	const state, change, kind = "є погане, вимкнено через purrmit", "нова версія, змінено SKILL.md, додано EXAMPLES.md", "скіл · Claude Code"
	rows := map[string]row{
		"off":    {v: model.VerdictOK, off: true, name: "quick-notes", text: kind, dim: true, tail: state, keepTail: true},
		"update": {update: true, name: "review-kit", kind: kind, text: change},
	}
	modes := map[string]func(*Input){
		"rich":  func(in *Input) { in.Depth = DepthRich },
		"ascii": func(in *Input) { in.Color, in.ASCII = false, true },
	}
	for mode, set := range modes {
		m := itemsModel(t, i18n.UK, [2]int{130, 42}, longTexts(), shortName, set)
		for what, r := range rows {
			says := r.tail + r.kind
			if r.update {
				says = r.text
			}
			for _, width := range []int{34, 48, 58, 61, 78, 98, 130} {
				for _, selected := range []bool{false, true} {
					where := fmt.Sprintf("%s, %s, %d cells, selected %v", mode, what, width, selected)
					restore := m.column(width)
					c := m.fitColumns([]row{r})
					in := m.rowIndent(c)
					fits := m.textFits(r, c)
					lines := m.drawRowWhole(r, c, selected)
					restore()
					text := ""
					for k, l := range lines {
						l = cellsOf(l)
						if ansi.StringWidth(l) > width {
							t.Errorf("%s: wider than the list: %q", where, l)
						}
						if bar := strings.HasPrefix(l, m.th.marker()); bar != (selected && (k == 0 || m.th.rich)) {
							t.Errorf("%s: the bar on line %d: %q", where, k, l)
						}
						cells := []rune(l)
						if k > 0 && (strings.TrimSpace(string(cells[1:in])) != "" || cells[in] == ' ') {
							t.Errorf("%s: the line does not start under the name: %q", where, l)
						}
						text += string(cells[in:]) + " "
					}
					if !strings.Contains(letters(text), letters(says)) || width >= 48 && !strings.Contains(text, kind) {
						t.Errorf("%s: %q does not say %q and %q", where, lines, kind, says)
					}
					if fits != (len(lines) == 1) {
						t.Errorf("%s: %d lines, one is enough: %v", where, len(lines), fits)
					}
				}
			}
		}
		for _, width := range []int{34, 48, 61, 78, 98} {
			restore := m.column(width)
			lines := m.acceptRow(5, 17, true)
			restore()
			text := ""
			for _, l := range lines {
				l = cellsOf(l)
				if ansi.StringWidth(l) > width {
					t.Errorf("%s, %d cells: wider than the list: %q", mode, width, l)
				}
				text += strings.TrimPrefix(l, m.th.marker())
			}
			if want := m.loc.T(i18n.UpdatedAllGoodHint, i18n.Args{"n": 5}); !strings.Contains(letters(text), letters(want)) {
				t.Errorf("%s, %d cells: %q does not say %q", mode, width, lines, want)
			}
		}
	}
}

// The name of an updated thing and the apps that have it are whole at any width of the list.
func TestRowOfAnUpdateNamesTheThingWhole(t *testing.T) {
	m := itemsModel(t, i18n.UK, [2]int{120, 30}, nil, shortName, nil)
	r := row{update: true, name: "android-widget-builder-pro (папка widgets)", kind: "плагін · openai-bundled · Claude Code, Codex", text: "нова версія"}
	for _, width := range []int{48, 58, 78} {
		restore := m.column(width)
		lines := m.drawRowWhole(r, m.fitColumns([]row{r}), true)
		restore()
		text := ""
		for _, l := range lines {
			if l = cellsOf(l); ansi.StringWidth(l) > width {
				t.Errorf("%d cells: wider than the list: %q", width, l)
			}
			text += strings.TrimPrefix(l, m.th.marker())
		}
		for _, want := range []string{r.name, r.kind, r.text} {
			if !strings.Contains(letters(text), letters(want)) {
				t.Errorf("%d cells: %q is cut: %q", width, want, lines)
			}
		}
	}
}

// A row of search, of an app or of a plugin says all of it at any width: the name, the kind, the
// apps with the state, and what was found. It takes one line whenever everything fits.
func TestRowOfAThingIsNeverCut(t *testing.T) {
	names := []string{"docs", "pdf-tools", "android-widget-builder-pro (папка widgets)"}
	kinds := []string{"", "скіл", "MCP-сервер"}
	texts := []string{"", "лише текст", "є прихований текст із вказівками для агента", "папка work/shop · 2 події: агент чекає на тебе, агент закінчив"}
	tails := []string{"", "Claude Code", "Claude Code · погане, лишено", "Codex · також у Cursor, VS Code · є погане, вимкнено через purrmit"}
	modes := map[string]func(*Input){
		"rich":  func(in *Input) { in.Depth = DepthRich },
		"ascii": func(in *Input) { in.Color, in.ASCII = false, true },
	}
	for mode, set := range modes {
		m := itemsModel(t, i18n.UK, [2]int{130, 42}, nil, shortName, set)
		for _, name := range names {
			for _, kind := range kinds {
				for _, says := range texts {
					for _, tail := range tails {
						r := row{v: model.VerdictBad, name: name, kind: kind, text: says, tail: tail}
						for width := 48; width <= 130; width++ {
							selected := width%2 == 0
							where := fmt.Sprintf("%s, %d cells, %q %q %q %q", mode, width, name, kind, says, tail)
							restore := m.column(width)
							// A shorter neighbour shares the columns.
							c := m.fitColumns([]row{r, {v: model.VerdictOK, name: "a", kind: "хук"}})
							whole := m.rowFits(r, c)
							lines := m.drawExt(r, c, selected)
							in := m.rowIndent(c)
							restore()
							text := ""
							for k, l := range lines {
								l = cellsOf(l)
								if ansi.StringWidth(l) > width {
									t.Errorf("%s: wider than the list: %q", where, l)
								}
								cells := []rune(l)
								if len(cells) <= in {
									t.Errorf("%s: an empty line: %q", where, lines)
									continue
								}
								if k > 0 && (strings.TrimSpace(string(cells[1:in])) != "" || cells[in] == ' ') {
									t.Errorf("%s: a line does not start under the name: %q", where, l)
								}
								text += string(cells[in:]) + " "
							}
							for _, want := range []string{name, kind, says, tail} {
								if !strings.Contains(letters(text), letters(want)) {
									t.Errorf("%s: %q is cut: %q", where, want, lines)
								}
							}
							if says != "" && whole != (len(lines) == 1) {
								t.Errorf("%s: %d lines, everything fits on one: %v", where, len(lines), whole)
							}
						}
					}
				}
			}
		}
	}
}

// A row with nothing to say beside its kind and apps stays on one line: its apps are cut.
func TestRowOfAFineThingStaysOnOneLine(t *testing.T) {
	m := itemsModel(t, i18n.UK, [2]int{130, 42}, nil, shortName, nil)
	defer m.column(40)()
	r := row{v: model.VerdictOK, name: "docs", text: "MCP-сервер · Claude Desktop, Claude Code, VS Code, Codex", dim: true}
	if lines := m.drawRowWhole(r, m.fitColumns([]row{r}), false); len(lines) != 1 {
		t.Errorf("%d lines: %q", len(lines), lines)
	}
}
