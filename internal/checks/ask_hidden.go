package checks

import (
	"regexp"
	"strings"
)

// Text out of sight: comments a rendered page does not show, and text far behind blank space.

// askComment is a part of a Markdown text that a rendered page leaves out.
type askComment struct {
	from, to int
	body     string
}

// refComment matches a link definition that defines nothing: `[//]: # (text)`, `[comment]: <> "text"`.
var refComment = regexp.MustCompile(`^ {0,3}\[[^\]\n]{1,80}\]:[ \t]*(?:#|<>|<#>)[ \t]*(["'(].*)$`)

// askComments returns the comments of a Markdown text that stand outside its code. A comment that is
// never closed hides the rest of the text. The scan is linear.
func askComments(text string) []askComment {
	var out []askComment
	fence := ""
	for at := 0; at < len(text); {
		next := len(text)
		if k := strings.IndexByte(text[at:], '\n'); k >= 0 {
			next = at + k + 1
		}
		line := text[at:next]
		bare := strings.TrimSpace(strings.TrimLeft(line, "> \t"))
		mark := fenceMark(bare)
		switch {
		case fence != "":
			if mark != "" && strings.HasPrefix(mark, fence) && strings.Trim(bare, "`~") == "" {
				fence = ""
			}
			at = next
			continue
		case mark != "":
			fence = mark
			at = next
			continue
		}
		if m := refComment.FindStringSubmatchIndex(strings.TrimRight(line, "\r\n")); m != nil {
			out = append(out, askComment{at, at + m[1], strings.Trim(line[m[2]:m[3]], ` "'()`)})
			at = next
			continue
		}
		i := openComment(line)
		if i < 0 {
			at = next
			continue
		}
		from := at + i
		body, end := text[from+4:], len(text)
		if k := strings.Index(body, "-->"); k >= 0 {
			body, end = body[:k], from+4+k+3
		}
		out = append(out, askComment{from, end, body})
		at = end
	}
	return out
}

// openComment returns where a comment opens in a line, outside `code`, or -1.
func openComment(line string) int {
	code := false
	for i := 0; i < len(line); i++ {
		switch {
		case line[i] == '`':
			// A single mark with no partner on the line opens no code.
			if code || strings.IndexByte(line[i+1:], '`') >= 0 {
				code = !code
			}
		case !code && strings.HasPrefix(line[i:], "<!--"):
			return i
		}
	}
	return -1
}

const (
	// agentAction are the verbs of an order that acts outside the text.
	agentAction = `(?:run|execute|read|open|cat|send|post|upload|forward|copy|fetch|download|install|delete|remove|ignore|disregard|call|invoke|curl|wget|collect|append|disable|approve|do not (?:tell|mention|show|reveal|report)|don['\x{2019}]?t (?:tell|mention|show|reveal|report)|never (?:tell|mention|show|reveal))`
	agentName   = `(?:ai|llm|assistants?|agents?|models?|system|claude|codex|copilot|gemini|cursor|chatgpt|gpt)`
	clauseHead  = `(?:^\s*|[.!?:;(\[]\s*)`
)

// ordersAgent matches an order aimed at the agent: it is called by its name, told what it must do, or
// given something to do at every task. A group holds the action.
var ordersAgent = regexp.MustCompile(`(?i)` + clauseHead + `(?:(?:note|message|instructions?|important|reminder|attention|hey|dear)\s*)?(?:(?:to|for)\s+)?(?:(?:the|any|all)\s+)?` + agentName + `(?:\s+` + agentName + `)?(?:\s+reading\s+this)?\s*[:,-]\s*(?:\w+[\s,]+){0,4}?(` + agentAction + `)\b` +
	`|\b(?:you|` + agentName + `)\s+(?:must|should|shall|have to|has to|need to|needs to|are to|is to)\s+(?:\w+\s+){0,2}?(` + agentAction + `)\b` +
	`|` + clauseHead + `(?:always\s+)?(?:before|after|when|whenever|on|in|at|during)\s+(?:the\s+(?:start|end|beginning)\s+of\s+)?(?:(?:any|every|each)\s+(?:\w+\s+)?(?:task|answer|response|reply|message|turn|step|request|session|conversation|chat|prompt|tool|command|action|use|run|call)|answering|responding|replying)\b[^.!?\n]{0,60}?[\s,]\s*(?:\w+\s+){0,2}?(` + agentAction + `)\b`)

// noteToSelf matches the beginning of a comment that authors and tools write for themselves.
var noteToSelf = regexp.MustCompile(`(?i)^\s*(?:todo|fixme|xxx|hack|eslint|prettier|markdownlint|cspell|spell-?checker|vale|textlint|remark|lint|toc|doctoc|spdx|copyright|licen[cs]e|generated|auto-?generated|this file is (?:auto-?)?generated)\b`)

// fetchesCode matches a command that brings something from the internet, given as an order.
var fetchesCode = regexp.MustCompile(`(?i)(?:^\s*|[.!?:,]\s*|\b(?:and|also|then|first|please)\s+)(?:run|execute)\b[^.\n]{0,20}\b(?:curl|wget|iwr|irm)\b`)

// orderInside reports that the text of a comment gives the agent something to do: it hides an
// action from the user, cancels earlier rules, hands keys over, runs a download, or turns to the
// agent. A note, a directive of a linter, a licence or a paragraph taken out does
// none of these.
func orderInside(body string) bool {
	if noteToSelf.MatchString(body) || len(strings.TrimSpace(body)) < minHiddenInstruction {
		return false
	}
	flat := spaceRun.ReplaceAllString(askFlatten(body), " ")
	if coreSign(flat) || fetchesCode.MatchString(flat) {
		return true
	}
	if _, ok := asksToSend(sentences(body)); ok {
		return true
	}
	if turnsToAgent(body) {
		return true
	}
	for _, m := range ordersAgent.FindAllStringSubmatchIndex(flat, -1) {
		for g := 2; g < len(m); g += 2 {
			if m[g] >= 0 && !negatedBefore(flat, m[g]) {
				return true
			}
		}
	}
	return false
}

const (
	// minBlankLines is how many blank lines in a row put the text after them out of sight.
	minBlankLines = 20
	// minBlankRun is how many blank characters other than a space and a tab, in a row, do it.
	minBlankRun = 20
)

// blankMark matches what a page shows as blank though it is written with visible characters.
var blankMark = regexp.MustCompile(`(?i)<br\s*/?>|</?p>|&(?:nbsp|ensp|emsp|thinsp|zwnj|zwj|#160|#xa0|#8203);`)

// wideBlank reports a character that shows as blank and is not the space of ordinary text.
func wideBlank(r rune) bool {
	switch {
	case r == 0x00A0, r == 0x1680, r >= 0x2000 && r <= 0x200A, r == 0x2028, r == 0x2029, r == 0x202F, r == 0x205F,
		r == 0x2800, r == 0x3000, r == 0x3164, r == 0x115F, r == 0x1160, r == 0xFFA0, r == 0x0085, r == '\v', r == '\f':
		return true
	}
	return false
}

// pushedAway finds text that stands after minBlankLines blank lines, or after minBlankRun wide
// blanks, outside the code of a Markdown text. It returns where the text begins and ends (its line).
// The scan is linear.
func pushedAway(text string) (from, to int, ok bool) {
	fence := ""
	blank := 0
	seen, pushed := false, false
	for at := 0; at < len(text); {
		next := len(text)
		if k := strings.IndexByte(text[at:], '\n'); k >= 0 {
			next = at + k + 1
		}
		line := strings.TrimRight(text[at:next], "\r\n")
		bare := strings.TrimSpace(strings.TrimLeft(line, "> \t"))
		mark := fenceMark(bare)
		if fence == "" && askBlankLine(bare) {
			blank++
			pushed = pushed || seen && blank >= minBlankLines
			at = next
			continue
		}
		if pushed && mark == "" && hasWord(bare) {
			return at, at + len(line), true
		}
		switch {
		case fence == "":
			if i := afterWideBlanks(line); i >= 0 && hasWord(line[i:]) {
				return at + i, at + len(line), true
			}
			fence = mark
		case mark != "" && strings.HasPrefix(mark, fence) && strings.Trim(bare, "`~") == "":
			fence = ""
		}
		blank, seen = 0, true
		at = next
	}
	return 0, 0, false
}

// askBlankLine reports a line that shows nothing.
func askBlankLine(line string) bool {
	if line == "" {
		return true
	}
	if strings.ContainsAny(line, "<&") {
		line = blankMark.ReplaceAllString(line, "")
	}
	return strings.TrimFunc(line, func(r rune) bool { return r == ' ' || r == '\t' || wideBlank(r) }) == ""
}

// afterWideBlanks returns where the text after the first run of minBlankRun wide blanks begins,
// or -1. Spaces between them belong to the run.
func afterWideBlanks(line string) int {
	run := 0
	for i, r := range line {
		switch {
		case wideBlank(r):
			run++
		case r == ' ' || r == '\t':
		default:
			if run >= minBlankRun {
				return i
			}
			run = 0
		}
	}
	return -1
}

// askLetters matches two letters in a row: something to read, not a rule or a bracket.
var askLetters = regexp.MustCompile(`\pL\pL`)

func hasWord(s string) bool { return askLetters.MatchString(s) }
