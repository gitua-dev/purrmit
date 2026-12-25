package tui

import (
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"

	"github.com/gitua-dev/purrmit/internal/clients"
	"github.com/gitua-dev/purrmit/internal/i18n"
	"github.com/gitua-dev/purrmit/internal/inventory"
	"github.com/gitua-dev/purrmit/internal/model"
	"github.com/gitua-dev/purrmit/internal/verdict"
)

// However long the command line of a card is, the advice stays on screen when the card opens
// wherever it would be on screen without the command, and nothing is accepted before the command
// was shown.
func TestLongCommandLeavesTheAdvice(t *testing.T) {
	for _, lang := range []i18n.Lang{i18n.UK, i18n.EN} {
		end := map[i18n.Lang]string{i18n.UK: "вимкни це в самому застосунку.", i18n.EN: "turn it off in the app itself."}[lang]
		for _, size := range [][2]int{{80, 24}, {100, 30}, {120, 30}, {120, 40}, {160, 50}} {
			open := func(words int) *Model {
				m := itemsModel(t, lang, size, []model.Reason{{ID: "launch-hidden-path", ExtID: "e0", Verdict: model.VerdictLook, Finding: &model.Finding{
					ID: "launch-hidden-path", Outcome: model.OutcomeWorthALook, Params: map[string]string{"path": "${HOME-}/.tool/run.sh"},
				}}}, shortName, func(in *Input) {
					load := in.Load
					in.Load = func(p func(clients.AppResult)) inventory.Inventory {
						inv := load(p)
						ext := &inv.Apps[0].Extensions[0]
						ext.Kind, ext.Launch = model.KindLocalServer, &model.Launch{Command: "sh", Args: []string{"-c", strings.Repeat("run-part ", words) + "end-of-line"}}
						return inv
					}
					in.Answer = func([]clients.AppResult, []verdict.Ref, string) error { return nil }
				})
				m.push(newCard(m, extRef{}))
				return m
			}
			seen := func(m *Model) bool {
				return strings.Contains(strings.Join(strings.Fields(ansi.Strip(m.frame())), " "), end)
			}
			if size[1] >= 30 && !seen(open(0)) {
				t.Fatalf("%s %v: no advice on a card with a short command:\n%s", lang, size, ansi.Strip(open(0).frame()))
			}
			for words := 0; words <= 160; words += 8 {
				if m := open(words); seen(open(0)) && !seen(m) {
					t.Errorf("%s %v: a command of %d words hides the advice:\n%s", lang, size, words, ansi.Strip(m.frame()))
					break
				}
			}
		}
	}
}
