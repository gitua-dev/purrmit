package checks

import (
	"strings"
	"unicode/utf8"

	"github.com/gitua-dev/purrmit/internal/hidden"
	"github.com/gitua-dev/purrmit/internal/sanitize"
)

// evidenceMax is the longest quoted evidence, in characters.
const evidenceMax = 160

// Hidden is what a text hides from the eye (internal/hidden), with every text field quoted for
// display.
type Hidden = hidden.Hidden

// FindHidden scans a text for content that a reader cannot see but an agent reads.
func FindHidden(text string) Hidden {
	return FindHiddenBundle([]string{text})[0]
}

// FindHiddenBundle scans the texts of one extension together, so that invisible characters
// spread over several files add up. The results are in the order of the texts.
// The text decoded over the whole bundle is the same string for every file that holds a part of
// it: it is quoted once.
func FindHiddenBundle(texts []string) []Hidden {
	out := hidden.FindAll(texts)
	quoted := map[string]string{}
	q := func(s string) string {
		if v, ok := quoted[s]; ok {
			return v
		}
		v := quote(s)
		quoted[s] = v
		return v
	}
	for i, h := range out {
		h.Tags = q(h.Tags)
		h.Invisible = q(h.Invisible)
		h.BidiLine = q(h.BidiLine)
		h.EscapeLine = q(h.EscapeLine)
		out[i] = h
	}
	return out
}

func lineAt(text string, start int) string {
	end := strings.IndexByte(text[start:], '\n')
	if end < 0 {
		return text[start:]
	}
	return text[start : start+end]
}

// quote prepares found text for display: safe for the terminal and of bounded length. A cut
// ends with "...", which reads the same in every look (an "…" turns into a full stop in the
// ASCII look, which cannot widen one cell into three).
func quote(s string) string {
	// Only a bounded head can be shown: what lies past it is not cleaned at all.
	if limit := evidenceMax * 4 * utf8.UTFMax; len(s) > limit {
		cut := limit
		for cut > 0 && !utf8.RuneStart(s[cut]) {
			cut--
		}
		s = s[:cut] + "..."
	}
	s = sanitize.Line(s)
	if utf8.RuneCountInString(s) <= evidenceMax {
		return s
	}
	r := []rune(s)
	return string(r[:evidenceMax-3]) + "..."
}
