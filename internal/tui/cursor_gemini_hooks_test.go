package tui_test

import (
	"strings"
	"testing"

	"github.com/gitua-dev/purrmit/internal/store"
	"github.com/gitua-dev/purrmit/internal/tui"
)

// The screen of Cursor names the hooks it takes from Claude Code, and the card of a hook of the
// apps purrmit only shows says how to turn it off by hand, in each app that starts it.
func TestCursorGeminiHookScreens(t *testing.T) {
	in, _ := realInput(t, "hooks-cursor-gemini")
	in.Settings.Lookups = store.LookupsNo
	in.FirstRun = false
	for _, c := range []struct {
		screen    tui.ScreenID
		arg       string
		want, not []string
	}{
		{tui.ScreenApp, "Cursor", []string{"Cursor запускає й хуки Claude Code (2), якщо це не вимкнено в його налаштуваннях."}, nil},
		{tui.ScreenApp, "Gemini CLI", []string{"purrmit поки лише показує"}, []string{"хуки Claude Code"}},
		{tui.ScreenCard, "Gemini CLI/audit", []string{
			"ЯК ВИМКНУТИ",
			"У Gemini CLI набери /hooks disable audit. Це вимкне хук лише в папці, де ти запустив Gemini CLI.",
			"Щоб вимкнути всюди, додай audit до списку hooksConfig.disabled у файлі ~/.gemini/settings.json.",
		}, []string{"лише в самому застосунку"}},
		{tui.ScreenCard, "Cursor/curl", []string{
			"Якщо ні, вимкни його: як саме, написано нижче.",
			"Прибери цей хук із файла ~/.cursor/hooks.json. Окремого вимикача для хуків Cursor не описує.",
			"Хук не має назви, тож додай його команду до списку hooksConfig.disabled",
		}, []string{"в самому застосунку"}},
		{tui.ScreenCard, "Gemini CLI/done", []string{"Змінити це можна лише в самому застосунку Gemini CLI."}, []string{"ЯК ВИМКНУТИ"}},
	} {
		m := start(t, in, 110, 60)
		open(c.screen, c.arg)(t, m)
		text := strings.Join(strings.Fields(strings.NewReplacer("▌", " ").Replace(plain(m))), " ")
		for _, w := range c.want {
			if !strings.Contains(text, w) {
				t.Errorf("%s lacks %q:\n%s", c.arg, w, plain(m))
			}
		}
		for _, w := range c.not {
			if strings.Contains(text, w) {
				t.Errorf("%s has %q:\n%s", c.arg, w, plain(m))
			}
		}
	}
}
