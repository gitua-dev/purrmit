package checks

import (
	"strings"

	"github.com/gitua-dev/purrmit/internal/secrets"
)

// A key is one run of characters even when it holds slashes: base64 has "/" in its alphabet, so
// about every second key of 40 characters is cut into pieces by whoever reads it as a path. The
// pieces are judged together here.

// minSplitKey is the length from which pieces between slashes are judged as one key.
const minSplitKey = 28

// minHexKey is the length from which a run of hex digits is a key or a digest, never a word.
const minHexKey = minSecretLength

// maskParts hides the parts of an argument or of a path that look like a key: a piece between
// slashes of either kind, and a key that holds slashes itself.
func maskParts(s string) string { return maskPieces(s, looksLikeKey) }

// maskPieces hides every key that holds slashes, and each single piece that isKey takes for one.
func maskPieces(s string, isKey func(string) bool) string {
	type piece struct{ start, end int }
	var pieces []piece
	start := 0
	for i := 0; i <= len(s); i++ {
		if i < len(s) && s[i] != '/' && s[i] != '\\' {
			continue
		}
		pieces = append(pieces, piece{start, i})
		start = i + 1
	}
	text := func(i int) string { return s[pieces[i].start:pieces[i].end] }
	var b strings.Builder
	write := func(i int, part string) {
		if i > 0 {
			b.WriteByte(s[pieces[i].start-1])
		}
		b.WriteString(part)
	}
	single := func(from, to int) {
		for i := from; i < to; i++ {
			part := text(i)
			if isKey(part) {
				part = secrets.Mask
			}
			write(i, part)
		}
	}
	for i := 0; i < len(pieces); {
		// The row of pieces from here that can be one key; it is judged once, as a whole.
		end := i
		for end < len(pieces) && base64Piece(text(end)) && (end == i || s[pieces[end].start-1] == '/') {
			end++
		}
		if end == i {
			single(i, i+1)
			i++
			continue
		}
		// Plain words at the ends of the row are folders beside the key, not a part of it.
		first, last := i, end
		for first < last && plainPiece(text(first)) {
			first++
		}
		for last > first && plainPiece(text(last-1)) {
			last--
		}
		if last-first > 1 && splitKey(s[pieces[first].start:pieces[last-1].end]) {
			single(i, first)
			write(first, secrets.Mask)
			single(last, end)
		} else {
			single(i, end)
		}
		i = end
	}
	return b.String()
}

// maskSlashedKey hides a key with slashes in it that is a whole word, or all of a word after a
// name (`FOO=…`, `x-id:…`). Read as an address, the part before its first slash would be a host.
func maskSlashedKey(v string) string {
	i := strings.LastIndexAny(strings.TrimRight(v, "="), "=:,;") + 1
	for _, piece := range strings.Split(v[i:], "/") {
		if !base64Piece(piece) {
			return v
		}
	}
	// A single piece is judged later, with what stands before it: the number of a bot belongs to
	// its key, "@sha256:" makes a digest of what follows.
	return v[:i] + maskPieces(v[i:], func(string) bool { return false })
}

// base64Piece reports a piece written only with the characters of base64 (an empty one too: two
// slashes can stand side by side in a key).
func base64Piece(s string) bool {
	for _, c := range []byte(strings.TrimRight(s, "=")) {
		if !isAlnum(c) && c != '+' {
			return false
		}
	}
	return true
}

// plainPiece reports a piece that reads as a word: "hook", "Users", "2026".
func plainPiece(s string) bool {
	switches, _ := kindSwitches(s)
	return switches == 0
}

// splitKeyShare is nameSwitchShare for pieces joined by slashes: folders and file names written
// with the characters of base64 alone change their kind far less often.
const splitKeyShare = 0.2

// splitKey reports whether pieces joined by slashes are one random run.
func splitKey(s string) bool {
	switches, chars := kindSwitches(s)
	return len(s) >= minSplitKey && entropy(s) >= minSecretEntropy && float64(switches) >= splitKeyShare*float64(chars)
}

// hexKey reports a run of hex digits as long as a key, letters and digits both in it.
func hexKey(s string) bool {
	if len(s) < minHexKey {
		return false
	}
	letters, digits := false, false
	for _, c := range []byte(s) {
		switch {
		case c >= '0' && c <= '9':
			digits = true
		case c >= 'a' && c <= 'f', c >= 'A' && c <= 'F':
			letters = true
		default:
			return false
		}
	}
	return letters && digits
}

// Words hold vowels at nearly every second or third letter, and rarely more than five consonants
// in a row; random letters hold one vowel in four or five.
const (
	minUnreadable     = 20
	maxVowelShare     = 0.27
	maxConsonantsLine = 7
)

// unreadableRun reports a long run of letters and digits without any separator that cannot be
// read as words. It finds the keys the change of kinds does not: those of one case only.
func unreadableRun(s string) bool {
	s = strings.TrimRight(s, "=")
	if len(s) < minUnreadable {
		return false
	}
	letters, vowels, line, longest := 0, 0, 0, 0
	for _, c := range []byte(s) {
		if !isAlnum(c) {
			return false
		}
		if c >= '0' && c <= '9' {
			line = 0
			continue
		}
		letters++
		if strings.IndexByte("aeiouyAEIOUY", c) >= 0 {
			vowels++
			line = 0
			continue
		}
		line++
		longest = max(longest, line)
	}
	if letters < minUnreadable*3/5 || entropy(strings.ToLower(s)) < minSecretEntropy {
		return false
	}
	return float64(vowels) < maxVowelShare*float64(letters) || longest >= maxConsonantsLine
}

func isAlnum(c byte) bool {
	return c >= '0' && c <= '9' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z'
}
