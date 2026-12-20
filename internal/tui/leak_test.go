package tui_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gitua-dev/purrmit/internal/env/envtest"
)

// No screen of any fixture home shows a made-up key: home with every group open, the screen of
// every app and the card of every record, scrolled from its first line to its last, with the
// events of a hook unfolded. Every key of the fixtures carries the marker envtest.AssertNoSecrets
// looks for. Once, the card of a hook showed its command line with
// the keys in it.
func TestNoScreenShowsASecret(t *testing.T) {
	envtest.SkipUnderRace(t)
	sets, err := os.ReadDir(filepath.Join(envtest.RepoRoot(t), "tests", "fixtures", "homes"))
	if err != nil {
		t.Fatal(err)
	}
	cards := 0
	for _, set := range sets {
		if !set.IsDir() {
			continue
		}
		for _, width := range []int{100, 80} {
			in, _ := realInput(t, set.Name())
			m := start(t, secondLaunch(in), width, 30)
			// The whole page, whatever its height: a line cut by the wrap is joined again.
			look := func(what string) {
				t.Helper()
				where := set.Name() + ", " + what
				seen := ""
				for range 400 {
					frame := plain(m)
					if frame == seen {
						break
					}
					seen = frame
					envtest.AssertNoSecrets(t, where, strings.Join(strings.Fields(frame), ""))
					envtest.AssertNoSecrets(t, where, frame)
					press(m, "down")
				}
			}
			look("home")
			// Every group of home open: the fine things are rows too.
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
				cards++
				look("card of " + name)
				press(m, "home", "tab")
				look("card of " + name + ", every event")
			})
		}
	}
	if cards < 200 {
		t.Errorf("only %d cards were looked at: the fixture homes are expected to hold more", cards)
	}
}
