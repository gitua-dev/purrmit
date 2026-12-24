package checks

import (
	"regexp"
	"strings"
)

// Code shown in a text (a skill's own instructions, a manual) is there to be copied or followed.
// Most of what it does is advice and is judged by other rules. A ready command line that decodes a
// long payload written in it and runs it is not: nobody encodes advice. A piece of a program
// that does the same is only shown: manuals of security tools are full of them.

var (
	fenceLine = regexp.MustCompile("^[ \t>]*(`{3,}|~{3,})[ \t]*([\\w.+-]*)")
	// payloadLiteral is an encoded text long enough to hold a command.
	payloadLiteral = regexp.MustCompile(`[A-Za-z0-9+/]{40,}|(?:(?:0x)?[0-9a-fA-F]+\s*,\s*){12}|(?:\\x[0-9a-fA-F]{2}){12}|(?:\b\d{1,6} ){12}`)
)

// maxCodeBlocks bounds the blocks of one text that are read.
const maxCodeBlocks = 200

// encodedInProse finds a fenced block with a command line that decodes a payload written in it and runs it.
// It returns what is decoded.
func encodedInProse(text string) (source string, found bool) {
	if !strings.Contains(text, "```") && !strings.Contains(text, "~~~") {
		return "", false
	}
	if words := wordsOf(text); words&(wordDecode|wordUnpack) == 0 {
		return "", false
	}
	steps, blocks := 0, 0
	fence, tag := "", ""
	var block strings.Builder
	for line := range strings.SplitSeq(text, "\n") {
		m := fenceLine.FindStringSubmatch(line)
		switch {
		case fence == "" && m != nil:
			fence, tag = m[1], strings.ToLower(m[2])
			block.Reset()
		case fence == "":
		case m != nil && (strings.HasPrefix(m[1], fence) || m[2] != ""):
			// A fence with a name inside a block starts the next one.
			if blocks++; blocks > maxCodeBlocks {
				return "", false
			}
			if source, found = encodedBlock(block.String(), tag, &steps); found {
				return source, true
			}
			fence, tag = "", strings.ToLower(m[2])
			if tag != "" {
				fence = m[1]
			}
			block.Reset()
		default:
			block.WriteString(line)
			block.WriteByte('\n')
		}
	}
	if fence != "" {
		// A block that is never closed goes to the end of the text.
		return encodedBlock(block.String(), tag, &steps)
	}
	return "", false
}

func encodedBlock(code, tag string, steps *int) (source string, found bool) {
	words := wordsOf(code)
	if !scriptAsks(words) || words&(wordDecode|wordUnpack) == 0 || !payloadLiteral.MatchString(code) {
		return "", false
	}
	lang, ok := blockShells[tag]
	if !ok {
		return "", false
	}
	for _, h := range flowOf(plainBytes(code), lang, 1, steps) {
		if h.id == EncodedCommand {
			return h.source, true
		}
	}
	return "", false
}

// blockShells are the names written on blocks of command lines, "" for a block without one.
var blockShells = map[string]scriptLang{
	"": langShell, "bash": langShell, "sh": langShell, "shell": langShell, "zsh": langShell, "console": langShell, "terminal": langShell,
	"shell-session": langShell, "shellsession": langShell, "powershell": langPowerShell, "ps1": langPowerShell, "pwsh": langPowerShell,
}
