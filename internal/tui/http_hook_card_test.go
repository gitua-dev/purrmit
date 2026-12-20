package tui_test

import (
	"strings"
	"testing"

	"github.com/gitua-dev/purrmit/internal/tui"
)

// The PURRPRINT of an HTTP hook to the user's own
// network says where it sends, not "Інтернет", and its files are "не знаю", not left out.
func TestLocalHTTPHookCardSaysSends(t *testing.T) {
	in, _ := realInput(t, "claude-code-hooks")
	m := start(t, secondLaunch(in), 120, 60)
	open(tui.ScreenCard, "Claude Code/localhost")(t, m)
	f := plain(m)
	var sends, files string
	for _, l := range strings.Split(f, "\n") {
		switch {
		case strings.Contains(l, "Надсилає"):
			sends = l
		case strings.Contains(l, "Файли"):
			files = l
		}
	}
	if sends == "" || !strings.Contains(sends, "localhost") {
		t.Errorf("no row «Надсилає … localhost»:\n%s", f)
	}
	if files == "" || !strings.Contains(files, "невідомо") {
		t.Errorf("no row «Файли ? невідомо»:\n%s", f)
	}
	if strings.Contains(f, "Інтернет ") {
		t.Errorf("a hook to localhost is labelled «Інтернет»:\n%s", f)
	}
}
