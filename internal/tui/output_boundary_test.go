package tui_test

import (
	"context"
	"regexp"
	"strings"
	"testing"

	"github.com/gitua-dev/purrmit/internal/check"
	"github.com/gitua-dev/purrmit/internal/env/envtest"
	"github.com/gitua-dev/purrmit/internal/tui"
	"github.com/gitua-dev/purrmit/internal/writeui"
)

// ownSequences are the escape sequences a frame may carry: colours and styles, and the two links
// of the sidebar.
var ownSequences = regexp.MustCompile("\x1b\\[[0-9;:]*m|\x1b\\]8;;(https://t\\.me/git_ua|https://github\\.com/gitua-dev/purrmit/releases)?(\x07|\x1b\\\\)")

// hidingStyles are the SGR parameters the theme never sets: conceal, blink and a font change. A
// value that carries one would hide or garble what follows it, so any of them in a frame came
// from a value.
var hidingStyles = map[string]bool{"5": true, "6": true, "8": true, "10": true, "11": true, "12": true}

// assertNoHidingStyle fails when an SGR sequence of the frame sets a style the theme never sets.
// The colour forms 38, 48 and 58 are skipped with their own parameters.
func assertNoHidingStyle(t *testing.T, what, frame string) {
	t.Helper()
	for _, m := range sgrSequence.FindAllStringSubmatch(frame, -1) {
		params := strings.FieldsFunc(m[1], func(r rune) bool { return r == ';' || r == ':' })
		for i := 0; i < len(params); i++ {
			switch p := params[i]; {
			case p == "38" || p == "48" || p == "58":
				if i+1 < len(params) && params[i+1] == "5" {
					i += 2
				} else {
					i += 4
				}
			case hidingStyles[p]:
				t.Errorf("%s: the frame sets style %s (%q), which only a value can carry", what, p, m[0])
				return
			}
		}
	}
}

var sgrSequence = regexp.MustCompile("\x1b\\[([0-9;:]*)m")

// No frame of the interface carries a control character, an escape sequence or a direction or
// invisible character that came from a name, a path, a command, a declaration or the text of a
// skill: home with every group open, every app, every card on both tabs scrolled from top to
// bottom, and the check of a folder. Without colour a frame holds no escape at all; with colour
// only the theme's own.
func TestNoFrameCarriesAControlCharacter(t *testing.T) {
	envtest.SkipUnderRace(t)
	for _, colour := range []bool{false, true} {
		for _, width := range []int{120, 80} {
			e, folder := envtest.HostileHome(t, envtest.InProject("work/app"))
			in := secondLaunch(inputFor(e))
			in.Color = colour
			in.Check = func(ctx context.Context, text string, lookups bool, progress func(check.Step)) (*check.Report, error) {
				return check.Run(ctx, e, text, check.Options{Version: "test", Progress: progress})
			}
			m := start(t, in, width, 30)
			frames := 0
			look := func(what string) {
				t.Helper()
				seen := ""
				for range 200 {
					frame := m.Frame()
					if frame == seen {
						break
					}
					seen = frame
					frames++
					rest := frame
					if colour {
						assertNoHidingStyle(t, what, frame)
						rest = ownSequences.ReplaceAllString(frame, "")
					}
					envtest.AssertCleanText(t, what, rest)
					envtest.AssertNoSecrets(t, what, frame)
					press(m, "down")
				}
			}
			look("home")
			for range 3 {
				press(m, "home")
				for range 80 {
					if strings.Contains(selectedLine(m), "▸") || strings.Contains(selectedLine(m), "[+]") {
						press(m, "enter")
						break
					}
					press(m, "down")
				}
			}
			look("home, every group open")
			m.EachApp(look)
			m.EachCard(func(name string) {
				look("card of " + name)
				press(m, "home", "tab")
				look("card of " + name + ", source")
			})
			press(m, "esc", "esc", "esc")
			enterLink(m, folder, 20)
			if !strings.HasPrefix(m.Screen(), "check") {
				t.Fatalf("not on the check: %s\n%s", m.Screen(), plain(m))
			}
			look("check of " + folder)
			if frames < 50 {
				t.Errorf("colour %v, width %d: only %d frames were looked at", colour, width, frames)
			}
		}
	}
}

// The questions, results and notices of the writer and the history screen show the same values
// as the cards: each of them is looked at on the hostile home, through the real writer on a
// jailed environment, after every card's «Прибрати» is asked and done.
func TestWriterFramesCarryNoControlCharacter(t *testing.T) {
	e, _ := envtest.HostileHome(t, envtest.InProject("work/app"))
	in := secondLaunch(inputFor(e))
	in.Color = false
	in.Write = writeui.New(e)
	m := start(t, in, 100, 30)
	look := func(what string) {
		t.Helper()
		frame := m.Frame()
		envtest.AssertCleanText(t, what, frame)
		envtest.AssertNoSecrets(t, what, frame)
	}
	var names []string
	m.EachCard(func(name string) { names = append(names, name) })
	asked := 0
	for _, name := range names {
		if err := m.Open(tui.ScreenCard, name); err != nil {
			// Gone after an earlier removal (a part of a plugin with it).
			continue
		}
		if !strings.Contains(plain(m), "Прибрати\n") {
			continue
		}
		choose(t, m, "Прибрати")
		do(m, "enter")
		look("question of " + name)
		do(m, "up", "enter")
		look("result of " + name)
		asked++
		do(m, "esc", "esc")
	}
	if asked < 3 {
		t.Errorf("only %d removals were asked", asked)
	}
	if err := m.Open(tui.ScreenHistory, ""); err != nil {
		t.Fatal(err)
	}
	for range asked + 2 {
		look("history")
		do(m, "down")
	}
	do(m, "home", "enter")
	look("history, a row opened")
}
