package tui

import (
	"strings"

	"github.com/charmbracelet/x/ansi"
)

// wrapPath breaks a text that holds paths into lines of at most width cells: at a space, and a
// path longer than what is left of the line between its parts (after "/" or "\"), never inside a
// part: "hooks.jso" / "n" on a plugin card read as two names. A path that fits
// a line of its own starts one rather than leave "~/" at the end of the line before. A part longer
// than the line keeps its start and its end around "…" in the middle (a synced folder's UUID).
// The text is plain: no styles.
func (t theme) wrapPath(s string, width int) []string {
	if strings.Contains(s, "\n") {
		var out []string
		for _, l := range strings.Split(s, "\n") {
			out = append(out, t.wrapPath(l, width)...)
		}
		return out
	}
	width = max(width, 1)
	var out []string
	line, lineW := "", 0
	flush := func() {
		out = append(out, strings.TrimRight(line, " "))
		line, lineW = "", 0
	}
	// put adds a piece that fits what is left of the line (a space at its end may hang past it:
	// it is cut when the line is flushed).
	put := func(piece string) {
		if lineW == 0 {
			piece = strings.TrimLeft(piece, " ")
		}
		line += piece
		lineW += ansi.StringWidth(piece)
	}
	for _, word := range splitAfter(s, " ") {
		fit := ansi.StringWidth(strings.TrimRight(word, " "))
		if lineW > 0 && lineW+fit > width && fit <= width {
			flush()
		}
		if lineW+fit <= width {
			put(word)
			continue
		}
		// Longer than a line: broken between the parts of its path.
		for _, part := range splitAfter(word, `/\`) {
			pfit := ansi.StringWidth(strings.TrimRight(part, " "))
			if lineW > 0 && lineW+pfit > width {
				flush()
			}
			if pfit > width {
				part = t.midCut(strings.TrimRight(part, " "), width)
				// A wide letter at the cut may leave one cell too many.
				part = ansi.Truncate(part, width, "")
			}
			put(part)
		}
	}
	if line != "" || len(out) == 0 {
		flush()
	}
	return out
}

// splitAfter splits a text after every rune of seps; joined, the parts give the text back.
func splitAfter(s, seps string) []string {
	var parts []string
	start := 0
	for i, r := range s {
		if strings.ContainsRune(seps, r) {
			end := i + len(string(r))
			parts = append(parts, s[start:end])
			start = end
		}
	}
	if start < len(s) {
		parts = append(parts, s[start:])
	}
	return parts
}
