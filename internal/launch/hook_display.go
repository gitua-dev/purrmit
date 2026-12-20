package launch

import (
	"regexp"
	"strings"
)

var simpleSubstitution = regexp.MustCompile(`^\$\(([A-Za-z0-9_][A-Za-z0-9_.-]*)\)$`)

// substitutionName recognizes a standalone $(program) in an unquoted or double-quoted word.
// It only supplies a name for a line whose original program reader found no program.
func substitutionName(line string) string {
	comment, end := false, 0
	for _, word := range Words(line) {
		raw := line[word.Start:word.End]
		if comment && strings.ContainsRune(line[end:word.Start], '\n') {
			comment = false
		}
		end = word.End
		comment = comment || strings.HasPrefix(raw, "#")
		if comment {
			continue
		}
		if len(raw) >= 2 && raw[0] == '"' && raw[len(raw)-1] == '"' {
			raw = raw[1 : len(raw)-1]
		}
		if match := simpleSubstitution.FindStringSubmatch(raw); match != nil && !neverProgram(match[1]) {
			return match[1]
		}
	}
	return ""
}
