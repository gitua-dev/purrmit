package tui

import (
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"

	"github.com/gitua-dev/purrmit/internal/i18n"
	"github.com/gitua-dev/purrmit/internal/model"
	"github.com/gitua-dev/purrmit/internal/present"
)

// Every question about something bad leads with the mark, has its first sentence in the colour of
// the verdict, and hangs under its own first letter; no word of it is lost at any width.
func TestQuestionsAboutSomethingBadAreRed(t *testing.T) {
	const short = "є прихований текст із вказівками для агента"
	for _, lang := range []i18n.Lang{i18n.UK, i18n.EN} {
		m := itemsModel(t, lang, [2]int{130, 42}, nil, shortName, func(in *Input) { in.Depth = DepthRich })
		red, _, _ := strings.Cut(m.th.paint(stBad, "x"), "x")
		for _, msg := range []*i18n.Msg{i18n.AskTurnOnBad, i18n.ConfirmKeep, i18n.UndoBad, i18n.InstallSure} {
			text := m.loc.T(msg, i18n.Args{"short": short, "reason": short})
			question, _, ok := strings.Cut(text, "?")
			if !ok {
				t.Fatalf("no question in %q", text)
			}
			for width := 20; width <= 130; width += 5 {
				lines := m.th.badAsk(text, width)
				inRed, said := "", ""
				for i, l := range lines {
					bare := ansi.Strip(l)
					if ansi.StringWidth(bare) > width || i == 0 && !strings.HasPrefix(bare, present.Mark(model.VerdictBad, false)+" ") || i > 0 && !strings.HasPrefix(bare, "  ") {
						t.Errorf("%d cells, line %d: %q", width, i, bare)
					}
					said += string([]rune(bare)[2:])
					for _, part := range strings.Split(l, red)[1:] {
						part, _, _ = strings.Cut(part, "\x1b[")
						inRed += part
					}
				}
				if letters(said) != letters(text) {
					t.Errorf("%d cells: %q, want %q", width, said, text)
				}
				if want := present.Mark(model.VerdictBad, false) + question + "?"; letters(inRed) != letters(want) {
					t.Errorf("%d cells: red is %q, want %q", width, inRed, want)
				}
			}
		}
	}
}

// The yes to a question that says "anyway" does not say it again.
func TestYesDoesNotRepeatTheQuestion(t *testing.T) {
	for _, yes := range []*i18n.Msg{i18n.GoTurnOnBad, i18n.ConfirmYes, i18n.UndoPutBack, i18n.InstallSureYes} {
		uk, en := (i18n.Loc{Lang: i18n.UK}).T(yes), (i18n.Loc{Lang: i18n.EN}).T(yes)
		if strings.Contains(uk, "попри") || strings.Contains(en, "anyway") {
			t.Errorf("%q / %q", uk, en)
		}
	}
}

// The box of a thing that is off marks each reason with its own verdict, in the normal colour.
func TestReasonsOfAThingThatIsOffAreMarked(t *testing.T) {
	m := itemsModel(t, i18n.UK, [2]int{130, 42}, nil, shortName, func(in *Input) { in.Depth = DepthRich })
	long := "Запускається з тимчасової папки або із завантажень: ~/.cache/tmp/run.sh."
	for _, v := range []model.Verdict{model.VerdictBad, model.VerdictLook} {
		lines := m.th.verdictLine(present.VerdictLine{Text: long, Mark: v}, 40)
		if len(lines) < 2 || !strings.HasPrefix(lines[0], m.th.mark(v)+" ") || !strings.HasPrefix(lines[1], "  ") {
			t.Errorf("%v: %q", v, lines)
		}
		for _, l := range lines {
			if ansi.StringWidth(l) > 40 || strings.Contains(strings.TrimPrefix(l, m.th.mark(v)), "\x1b") {
				t.Errorf("%v: too wide or painted: %q", v, l)
			}
		}
	}
}
