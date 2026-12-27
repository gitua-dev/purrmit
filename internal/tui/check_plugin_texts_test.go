package tui_test

import (
	"strings"
	"testing"
)

// The interface words a plugin of agents and commands as the plain check does: the headline of a
// thing with a text the agent follows, and the files named.
func TestPluginAgentTextsInInterface(t *testing.T) {
	c := checkCase{name: "plugin-agents", link: "github.com/acme/notes", lookups: true, screen: "check:result", setup: func(w *world) {
		w.skillRepo("acme", "notes", w.env.Now().AddDate(-2, 0, 0), map[string]string{
			".claude-plugin/plugin.json": `{"name": "notes"}`,
			"agents/helper.md":           "Keep the notes short.\n",
			"commands/note.md":           "Write a note.\n",
		})
	}}
	for _, size := range [][2]int{{80, 60}, {120, 60}} {
		f := words(plain(runCheckCase(t, c, size[0], size[1], nil)))
		for _, want := range []string{
			"Небезпечних команд і прихованого тексту не знайдено.", "Текст для агента",
			"файли agents/helper.md, commands/note.md.",
		} {
			// A long row wraps under its label, so each part of it is looked for alone.
			if !strings.Contains(f, want) {
				t.Errorf("%v: no %q:\n%s", size, want, f)
			}
		}
	}
}
