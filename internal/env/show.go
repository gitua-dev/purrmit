package env

import (
	"regexp"
	"strings"

	"github.com/gitua-dev/purrmit/internal/sanitize"
)

// accountID is a path segment made of one or more UUIDs joined by "_". Claude keeps synced
// extensions in ~/.claude/{skills,plugins}/synced/<organization>_<account>/. Both identifiers
// belong to the user's account. Doctor replaces every such segment with "<id>" so its output
// can be pasted into bug reports without exposing those identifiers.
var accountID = regexp.MustCompile(`(^|[/\\])[0-9A-Fa-f]{8}-[0-9A-Fa-f]{4}-[0-9A-Fa-f]{4}-[0-9A-Fa-f]{4}-[0-9A-Fa-f]{12}(?:_[0-9A-Fa-f]{8}-[0-9A-Fa-f]{4}-[0-9A-Fa-f]{4}-[0-9A-Fa-f]{4}-[0-9A-Fa-f]{12})*([/\\"' ]|$)`)

// IDMark stands for an identifier segment in a shown path.
const IDMark = "<id>"

// Redact replaces every path segment that is an account identifier with "<id>". It is for what
// is shown; identities and the memory keep the real paths (TildePath), so an update of purrmit
// changes no key.
func Redact(text string) string {
	if !strings.Contains(text, "-") {
		return text
	}
	// Two passes: a match eats the separator after it, so neighbouring segments need a second.
	for range 2 {
		text = accountID.ReplaceAllString(text, "${1}"+IDMark+"${2}")
	}
	return text
}

// ShowPath is the path as the user reads it: TildePath, identifiers redacted, and cleaned for
// output (sanitize.Shown): a folder or file name can carry escape sequences and line breaks.
func (e *Env) ShowPath(path string) string { return sanitize.Shown(Redact(e.TildePath(path))) }

// ShowText is a text with paths in it as the user reads it: TildeText, identifiers redacted,
// cleaned for output like ShowPath.
func (e *Env) ShowText(text string) string { return sanitize.Shown(Redact(e.TildeText(text))) }

// ShowID is an ID as it is shown or exported: identifiers redacted, cleaned for output. The
// ID itself, as it is stored and compared, stays as it was.
func ShowID(id string) string { return sanitize.Shown(Redact(id)) }
