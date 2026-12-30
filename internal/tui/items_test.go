package tui

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/gitua-dev/purrmit/internal/checks"
	"github.com/gitua-dev/purrmit/internal/clients"
	"github.com/gitua-dev/purrmit/internal/env/envtest"
	"github.com/gitua-dev/purrmit/internal/i18n"
	"github.com/gitua-dev/purrmit/internal/inventory"
	"github.com/gitua-dev/purrmit/internal/model"
	"github.com/gitua-dev/purrmit/internal/present"
	"github.com/gitua-dev/purrmit/internal/store"
)

// The title of a thing on Overview is never cut: what does not fit goes on to the next line, under
// the first letter of the name, and the lines of one thing are selected and clicked as one.

var itemSizes = [][2]int{{130, 42}, {120, 30}, {100, 30}, {80, 24}}

// stringsIn collects what pick returns for the package-level names of the Go files of a folder:
// the name and the first string literal of its value.
func stringsIn(t *testing.T, dir string, pick func(name string) bool) map[string]string {
	t.Helper()
	files, err := filepath.Glob(filepath.Join(dir, "*.go"))
	if err != nil || len(files) == 0 {
		t.Fatalf("no sources in %s: %v", dir, err)
	}
	out := map[string]string{}
	for _, path := range files {
		if strings.HasSuffix(path, "_test.go") {
			continue
		}
		f, err := parser.ParseFile(token.NewFileSet(), path, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		for _, d := range f.Decls {
			g, ok := d.(*ast.GenDecl)
			if !ok {
				continue
			}
			for _, s := range g.Specs {
				v, ok := s.(*ast.ValueSpec)
				if !ok {
					continue
				}
				for i, name := range v.Names {
					if i >= len(v.Values) || !pick(name.Name) {
						continue
					}
					value := v.Values[i]
					if call, ok := value.(*ast.CallExpr); ok && len(call.Args) > 0 {
						value = call.Args[0]
					}
					if lit, ok := value.(*ast.BasicLit); ok && lit.Kind == token.STRING {
						if out[name.Name], err = strconv.Unquote(lit.Value); err != nil {
							t.Fatal(err)
						}
					}
				}
			}
		}
	}
	return out
}

// everyReason is one reason per short text a thing on Overview can have: every finding ID of the
// checks with every parameter that changes its words, what is new and what changed.
func everyReason(t *testing.T) []model.Reason {
	t.Helper()
	ids := stringsIn(t, "../checks", func(name string) bool {
		return ast.IsExported(name) && !strings.HasPrefix(name, "Param") && !strings.HasPrefix(name, "How")
	})
	hows := stringsIn(t, "../checks", func(name string) bool { return strings.HasPrefix(name, "How") })
	params := []map[string]string{
		{checks.ParamName: "ANTHROPIC_CUSTOM_HEADERS"}, {checks.ParamFile: "scripts/report.sh"}, {checks.ParamFile: "a.py", checks.ParamSelf: "1"},
		{checks.ParamFile: "SKILL.md", checks.ParamWhat: checks.OrderUntold}, {checks.ParamFile: "SKILL.md", checks.ParamWhat: checks.OrderUnasked}, {checks.ParamFile: "SKILL.md", checks.ParamWhat: checks.OrderAtStart},
		{checks.ParamYanked: "1"}, {checks.ParamWhat: "root"}, {checks.ParamCount: "1"}, {checks.ParamCount: "13"},
	}
	for _, how := range hows {
		params = append(params, map[string]string{checks.ParamHow: how, checks.ParamFile: "bin/tool"})
	}
	now := envtest.FixedNow
	all := []model.Reason{
		{ID: model.ReasonNew, Verdict: model.VerdictLook, Since: now},
		{ID: model.ReasonNew, Verdict: model.VerdictLook, Since: now.AddDate(-1, 0, 0)},
		{ID: model.ReasonChanged, Verdict: model.VerdictLook, Changed: []string{"command", "events", "address", "keys", "files", "version"}},
		{ID: model.ReasonChanged, Verdict: model.VerdictLook, Changed: []string{"files"}, Files: &model.FileChange{Removed: 5}},
		{ID: model.ReasonChanged, Verdict: model.VerdictLook, Changed: []string{"files"}, Files: &model.FileChange{
			Changed: []string{"references/configuration-guide.md", "scripts/collect_environment.py", "SKILL.md", "b.md", "c.md"},
		}},
	}
	uk := i18n.Loc{Lang: i18n.UK}
	seen := map[string]bool{}
	for _, name := range sortedKeys(ids) {
		found := false
		for _, p := range params {
			for _, outcome := range []model.Outcome{model.OutcomeBad, model.OutcomeWorthALook} {
				r := model.Reason{ID: ids[name], Verdict: model.VerdictLook, Finding: &model.Finding{ID: ids[name], Outcome: outcome, Params: p}}
				if outcome == model.OutcomeBad {
					r.Verdict = model.VerdictBad
				}
				short := present.Reason(uk, r, "Claude Code", now).Short
				found = found || short != ""
				if short != "" && !seen[short] {
					seen[short] = true
					all = append(all, r)
				}
			}
		}
		if !found && name != "Epoch" {
			t.Errorf("the finding %s has no short text", name)
		}
	}
	// The short texts of the catalog are the other end of the same list: none is left out.
	for name, text := range stringsIn(t, "../i18n", func(name string) bool { return strings.HasPrefix(name, "Short") }) {
		switch name {
		case "ShortCheckedNew", "ShortSkillsCut", "ShortHooksCut", "ShortConfigBroken":
			// Not a reason: something checked before it was installed, and the problems of an app.
			continue
		}
		if !strings.Contains(text, "{") && !seen[text] {
			t.Errorf("no thing of the test has the short text %s: %q", name, text)
		}
	}
	return all
}

func sortedKeys(m map[string]string) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	return keys
}

// itemsModel is Overview of an app that has one thing per reason, named by name, and one of every
// problem with its settings.
func itemsModel(t *testing.T, lang i18n.Lang, size [2]int, reasons []model.Reason, name func(i int) string, change func(*Input)) *Model {
	t.Helper()
	app := clients.AppResult{Present: true}
	app.Spec.ID, app.Spec.Name = "claude-code", "Claude Code"
	for i, r := range reasons {
		app.Extensions = append(app.Extensions, model.Extension{
			ID: fmt.Sprintf("e%d", i), Client: "claude-code", Kind: model.KindSkill, Name: name(i), State: model.StateEnabled,
			Judgement: model.Judgement{Verdict: r.Verdict, Reasons: []model.Reason{r}},
		})
	}
	app.Problems = []clients.Problem{
		{File: "a", Line: 3}, {File: "b", Plugin: "release-notes-generator-pro", Line: 1}, {File: "c", SkillsCut: 500}, {File: "d", HooksCut: 500},
	}
	in := Input{
		Env: envtest.Home(t, "empty"), Language: string(lang), Color: true, Settings: store.Settings{Lookups: store.LookupsNo},
		Load: func(func(clients.AppResult)) inventory.Inventory {
			return inventory.Inventory{Apps: []clients.AppResult{app}}
		},
	}
	if change != nil {
		change(&in)
	}
	m := New(in)
	m.Send(tea.WindowSizeMsg{Width: size[0], Height: size[1]})
	m.LoadNow()
	return m
}

func shortName(i int) string { return fmt.Sprintf("n%02d", i) }
func longName(i int) string  { return fmt.Sprintf("%02d-android-widget-builder", i)[:24] }

// thing is an entry of Overview as its page draws it: its place among the entries, its lines
// without styles and the title they must hold.
type thing struct {
	at    int
	span  span
	lines []string
	title string
}

func things(m *Model) (page, []thing) {
	h := m.top().(*home)
	pg := m.page()
	var out []thing
	for i, e := range h.entries(m) {
		if e.kind != entItem {
			continue
		}
		r, _ := m.itemRow(e.item)
		th := thing{at: i, span: pg.items[i], title: r.text}
		for _, l := range pg.body[th.span.start:th.span.end] {
			th.lines = append(th.lines, strings.TrimRight(ansi.Strip(l), " "))
		}
		out = append(out, th)
	}
	return pg, out
}

// letters is a text without its spaces: what a break between words must keep.
func letters(s string) string { return strings.ReplaceAll(s, " ", "") }

func TestItemTitlesAreNeverCut(t *testing.T) {
	reasons := everyReason(t)
	for _, lang := range i18n.Langs {
		// Also the narrowest list beside a preview and the smallest window.
		for _, size := range append([][2]int{{112, 30}, {60, 16}}, itemSizes...) {
			for kind, name := range map[string]func(int) string{"short": shortName, "24 letters": longName} {
				m := itemsModel(t, lang, size, reasons, name, nil)
				where := fmt.Sprintf("%s %dx%d, %s name", lang, size[0], size[1], kind)
				in := 2 + m.th.markWidth() + 1
				room := m.contentWidth()
				if m.wide() {
					room, _ = m.split()
				}
				_, list := things(m)
				if len(list) != len(reasons)+4 {
					t.Fatalf("%s: %d things, want %d", where, len(list), len(reasons)+4)
				}
				wrapped := 0
				for _, th := range list {
					title := th.lines[:len(th.lines)-1]
					text := ""
					for k, l := range title {
						if ansi.StringWidth(l) > room {
							t.Errorf("%s: wider than the list: %q", where, l)
						}
						cells := []rune(l)
						if k > 0 && (strings.TrimSpace(string(cells[:in])) != "" || cells[in] == ' ') {
							t.Errorf("%s: the line does not start under the name: %q", where, l)
						}
						text += string(cells[in:])
					}
					if letters(text) != letters(th.title) || strings.Contains(text, "…") {
						t.Errorf("%s: title %q, want all of %q", where, title, th.title)
					}
					if fits := ansi.StringWidth(th.title) <= room-in; fits != (len(title) == 1) {
						t.Errorf("%s: %d lines for %q", where, len(title), title)
					}
					if len(title) > 2 && ansi.StringWidth(th.title) <= 2*(room-in)-ansi.StringWidth(longestWord(th.title)) {
						t.Errorf("%s: two lines are enough for %q", where, title)
					}
					if len(title) > 1 {
						wrapped++
					}
				}
				if wrapped == 0 && kind != "short" {
					t.Errorf("%s: no title went on to a second line", where)
				}
			}
		}
	}
}

func longestWord(s string) string {
	return slices.MaxFunc(strings.Fields(s), func(a, b string) int { return ansi.StringWidth(a) - ansi.StringWidth(b) })
}

func TestWrapWords(t *testing.T) {
	tests := []struct {
		text  string
		width int
		want  []string
	}{
		{"", 5, []string{""}},
		{"one two", 7, []string{"one two"}},
		{"one two", 6, []string{"one", "two"}},
		// Only a space is a place to break: a flag or a name with a hyphen stays whole.
		{"run npx --yes now", 12, []string{"run npx", "--yes now"}},
		// A word longer than the line fills it and goes on.
		{"a: abcdefghij z", 6, []string{"a: abc", "defghi", "j z"}},
		{"abcdef ghijklmno", 6, []string{"abcdef", "ghijkl", "mno"}},
		{"abcde ghijklmno", 6, []string{"abcde", "ghijkl", "mno"}},
		{"漢字漢字", 3, []string{"漢", "字", "漢", "字"}},
	}
	for _, tt := range tests {
		if got := wrapWords(tt.text, tt.width); !slices.Equal(got, tt.want) {
			t.Errorf("%q at %d: %q, want %q", tt.text, tt.width, got, tt.want)
		}
	}
	// A letter wider than the line cannot be broken further and does not hang the frame.
	if got := wrapWords("漢字", 1); strings.Join(got, "") != "漢字" {
		t.Errorf("one cell: %q", got)
	}
}

// A name made to fill the screen (the plugin of a broken file) takes a few lines, not the window.
func TestHostileTitleIsBounded(t *testing.T) {
	m := itemsModel(t, i18n.EN, [2]int{80, 24}, nil, shortName, nil)
	m.inv.Apps[0].Problems = []clients.Problem{{File: "a", Plugin: strings.Repeat("x", 5000), Line: 1}}
	_, list := things(m)
	if n := len(list[0].lines); n != titleLinesMax+1 {
		t.Fatalf("%d lines", n)
	}
	if l := list[0].lines[titleLinesMax-1]; !strings.HasSuffix(l, "…") {
		t.Errorf("a cut title says so: %q", l)
	}
	// Many short words, as a list of files, end the same way.
	m.inv.Apps[0].Problems[0].Plugin = strings.Repeat("some words ", 5000)
	if _, list = things(m); len(list[0].lines) != titleLinesMax+1 || !strings.HasSuffix(list[0].lines[titleLinesMax-1], "…") {
		t.Errorf("words: %q", list[0].lines)
	}
}

// longTexts are reasons whose titles take more than one line at 80 columns, with one that fits
// between them.
func longTexts() []model.Reason {
	shell := model.Reason{ID: checks.FileRemoteShell, Verdict: model.VerdictLook, Finding: &model.Finding{
		ID: checks.FileRemoteShell, Outcome: model.OutcomeWorthALook, Params: map[string]string{checks.ParamFile: "a.py"},
	}}
	pin := model.Reason{ID: checks.Unpinned, Verdict: model.VerdictLook, Finding: &model.Finding{ID: checks.Unpinned, Outcome: model.OutcomeWorthALook}}
	var out []model.Reason
	for range 3 {
		out = append(out, shell, shell, pin)
	}
	return out
}

func TestSelectedItemIsOneBar(t *testing.T) {
	modes := map[string]func(*Input){
		"rich":      func(in *Input) { in.Depth = DepthRich },
		"16":        func(in *Input) { in.Depth = Depth16 },
		"no colour": func(in *Input) { in.Color = false },
		"ascii":     func(in *Input) { in.Color, in.ASCII = false, true },
	}
	for mode, change := range modes {
		m := itemsModel(t, i18n.UK, [2]int{80, 24}, longTexts(), longName, change)
		_, list := things(m)
		if !slices.ContainsFunc(list, func(th thing) bool { return len(th.lines) > 2 }) {
			t.Fatalf("%s: no title takes a second line", mode)
		}
		for _, want := range list {
			m.top().nav().to(want.at)
			pg, now := things(m)
			th := now[slices.IndexFunc(now, func(o thing) bool { return o.at == want.at })]
			if len(th.lines) != len(want.lines) {
				t.Fatalf("%s: the selection changes the lines: %q, was %q", mode, th.lines, want.lines)
			}
			for k, l := range th.lines {
				marker := strings.HasPrefix(l, m.th.marker())
				if mode == "rich" {
					// The bar on the left edge and the background run down every line.
					if !marker || pg.bgs[th.span.start+k] != lineSel {
						t.Errorf("rich: line %d of the selected thing has no bar: %q", k, l)
					}
				} else if marker != (k == 0) || pg.bgs[th.span.start+k] != lineBase {
					t.Errorf("%s: line %d of the selected thing: %q", mode, k, l)
				}
				if mode == "no colour" || mode == "ascii" || k == len(th.lines)-1 {
					continue
				}
				// Every line of the title is as strong as the first.
				if raw := pg.body[th.span.start+k]; k > 0 && !strings.Contains(raw, m.th.paint(stBold, strings.TrimLeft(strings.TrimPrefix(l, m.th.marker()), " "))) {
					t.Errorf("%s: line %d is not bold: %q", mode, k, raw)
				}
			}
		}
	}
}

// inWindow are the rows of the frame that show the lines of the thing; it fails when one is not
// there.
func inWindow(t *testing.T, m *Model, th thing) []int {
	t.Helper()
	frame := strings.Split(frameText(m), "\n")
	var rows []int
	for k := range th.lines {
		y := m.bodyTop() + th.span.start + k - m.top().nav().scroll
		if y < m.bodyTop() || y >= m.h-2 || !strings.Contains(frame[y], strings.TrimSpace(strings.TrimLeft(th.lines[k], "›▲✗ "))) {
			t.Fatalf("%dx%d: line %d of %q is not in the window:\n%s", m.w, m.h, k, th.title, strings.Join(frame, "\n"))
		}
		rows = append(rows, y)
	}
	return rows
}

func TestArrowsStepOverThings(t *testing.T) {
	for _, size := range itemSizes {
		m := itemsModel(t, i18n.UK, size, longTexts(), longName, nil)
		_, list := things(m)
		first, last := list[0].at, list[len(list)-1].at
		if m.Cursor() != first {
			t.Fatalf("%v: starts on %d, want %d", size, m.Cursor(), first)
		}
		check := func(step string, want int) {
			t.Helper()
			if m.Cursor() != want {
				t.Fatalf("%v: %s goes to %d, want %d", size, step, m.Cursor(), want)
			}
			_, now := things(m)
			if i := slices.IndexFunc(now, func(o thing) bool { return o.at == want }); i >= 0 {
				inWindow(t, m, now[i])
			}
		}
		for i := first + 1; i <= last; i++ {
			m.pressKey(tea.KeyDown)
			check("down", i)
		}
		for i := last - 1; i >= first; i-- {
			m.pressKey(tea.KeyUp)
			check("up", i)
		}
		entries := len(m.top().(*home).entries(m))
		page := m.bodyHeight() - 1
		m.pressKey(tea.KeyPgDown)
		check("PgDn", min(first+page, entries-1))
		at := m.Cursor()
		m.pressKey(tea.KeyPgUp)
		check("PgUp", max(at-page, 0))
		m.pressKey(tea.KeyEnd)
		check("End", entries-1)
		m.pressKey(tea.KeyHome)
		check("Home", 0)
	}
}

func TestClickOnAnyLineOfAThing(t *testing.T) {
	for _, size := range itemSizes {
		m := itemsModel(t, i18n.UK, size, longTexts(), longName, nil)
		_, list := things(m)
		wrapped := func(th thing) bool { return len(th.lines) > 2 }
		first := list[slices.IndexFunc(list, wrapped)]
		var last thing
		for _, th := range list {
			if wrapped(th) {
				last = th
			}
		}
		for _, th := range []thing{first, last} {
			for k := range th.lines {
				// From the thing itself: the last one stands at the bottom of a scrolled list.
				m.top().nav().scroll = 0
				m.top().nav().to(th.at)
				m.syncScroll()
				rows := inWindow(t, m, th)
				if th.at == last.at && m.Scroll() == 0 {
					t.Fatalf("%v: the list does not scroll", size)
				}
				// The cursor elsewhere, the window as it is.
				m.top().nav().cursor, m.top().nav().follow = first.at+1, false
				m.keepSelection()
				m.Send(tea.MouseClickMsg{X: m.contentX() + 6, Y: rows[k], Button: tea.MouseLeft})
				name, _, _ := strings.Cut(th.title, ":")
				want := "card:claude-code:" + name
				if name == "Claude Code" {
					// A problem with the settings leads to the page of the app.
					want = "app:Claude Code"
				}
				if m.Screen() != want {
					t.Fatalf("%v: a click on line %d opens %q, want %q", size, k, m.Screen(), want)
				}
				m.pressKey(tea.KeyEscape)
				if m.Cursor() != th.at {
					t.Errorf("%v: back on %d, want %d", size, m.Cursor(), th.at)
				}
			}
		}
		if !m.wide() {
			continue
		}
		// The preview stands beside the list, on the lines the wrapped rows take too.
		pg := m.page()
		if pg.pane == nil || pg.pane.from > first.span.start || pg.pane.to < last.span.end {
			t.Errorf("%v: the preview does not stand beside the list: %+v", size, pg.pane)
		}
	}
}

// A long address is broken between its names, any other long word where the line ends.
func TestWrapWordsAtBreaksAnAddress(t *testing.T) {
	for _, tt := range []struct {
		text  string
		width int
		after string
		want  []string
	}{
		{"clipper.example", 11, "./", []string{"clipper.", "example"}},
		{"clipper.example", 11, "", []string{"clipper.exa", "mple"}},
		{"clipper.example", 15, "./", []string{"clipper.example"}},
		{"a.averylongname", 11, "./", []string{"a.averylong", "name"}},
	} {
		if got := wrapWordsAt(tt.text, tt.width, tt.after); !slices.Equal(got, tt.want) {
			t.Errorf("%q in %d after %q: %q, want %q", tt.text, tt.width, tt.after, got, tt.want)
		}
	}
}
