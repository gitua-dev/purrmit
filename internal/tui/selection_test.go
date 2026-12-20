package tui

import "testing"

// TestSelectionNeighbour: when the selected entry leaves the list, the cursor goes to the next
// entry of its group, else the previous one, else the header, else stays on its row (clamped).
func TestSelectionNeighbour(t *testing.T) {
	before := []string{"g/a|", "g/a|1", "g/a|2", "g/a|3", "g/b|", "g/b|9"}
	cases := []struct {
		name string
		sel  int
		now  []string
		want string
	}{
		{"same entry stays", 2, []string{"g/a|", "g/a|2", "g/a|3", "g/b|", "g/b|9"}, "g/a|2"},
		{"gone: the next of its group", 2, []string{"g/a|", "g/a|1", "g/a|3", "g/b|", "g/b|9"}, "g/a|3"},
		{"last gone: the previous", 3, []string{"g/a|", "g/a|1", "g/a|2", "g/b|", "g/b|9"}, "g/a|2"},
		{"only one gone: the header", 1, []string{"g/a|", "g/b|", "g/b|9"}, "g/a|"},
		{"never crosses into another group", 3, []string{"g/b|", "g/b|9"}, "g/b|9"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			var k selection
			n := nav{cursor: c.sel}
			k.keep(&n, before)
			k.keep(&n, c.now)
			if got := c.now[n.cursor]; got != c.want {
				t.Errorf("cursor on %q, want %q", got, c.want)
			}
		})
	}
}
