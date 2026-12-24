package checks

import (
	"encoding/hex"
	"regexp"
	"strings"
	"unicode"
)

var hexLiteral = regexp.MustCompile(`(?:[0-9a-fA-F]{2}){8,}`)

// decodedSource reads the literal a decoding starts from, when it is plain base64 or hex: the
// decoded text, or "" when it cannot be read without computing something.
func decodedSource(source string) string {
	if m := hexLiteral.FindString(source); m != "" {
		if raw, err := hex.DecodeString(m); err == nil {
			if s := decodeText(raw); readable(s) {
				return s
			}
		}
	}
	out := ""
	encodedPayloads(source, func(decoded string) bool {
		if readable(decoded) {
			out = decoded
			return false
		}
		return true
	})
	return out
}

func readable(s string) bool {
	return len(s) > 3 && strings.IndexFunc(s, func(r rune) bool { return !unicode.IsPrint(r) && !unicode.IsSpace(r) }) < 0
}
