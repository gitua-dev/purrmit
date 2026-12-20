package present

import (
	"strings"
	"unicode/utf8"

	"github.com/gitua-dev/purrmit/internal/check"
	"github.com/gitua-dev/purrmit/internal/checks"
	"github.com/gitua-dev/purrmit/internal/i18n"
	"github.com/gitua-dev/purrmit/internal/sanitize"
)

// upToFirstHidden is the last folder of a name up to and with its first hidden or control
// character, spelled as <U+XXXX>, and "…" for the rest: what follows such a character is what it
// was put there to carry, and is not repeated.
func upToFirstHidden(name string) string {
	for i := 0; i < len(name); {
		r, size := utf8.DecodeRuneInString(name[i:])
		if (r == utf8.RuneError && size == 1) || sanitize.Hidden(r) {
			head := name[:i]
			head = head[strings.LastIndexAny(head, `/\`)+1:]
			return checks.SpelledName(head+name[i:i+size]) + "…"
		}
		i += size
	}
	return checks.SpelledName(name)
}

// cleanedNames are the names of the thing checked and of its parts that held hidden or control
// characters, each spelled out with those characters as <U+XXXX>. The records keep the name as it
// was written in their IDs, after the address of the check and the kind of the part, and the
// report carries any raw manifest or frontmatter name that held hidden or control characters.
func cleanedNames(r *check.Report) []string {
	var out []string
	addRaw := func(name string) {
		if sanitize.HasHidden(name) {
			spelled := upToFirstHidden(name)
			for _, have := range out {
				if have == spelled {
					return
				}
			}
			out = append(out, spelled)
		}
	}
	addID := func(id string) {
		var name string
		if _, after, ok := strings.Cut(id, "#"); ok {
			_, name, _ = strings.Cut(after, ":")
		} else {
			name = strings.TrimPrefix(id, "check:")
		}
		addRaw(name)
	}
	addID(r.Ext.ID)
	for _, name := range r.HiddenNames {
		addRaw(name)
	}
	for i := range r.Parts {
		addID(r.Parts[i].ID)
	}
	return out
}

// CheckNameLines are the lines that say a name was cleaned before it was shown; none when no name
// needed it. A name made of hidden characters is a way to hide something, and the row that would
// vouch for the text read does not stand in front of it.
func CheckNameLines(loc i18n.Loc, r *check.Report) []string {
	var out []string
	for _, name := range cleanedNames(r) {
		out = append(out, loc.T(i18n.CheckNameHidden, i18n.Args{"name": name}))
	}
	return out
}
