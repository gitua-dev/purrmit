package launch

import (
	"strings"
	"unicode/utf8"
)

// Bound both repeated argv splices and the work of each split.
const (
	maxSplits     = 4
	maxSplitBytes = 64 << 10
	maxSplitWords = 1024
)

// splitEnv reads literal env -S words. Shell operators are ordinary bytes here.
// Leave escapes and environment-dependent expansions unresolved.
func splitEnv(s string) ([]string, bool) {
	if len(s) > maxSplitBytes || !utf8.ValidString(s) {
		return nil, false
	}
	var words []string
	var word strings.Builder
	var quote rune
	started := false
	finish := func() {
		if started {
			words = append(words, word.String())
			word.Reset()
			started = false
		}
	}
scan:
	for _, r := range s {
		switch {
		case r == 0 || r == '\\' || r == '$' && quote != '\'':
			return nil, false
		case quote != 0:
			if r == quote {
				quote = 0
			} else {
				word.WriteRune(r)
			}
		case r == '\'' || r == '"':
			quote = r
			started = true
		case r == '#' && !started:
			break scan
		case r == ' ' || r >= '\t' && r <= '\r':
			finish()
			if len(words) > maxSplitWords {
				return nil, false
			}
		default:
			started = true
			word.WriteRune(r)
		}
	}
	finish()
	return words, quote == 0 && len(words) > 0 && len(words) <= maxSplitWords && words[0] != ""
}
