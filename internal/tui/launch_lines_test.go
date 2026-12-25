package tui

import (
	"slices"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"

	"github.com/gitua-dev/purrmit/internal/clients"
	"github.com/gitua-dev/purrmit/internal/i18n"
	"github.com/gitua-dev/purrmit/internal/model"
	"github.com/gitua-dev/purrmit/internal/verdict"
)

// The command lines above the answer: what is new stands under words that say so, what was
// accepted before under its own, and with nothing new there is one plain label.
func TestLaunchLinesSayWhatIsNew(t *testing.T) {
	m := itemsModel(t, i18n.UK, [2]int{120, 30}, nil, shortName, nil)
	long := "node server.js " + strings.Repeat("--allow-folder /srv/data ", 8) + "--end"
	for _, c := range []struct {
		name  string
		lines []pinnedLine
		want  []string
	}{
		{"one new", []pinnedLine{{"a", true}}, []string{"Нова команда запуску:", "  a"}},
		{"two new", []pinnedLine{{"a", true}, {"b", true}}, []string{"Нові команди запуску:", "  a", "  b"}},
		{"new and old", []pinnedLine{{"a", false}, {"b", true}}, []string{"Нова команда запуску:", "  b", "Команда запуску, як і була:", "  a"}},
		{"two old", []pinnedLine{{"a", false}, {"b", true}, {"c", false}}, []string{"Нова команда запуску:", "  b", "Команди запуску, як і були:", "  a", "  c"}},
		{"nothing new", []pinnedLine{{"a", false}, {"b", false}}, []string{"Запуск   a", "         b"}},
		{"none", nil, nil},
	} {
		got := m.drawLaunches(c.lines, 60)
		for i, l := range got {
			got[i] = ansi.Strip(l)
		}
		if !slices.Equal(got, c.want) {
			t.Errorf("%s: %q, want %q", c.name, got, c.want)
		}
	}
	for _, fresh := range []bool{false, true} {
		text := ""
		for _, l := range m.drawLaunches([]pinnedLine{{long, fresh}}, 48) {
			if l = ansi.Strip(l); ansi.StringWidth(l) > 48 {
				t.Errorf("wider than its place: %q", l)
			}
			text += " " + strings.TrimSpace(l)
		}
		if !strings.Contains(strings.Join(strings.Fields(text), " "), long) {
			t.Errorf("a long command is not whole: %q", text)
		}
	}
}

// A command is called new only when it is: not when just the keys or the files changed.
func TestOnlyAChangedCommandIsNew(t *testing.T) {
	for _, c := range []struct {
		reason model.Reason
		want   bool
	}{
		{model.Reason{ID: model.ReasonNew}, true},
		{model.Reason{ID: model.ReasonChanged, Changed: []string{verdict.FieldCommand, verdict.FieldKeys}}, true},
		{model.Reason{ID: model.ReasonChanged, Changed: []string{verdict.FieldKeys}}, false},
		{model.Reason{ID: "launch-not-read"}, false},
	} {
		ext := model.Extension{Kind: model.KindLocalServer, Launch: &model.Launch{Command: "node", Args: []string{"a.js"}}}
		ext.Judgement.Reasons = []model.Reason{c.reason}
		m := itemsModel(t, i18n.UK, [2]int{120, 30}, nil, shortName, nil)
		lines := recordLines(m, &ext)
		if len(lines) != 1 || lines[0].new != c.want {
			t.Errorf("%s %v: %+v, want new %v", c.reason.ID, c.reason.Changed, lines, c.want)
		}
	}
}

// The answer to a plugin accepts the commands of its parts: a new one stands on the plugin's card,
// one it had before, or one of a part that is off, does not.
func TestPluginShowsTheNewCommandsOfItsParts(t *testing.T) {
	m := itemsModel(t, i18n.UK, [2]int{120, 30}, nil, shortName, nil)
	part := func(id, command string, off bool, changed ...string) model.Extension {
		e := model.Extension{ID: id, Parent: "p", Kind: model.KindLocalServer, Name: id, Launch: &model.Launch{Command: command}}
		e.Judgement.Off = off
		if len(changed) > 0 {
			e.Judgement.Reasons = []model.Reason{{ID: model.ReasonChanged, ExtID: id, Changed: changed}}
		}
		return e
	}
	app := &clients.AppResult{Extensions: []model.Extension{
		{ID: "p", Kind: model.KindPlugin, Name: "p"},
		part("a", "new-command", false, verdict.FieldCommand),
		part("b", "same-command", false, verdict.FieldKeys),
		part("c", "calm-command", false),
		part("d", "off-command", true, verdict.FieldCommand),
		{ID: "e", Kind: model.KindLocalServer, Launch: &model.Launch{Command: "stranger"}},
	}}
	if got, want := newPartLines(m, app, &app.Extensions[0]), []pinnedLine{{"new-command", true}}; !slices.Equal(got, want) {
		t.Errorf("%+v, want %+v", got, want)
	}
	if got := newPartLines(m, app, &app.Extensions[1]); got != nil {
		t.Errorf("not a plugin: %+v", got)
	}
}

// The names of many scripts are whole in a narrow table: they go below, where names have room.
func TestLongAccessDetailStandsBelow(t *testing.T) {
	m := itemsModel(t, i18n.UK, [2]int{120, 30}, nil, shortName, nil)
	names := []string{"container_tools/artifact_utils.mjs", "container_tools/workbook_fonts.py", "container_tools/create_model.py"}
	ext := model.Extension{Kind: model.KindPlugin, Name: "p", Access: model.Access{
		model.LineCommands: {Level: model.LevelWide, Detail: model.Detail{Kind: model.DetailScripts, Values: names}, Source: model.SourceFiles},
	}}
	_, table := (&card{}).can(m, &ext, 52)
	for i, l := range table {
		if table[i] = ansi.Strip(l); ansi.StringWidth(table[i]) > 52 {
			t.Errorf("wider than its place: %q", table[i])
		}
	}
	text := strings.Join(table, "\n")
	for _, n := range names {
		if !strings.Contains(text, n) {
			t.Errorf("%q is not whole: %q", n, table)
		}
	}
}

// What an access line rests on is never cut: it goes on below, under itself.
func TestAccessDetailIsWhole(t *testing.T) {
	for _, lang := range i18n.Langs {
		m := itemsModel(t, lang, [2]int{120, 30}, nil, shortName, nil)
		ext := model.Extension{Kind: model.KindHook, Name: "h", Access: model.Access{
			model.LineCommands: {Level: model.LevelWide, Detail: model.Detail{Kind: model.DetailShell}, Source: model.SourceConfig},
		}}
		for _, w := range []int{52, 60, 90} {
			_, table := (&card{}).can(m, &ext, w)
			text := ""
			for _, l := range table {
				if l = ansi.Strip(l); ansi.StringWidth(l) > w {
					t.Errorf("%s %d: wider than its place: %q", lang, w, l)
				}
				text += l
			}
			for _, word := range strings.Fields(m.loc.T(i18n.DetailShell)) {
				if !strings.Contains(text, word) {
					t.Errorf("%s %d: %q is cut: %q", lang, w, word, table)
				}
			}
		}
	}
}
