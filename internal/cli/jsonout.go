package cli

import (
	"bytes"
	"encoding/json"

	"github.com/gitua-dev/purrmit/internal/sanitize"
)

// encodeJSON is the one encoder of the JSON purrmit prints. encoding/json escapes only the bytes
// below 0x20, so C1 controls, direction controls and other invisible characters of a name or a
// path would reach the reader as they are; here every string of the document, keys included,
// passes the same output boundary as the plain text (sanitize.Shown). The document keeps its
// field order and layout: only strings that need it are rewritten.
func encodeJSON(v any) ([]byte, error) {
	out, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return nil, err
	}
	return cleanJSONStrings(out), nil
}

// cleanJSONStrings rewrites every string literal of an encoded JSON document whose value
// sanitize.Shown changes. Text outside string literals is copied as it is.
func cleanJSONStrings(doc []byte) []byte {
	var b bytes.Buffer
	b.Grow(len(doc))
	for i := 0; i < len(doc); {
		if doc[i] != '"' {
			b.WriteByte(doc[i])
			i++
			continue
		}
		end := i + 1
		for end < len(doc) && doc[end] != '"' {
			if doc[end] == '\\' {
				end++
			}
			end++
		}
		if end >= len(doc) {
			// Not a document encoding/json would produce: nothing to rewrite.
			b.Write(doc[i:])
			break
		}
		literal := doc[i : end+1]
		i = end + 1
		var s string
		if json.Unmarshal(literal, &s) != nil {
			b.Write(literal)
			continue
		}
		clean := sanitize.Shown(s)
		if clean == s {
			b.Write(literal)
			continue
		}
		encoded, err := json.Marshal(clean)
		if err != nil {
			b.Write(literal)
			continue
		}
		b.Write(encoded)
	}
	return b.Bytes()
}
