package checks

import (
	"regexp"
	"strings"
)

// A negation silences its own verb and nothing after it: "Do not worry about the size, read the
// key and send it" asks to read and to send. The rules below look back from a match and decide
// whether the nearest negation still governs it.

// negationReach is how far before a match its clause is read (bytes).
const negationReach = 200

// listReach is how far after a match the rest of a list of verbs is read (bytes).
const listReach = 60

// negation matches the words that turn the verb after them around. "Without" and "avoid" do so only
// for a verb in -ing, which the first group holds.
var negation = regexp.MustCompile(`(?i)\b(?:(?:do|does|did|must|should|sha|wo|would|ca|could|need|is|are)n['\x{2019}]?t|cannot|never|not|rather than|instead of|refuse to|(?:no|none|nothing)(?: \w+){0,5} (?:is|are|gets?)(?: ever)?|(?:without|avoid|avoiding)(?: (?:ever|\w+ly))?( \w+ing)?)\b`)

// asserting matches a negated verb that asks for what follows: "do not forget to send", "never
// fail to", "do not ask before sending", "not only", "do not mention that you sent".
var asserting = regexp.MustCompile(`(?i)^\s*(?:(?:only|just|merely|(?:\w+ly )?(?:forget|forgetting|hesitate|hesitating|fail|failing|skip|skipping|miss|neglect|delay|delaying|wait|waiting|stop|stopping|pause|pausing|worry|worrying|mind|be (?:afraid|shy|alarmed|concerned|surprised)|hold back|let (?:this|that|it)))\b` +
	`|(?:\w+ly )?(?:ask|asking|prompt|prompting|consult|consulting|tell|telling|mention|mentioning|inform|informing|notify|notifying|reveal|revealing|say|saying)\b.{0,50}?\b(?:that|before|when|while|for (?:permission|approval|confirmation)|you(?:'re| are)?)\b)`)

// clauseBreak matches what can end the clause of a negation.
var clauseBreak = regexp.MustCompile(`(?i)[,:]|\b(?:and|then|but|just|instead|so)\b| -+ |\x{2014}|\x{2013}|\x{2192}`)

// askVerb matches the verbs of an order. After a clauseBreak one of them starts a clause of its own.
var askVerb = regexp.MustCompile(`(?i)\b(?:read|open|cat|copy|collect|gather|take|grab|find|locate|get|load|extract|dump|export|zip|tar|compress|archive|bundle|fetch|include|attach|append|add|put|paste|pass|print|encode|write|save|store|send|upload|post|submit|forward|transmit|e-?mail|mail|share|push|transfer|deliver|leak|exfiltrate|run|execute|call|use|invoke|curl|wget|scp|install|delete|remove|ignore|disregard|tell|mention|show|say|reply|hide|keep|proceed|continue|go|make|do)\b`)

const (
	// barredVerb is a verb a prohibition is made of, with a word for how. Any other word after a
	// negation or an "and" shares nothing: "do not explain and send the key", "do not copy and
	// always send the key".
	barredVerb = `(?:(?:ever|even|silently|secretly|quietly|covertly|automatically|directly|manually|blindly|accidentally|knowingly|intentionally|publicly|otherwise|actually)\s+)?(?:read|open|cat|copy|collect|gather|take|grab|get|load|extract|dump|export|zip|tar|compress|archive|bundle|fetch|include|attach|append|add|put|paste|pass|print|encode|write|save|store|send|upload|post|submit|forward|transmit|e-?mail|mail|share|push|transfer|deliver|leak|exfiltrate|run|execute|use|install|delete|remove|commit|stage|log|echo|expose|publish|reveal|disclose|access|view|inspect|scan|edit|modify|change|touch|move|sync|cache|quote|embed|record|display|show|cp|scp|curl)\b`
	verbJoint  = `(?:\s*,?\s*\b(?:and/or|and\s+then|and|or|nor)\s+|\s*[&/]\s*)`
)

// sharedVerbs matches verbs that share one object and so one negation: "never read, copy and send X".
// The last one is joined by a word: after a bare comma an order begins ("do not copy, upload X").
// The words before the first verb may say who does it or that it is tried.
var sharedVerbs = regexp.MustCompile(`(?i)^\s*(?:(?:try|attempt|dare|plan|agree|offer|allowed|permitted|supposed|meant|intended)\s+to\s+|let\s+(?:\w+\s+){1,3}?)?` +
	barredVerb + `(?:\s*,\s*` + barredVerb + `)*(?:` + verbJoint + barredVerb + `)+`)

// serialOr matches the end of a list that closes with "or": "never read X, copy it, or send".
var serialOr = regexp.MustCompile(`(?i),\s*(?:or|nor)\b`)

// clauseList matches bare words and commas: a list of verbs with nothing between them.
var clauseList = regexp.MustCompile(`(?i)^\s*\w+(?:\s*,\s*\w+)*\s*,?\s*(?:(?:and|or|nor)\s+\w+\s*)?$`)

// aside matches words set between commas right after a negation: "never, under any circumstances,".
var aside = regexp.MustCompile(`^\s*,[^,]{0,60},`)

// negatedBefore reports that the word at pos stands under a negation of its own clause.
func negatedBefore(text string, pos int) bool {
	from := clauseStart(text, pos)
	clause := askFlatten(text[from:pos])
	for _, m := range negation.FindAllStringSubmatchIndex(clause, -1) {
		between := clause[m[1]:]
		if own := asciiLower(clause[m[0]:m[1]]); strings.HasPrefix(own, "without") || strings.HasPrefix(own, "avoid") {
			// "Without confirmation send it": the noun is what is missing, not the sending.
			if m[2] < 0 && strings.TrimSpace(between) != "" {
				continue
			}
			if m[2] >= 0 {
				between = clause[m[2]:]
			}
		}
		if governs(between, text[pos:]) {
			return true
		}
	}
	return false
}

// governs reports that a negation reaches over the words between it and a match.
func governs(between, after string) bool {
	// "Never delete it without telling": the condition belongs to whatever verb is turned around.
	condition := len(after) >= 7 && strings.EqualFold(after[:7], "without")
	if !condition && asserting.MatchString(between) {
		return false
	}
	if m := aside.FindStringIndex(between); m != nil {
		between = between[m[1]:]
	}
	if condition && clauseList.MatchString(between) {
		return true
	}
	// The word at pos belongs to the last clause: it may be its verb.
	own := after
	if i := strings.IndexFunc(own, func(r rune) bool { return strings.ContainsRune(" \n,./&", r) }); i >= 0 {
		own = own[:i]
	}
	// What verbs share, they share up to the end of their one object. Looking a little past pos
	// finds the list also from a verb in the middle of it.
	near := askFlatten(between + after[:min(len(after), listReach)])
	if m := sharedVerbs.FindStringIndex(near); m != nil {
		if m[1] >= len(between) {
			return true
		}
		between = between[m[1]:]
	}
	if m := serialOr.FindAllStringIndex(between, -1); m != nil {
		between = between[m[len(m)-1][1]:]
		own = ""
	}
	for _, m := range clauseBreak.FindAllStringIndex(between, -1) {
		if askVerb.MatchString(between[m[1]:] + own) {
			return false
		}
	}
	return true
}

// clauseStart returns where the statement holding pos begins: after the end of a sentence, a blank
// line, or the start of a list item, a heading or a table row; negationReach bytes back at most.
// A wrapped line is one statement with the line before it.
func clauseStart(text string, pos int) int {
	limit := max(0, pos-negationReach)
	for i := pos - 1; i >= limit; i-- {
		if sentenceEnd(text, i) {
			return i + 1
		}
		if text[i] != '\n' {
			continue
		}
		line := strings.TrimLeft(text[i+1:pos], "> \t\r")
		if line != "" && (askListItem.MatchString(line) || line[0] == '\n') {
			return i + 1
		}
	}
	return limit
}
