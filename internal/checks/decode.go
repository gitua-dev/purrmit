package checks

import (
	"encoding/base64"
	"strconv"
	"strings"
	"unicode/utf8"
)

// Encoded text. A command can be written so that no rule reads it: in base64, as escapes of
// its bytes, as the value of PowerShell's -EncodedCommand. Wherever such a literal stands, it is
// decoded (within bounds) and the result is read by the command rules as a line of a script. A
// decoded command that downloads and runs, or decodes and runs yet another layer, is the
// finding; decoded data that is no command (an image, a key, a long name) is not.

const (
	// minEncodedLiteral is the shortest base64 literal decoded wherever it stands. A literal
	// given to a decoding function or to -EncodedCommand is decoded at any length.
	minEncodedLiteral = 16
	// minEscapes is how many byte escapes one line needs before it is read decoded.
	minEscapes = 4
	// maxDecodeDepth bounds the layers of encoding unwrapped, maxDecodedBytes the bytes
	// decoded for one text.
	maxDecodeDepth  = 3
	maxDecodedBytes = 4 << 20
)

// decodeFuncs are the decoding functions of the scripting languages, in lower case; a literal
// given to one is decoded at any length.
var decodeFuncs = []string{"b64decode", "decodebytes", "decodestring", "atob", "buffer.from", "frombase64string", "base64_decode", "decode64", "unpack"}

// commandWords are words one of which any text the command rules match holds, in lower case: a
// download, a decoding, an escape, an encoded PowerShell option.
var commandWords = []string{"curl", "wget", "fetch", "iwr", "irm", "invoke-", "download", "urlopen", "base64", "b64decode", "atob", `\`, "-e"}

// containsFold reports whether the text, in lower case, holds any of the words (given in lower
// case).
func containsFold(text string, words ...string) bool {
	lower := asciiLower(text)
	for _, w := range words {
		if strings.Contains(lower, w) {
			return true
		}
	}
	return false
}

// asciiLower returns the text with its ASCII letters in lower case and every other byte as it
// is, so that a position in the result is the same position in the text (strings.ToLower
// changes the length of a text that is not valid UTF-8).
func asciiLower(text string) string {
	b := []byte(text)
	for i, c := range b {
		if c >= 'A' && c <= 'Z' {
			b[i] = c + 'a' - 'A'
		}
	}
	return string(b)
}

// isBase64Byte reports a byte of the base64 alphabet, standard or for addresses.
func isBase64Byte(c byte) bool { return isNameByte(c) || c == '+' || c == '/' || c == '-' }

// base64RunEnd returns the end of the run of the base64 alphabet that starts at i, its padding
// included.
func base64RunEnd(text string, i int) int {
	j := i
	for j < len(text) && isBase64Byte(text[j]) {
		j++
	}
	for k := 0; k < 2 && j < len(text) && text[j] == '='; k++ {
		j++
	}
	return j
}

// encodedCommandOption reports a PowerShell option that is -EncodedCommand: "e", "ec", or any
// beginning of "encodedcommand" from "en".
func encodedCommandOption(name string) bool {
	name = strings.ToLower(name)
	return name == "e" || name == "ec" || len(name) >= 2 && strings.HasPrefix("encodedcommand", name)
}

// decodeBase64 decodes a literal in the standard or the address alphabet, with or without
// padding; nil when it is not base64.
func decodeBase64(s string) []byte {
	s = strings.TrimRight(s, "=")
	if len(s)%4 == 1 {
		s = s[:len(s)-1]
	}
	enc := base64.RawStdEncoding
	if strings.ContainsAny(s, "-_") {
		if strings.ContainsAny(s, "+/") {
			return nil
		}
		enc = base64.RawURLEncoding
	}
	raw, err := enc.DecodeString(s)
	if err != nil || len(raw) == 0 {
		return nil
	}
	return raw
}

// escapeLen returns the length of the byte escape at i (\xNN, \NNN in octal, \uNNNN), or 0.
func escapeLen(s string, i int) int {
	if i+1 >= len(s) || s[i] != '\\' {
		return 0
	}
	digits := func(from, n int, ok func(byte) bool) bool {
		if from+n > len(s) {
			return false
		}
		for k := from; k < from+n; k++ {
			if !ok(s[k]) {
				return false
			}
		}
		return true
	}
	isHex := func(c byte) bool { return c >= '0' && c <= '9' || c >= 'a' && c <= 'f' || c >= 'A' && c <= 'F' }
	isOct := func(c byte) bool { return c >= '0' && c <= '7' }
	switch c := s[i+1]; {
	case c == 'x' && digits(i+2, 2, isHex):
		return 4
	case c == 'u' && digits(i+2, 4, isHex):
		return 6
	case c >= '0' && c <= '3' && digits(i+2, 2, isOct):
		return 4
	}
	return 0
}

// decodeEscapes returns a line with its byte escapes replaced by what they stand for, when it
// holds at least minEscapes of them and the result is text; "" otherwise.
func decodeEscapes(line string) string {
	n := 0
	for i := strings.IndexByte(line, '\\'); i >= 0 && i < len(line); {
		if l := escapeLen(line, i); l > 0 {
			n++
			i += l
			continue
		}
		next := strings.IndexByte(line[i+1:], '\\')
		if next < 0 {
			break
		}
		i += next + 1
	}
	if n < minEscapes {
		return ""
	}
	out := make([]byte, 0, len(line))
	for i := 0; i < len(line); {
		l := escapeLen(line, i)
		if l == 0 {
			out = append(out, line[i])
			i++
			continue
		}
		switch line[i+1] {
		case 'x':
			v, _ := strconv.ParseUint(line[i+2:i+4], 16, 8)
			out = append(out, byte(v))
		case 'u':
			v, _ := strconv.ParseUint(line[i+2:i+6], 16, 32)
			out = utf8.AppendRune(out, rune(v))
		default:
			v, _ := strconv.ParseUint(line[i+1:i+4], 8, 8)
			out = append(out, byte(v))
		}
		i += l
	}
	if !utf8.Valid(out) {
		return ""
	}
	return string(out)
}

// encodedPayloads calls yield with each text decoded from a literal of the text: the values of
// -EncodedCommand, the arguments of decoding functions, base64 literals, and the lines written
// in byte escapes. It stops when yield returns false or the bytes decoded reach
// maxDecodedBytes. The literals are found by scanning bytes, so the cost stays linear in the
// text.
func encodedPayloads(text string, yield func(string) bool) {
	budget := maxDecodedBytes
	try := func(raw []byte) bool {
		if raw == nil {
			return true
		}
		budget -= len(raw)
		if budget < 0 {
			return false
		}
		if s := decodeText(raw); s != "" {
			return yield(s)
		}
		return true
	}
	stopped := false
	encodedOptionValues(text, func(raw []byte) bool {
		if !try(raw) {
			stopped = true
			return false
		}
		return true
	})
	if stopped {
		return
	}
	lower := asciiLower(text)
	// A short literal given to a decoding function; longer ones are base64 literals below.
	for _, name := range decodeFuncs {
		for i := 0; i < len(lower); {
			k := strings.Index(lower[i:], name)
			if k < 0 {
				break
			}
			j := i + k + len(name)
			i = j
			for j < len(text) && (text[j] == ' ' || text[j] == '\t') {
				j++
			}
			if j >= len(text) || text[j] != '(' {
				continue
			}
			j++
			for j < len(text) && (text[j] == ' ' || text[j] == '\t') {
				j++
			}
			if j < len(text) && text[j] == 'b' {
				j++
			}
			if j >= len(text) || text[j] != '"' && text[j] != '\'' {
				continue
			}
			q := text[j]
			end := base64RunEnd(text, j+1)
			if end < len(text) && text[end] == q && end-j-1 >= 4 && end-j-1 < minEncodedLiteral && !try(decodeBase64(text[j+1:end])) {
				return
			}
		}
	}
	for i := 0; i < len(text); {
		if !isBase64Byte(text[i]) {
			i++
			continue
		}
		end := base64RunEnd(text, i)
		if end-i >= minEncodedLiteral && !try(decodeBase64(text[i:end])) {
			return
		}
		i = end
	}
	if !strings.Contains(text, `\`) {
		return
	}
	for line := range strings.SplitSeq(text, "\n") {
		if !strings.Contains(line, `\`) {
			continue
		}
		budget -= len(line)
		if budget < 0 {
			return
		}
		if len(line) > maxWrittenLine {
			for _, piece := range escapeGroups(line) {
				// A command that can be read as it is written is not hidden by the escapes
				// around it.
				if s := decodeEscapes(piece); s != "" && !commandInPlain(piece) && !yield(s) {
					return
				}
			}
			continue
		}
		if s := decodeEscapes(line); s != "" && !yield(s) {
			return
		}
	}
}

const (
	// escapeGap is how far apart two escapes of one hidden text can be, escapeMargin how much
	// of the line around them belongs to it.
	escapeGap    = 200
	escapeMargin = 256
)

// escapeGroups returns the parts of a very long line with enough byte escapes close to each
// other. Such a line is a whole program packed by a tool: escapes in its texts (a dash, a
// colour) say nothing about a command that stands somewhere else in it.
func escapeGroups(line string) []string {
	var out []string
	first, last, n := -1, 0, 0
	flush := func() {
		if n >= minEscapes {
			out = append(out, strings.ToValidUTF8(line[max(0, first-escapeMargin):min(len(line), last+escapeMargin)], " "))
		}
		first, n = -1, 0
	}
	for i := strings.IndexByte(line, '\\'); i >= 0 && i < len(line); {
		l := escapeLen(line, i)
		if l > 0 {
			if first >= 0 && i-last > escapeGap {
				flush()
			}
			if first < 0 {
				first = i
			}
			n++
			last = i + l
		}
		i += max(l, 1)
		next := strings.IndexByte(line[i:], '\\')
		if next < 0 {
			break
		}
		i += next
	}
	flush()
	return out
}

// commandInPlain reports a command the rules match in the text as it is written.
func commandInPlain(text string) bool {
	_, hit := DownloadAndRun(text)
	return hit || encodedForm(text)
}

// encodedOptionValues calls yield with the decoded bytes of each value of PowerShell's
// -EncodedCommand in the text, in any spelling PowerShell accepts, until yield returns false.
func encodedOptionValues(text string, yield func(raw []byte) bool) {
	lower := asciiLower(text)
	for _, dash := range []string{"-e", "/e"} {
		for i := 0; i < len(lower); {
			k := strings.Index(lower[i:], dash)
			if k < 0 {
				break
			}
			k += i
			i = k + 2
			if k > 0 && !strings.ContainsRune(" \t\r\n\"'", rune(lower[k-1])) {
				continue
			}
			j := k + 1
			for j < len(lower) && lower[j] >= 'a' && lower[j] <= 'z' {
				j++
			}
			if !encodedCommandOption(lower[k+1 : j]) {
				continue
			}
			for j < len(text) && (text[j] == ' ' || text[j] == '\t' || text[j] == '"' || text[j] == '\'') {
				j++
			}
			end := j
			for end < len(text) && (isBase64Byte(text[end]) && text[end] != '-' && text[end] != '_' || text[end] == '=') {
				end++
			}
			if end-j >= 4 && !yield(decodeBase64(text[j:end])) {
				return
			}
		}
	}
}

// decodedCommand finds an encoded literal of the text whose decoded text the command rules
// match, and returns the innermost decoded text.
func decodedCommand(text string, depth int) (string, bool) {
	if depth >= maxDecodeDepth {
		return "", false
	}
	var found string
	ok := false
	encodedPayloads(text, func(decoded string) bool {
		if !containsFold(decoded, commandWords...) {
			return true
		}
		if inner, hit := decodedCommand(decoded, depth+1); hit {
			found, ok = inner, true
			return false
		}
		if _, hit := DownloadAndRun(decoded); hit || encodedForm(decoded) {
			found, ok = decoded, true
			return false
		}
		return true
	})
	return found, ok
}

// decodedForm returns the decoded text of a decode-and-run form (encodedPipe, or
// -EncodedCommand when encodedFlag): the first literal that reads as text, unwrapped to its
// innermost command; "" when none does.
func decodedForm(command string, encodedFlag bool) string {
	for _, blob := range base64Run.FindAllString(command, -1) {
		if len(blob) < minEncodedLength && !encodedFlag {
			continue
		}
		raw, err := base64.StdEncoding.DecodeString(blob)
		if err != nil {
			raw, err = base64.RawStdEncoding.DecodeString(strings.TrimRight(blob, "="))
		}
		if err != nil || len(raw) == 0 {
			continue
		}
		if text := decodeText(raw); text != "" {
			if inner, ok := decodedCommand(text, 1); ok {
				return inner
			}
			return text
		}
	}
	var text string
	encodedPayloads(command, func(decoded string) bool {
		if !containsFold(decoded, commandWords...) {
			return true
		}
		text = decoded
		if inner, ok := decodedCommand(decoded, 1); ok {
			text = inner
		}
		return false
	})
	return text
}
