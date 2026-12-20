package tui

import (
	"fmt"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/gitua-dev/purrmit/internal/i18n"
	"github.com/gitua-dev/purrmit/internal/store"
)

// tallScreen is a page of plain lines with two items far apart: text above the first, between
// the two and below the second, each stretch longer than the window.
type tallScreen struct {
	n      nav
	picked []int
}

func (s *tallScreen) nav() *nav                                   { return &s.n }
func (s *tallScreen) key(*Model, tea.KeyPressMsg) (bool, tea.Cmd) { return false, nil }
func (s *tallScreen) activate(_ *Model, i int) tea.Cmd            { s.picked = append(s.picked, i); return nil }

func (s *tallScreen) render(*Model) page {
	pg := page{title: "tall", keys: []hint{{keyArrows, i18n.KeySelect}, {keyEnter, i18n.KeyOpen}}}
	stretch := func(name string) {
		for i := range 30 {
			pg.add(fmt.Sprintf("%s %02d", name, i))
		}
	}
	item := func(i int, name string) {
		if s.n.cursor == i {
			name = "› " + name
		}
		pg.item(name)
	}
	stretch("above")
	item(0, "item A")
	stretch("between")
	item(1, "item B")
	stretch("below")
	return pg
}

func tallModel(t *testing.T) (*Model, *tallScreen) {
	t.Helper()
	m := New(Input{Language: "en", Settings: store.Settings{Lookups: store.LookupsNo}})
	m.Update(tea.WindowSizeMsg{Width: 80, Height: 20})
	s := &tallScreen{}
	m.loaded, m.stack = true, []screen{s}
	return m, s
}

func (m *Model) pressKey(code rune) { m.Update(tea.KeyPressMsg{Code: code}) }

func frameText(m *Model) string { return ansi.Strip(m.frame()) }

// The rules of a page taller than the window, whatever screen draws it: it opens at its top;
// Enter never runs an item the window does not show; the arrows show every line on the way down
// and on the way back, with no jump over lines between two distant items.
func TestTallPageScroll(t *testing.T) {
	m, s := tallModel(t)
	if f := frameText(m); !strings.Contains(f, "above 00") || strings.Contains(f, "item A") {
		t.Fatalf("the page opens at its top:\n%s", f)
	}

	m.pressKey(tea.KeyEnter)
	if len(s.picked) != 0 {
		t.Fatal("Enter ran an item that was not in the window")
	}
	if f := frameText(m); !strings.Contains(f, "item A") {
		t.Fatalf("Enter brings the selected item into view:\n%s", f)
	}
	m.pressKey(tea.KeyEnter)
	if fmt.Sprint(s.picked) != "[0]" {
		t.Fatalf("the second Enter runs the item: %v", s.picked)
	}

	for _, dir := range []struct {
		name string
		key  rune
		edge rune
	}{{"down", tea.KeyDown, tea.KeyHome}, {"up", tea.KeyUp, tea.KeyEnd}} {
		m.pressKey(dir.edge)
		seen := map[string]bool{}
		look := func() {
			for _, l := range strings.Split(frameText(m), "\n") {
				seen[strings.TrimSpace(l)] = true
			}
		}
		look()
		for range 100 {
			m.pressKey(dir.key)
			look()
		}
		for _, name := range []string{"above", "between", "below"} {
			for i := range 30 {
				if l := fmt.Sprintf("%s %02d", name, i); !seen[l] {
					t.Errorf("%s: line %q was never shown", dir.name, l)
				}
			}
		}
		if !seen["› item A"] || !seen["› item B"] {
			t.Errorf("%s: the cursor visits both items: A %v, B %v", dir.name, seen["› item A"], seen["› item B"])
		}
	}

	// Home and End are the first and the last line of the page.
	m.pressKey(tea.KeyEnd)
	if f := frameText(m); !strings.Contains(f, "below 29") {
		t.Errorf("End shows the last line:\n%s", f)
	}
	m.pressKey(tea.KeyHome)
	if f := frameText(m); !strings.Contains(f, "above 00") {
		t.Errorf("Home shows the first line:\n%s", f)
	}
}
