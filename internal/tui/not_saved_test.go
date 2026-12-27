package tui_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/gitua-dev/purrmit/internal/store"
)

// Home says when answers and settings end with this launch, whichever of the two could not be
// written, and says nothing when they are saved. The folder is named as the cause only when it is.
func TestHomeSaysWhatIsNotSaved(t *testing.T) {
	const lost, check = "Коли закриєш purrmit, твої відповіді й налаштування не збережуться.", "Перевір, чи можна писати в цю папку."
	failed := errors.New("read-only")
	for _, c := range []struct {
		name             string
		memory, settings error
		lost, check      bool
	}{
		{"saved", nil, nil, false, false},
		{"memory not written", failed, nil, true, true},
		{"settings not written", nil, failed, true, true},
		{"memory of a newer version", store.ErrNewerState, nil, true, false},
	} {
		for _, size := range [][2]int{{80, 24}, {120, 30}} {
			in := demoInput()
			in.NotSaved = func() error { return c.memory }
			in.Save = func(store.Settings) error { return c.settings }
			in.FirstRun = true
			m := start(t, in, size[0], size[1])
			// The question of the first launch waits for an answer only when the answer can be kept:
			// over a memory that cannot be written it would cover the line that says so, every time.
			if asked := strings.Contains(plain(m), "Перевіряти пакети онлайн?"); asked == errors.Is(c.memory, failed) {
				t.Errorf("%s %v: asked %v", c.name, size, asked)
			}
			if !errors.Is(c.memory, failed) {
				press(m, "esc") // answers the question, which writes the settings
			}
			if m.Screen() != "home" {
				t.Fatalf("not on home: %s", m.Screen())
			}
			f := strings.Join(strings.Fields(strings.ReplaceAll(plain(m), "│", " ")), " ")
			has := func(s string) bool {
				for _, word := range strings.Fields(s) {
					if !strings.Contains(f, word) {
						return false
					}
				}
				return true
			}
			if has(lost) != c.lost || has(check) != c.check {
				t.Errorf("%s %v: lost %v, check %v:\n%s", c.name, size, has(lost), has(check), plain(m))
			}
		}
	}
}
