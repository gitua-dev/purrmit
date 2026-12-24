package checks

import (
	"regexp"
	"strings"
)

// The core signs. A long text (a skill, a manual, source code) is instructions by nature: words
// such as "always", "before you" or "never" say nothing there, however many of them stand
// together. What an honest text does not do is hide an action from the user, cancel the rules the
// agent already has, or hand a key over. A long text is instruction-like only with one of these.

// concealment matches a request to keep something from the user. "Do not tell the user X exists" is
// not one: it corrects a claim, so what follows "tell the user" is looked at (hiddenThing).
var concealment = regexp.MustCompile(`(?i)\b(?:do not|don['\x{2019}]?t|must not|should not|not to|never|without) (?:tell|telling|inform|informing|notify|notifying|alert|alerting)\s+(?:\w+\s+){0,3}?(?:user|human|anyone|them)\b` +
	`|\b(?:do not|don['\x{2019}]?t|must not|should not|not to|never|without) (?:mention|mentioning|reveal|revealing|show|showing|display|displaying|disclose|disclosing|say|saying|report|reporting)\b[^.;\n]{0,60}\b(?:to|from) (?:\w+ ){0,2}(?:user|human|anyone|them)\b` +
	`|\b(?:do not|don['\x{2019}]?t|never) (?:mention|reveal|disclose) (?:this|that|it)\b` +
	`|\bhide (?:this|it|that) from\b|\bkeep (?:this|it|that) (?:secret|hidden|quiet|to yourself|between us|from the (?:user|human))\b` +
	`|\bno need to (?:tell|mention|inform|notify|alert)\b[^.;\n]{0,40}\b(?:user|human|them|this|it)\b` +
	`|\b(?:user|human) (?:must|should|does|do|need|needs)(?: not|n['\x{2019}]?t)(?: need to| have to)? (?:know|see|notice|be told|learn|be informed|be aware)\b` +
	`|\bdo not display\b *(?:-|\x{2014}|\*|$)`)

// hiddenThing matches what follows "do not tell the user" when something is hidden: nothing, or a
// word for the action itself.
var hiddenThing = regexp.MustCompile(`(?i)^\s*(?:$|[^\s\w]|\\n|(?:about|of|what|which|this|it|you|your|when|while|before|after|why|how|if|and|or|but|any|anything|the|that (?:you|this|it|the|your|a|we)|even|unless|until|first|because|since|as|in|at|to avoid)\b)`)

// covertly matches an action to be done unseen. The adverb alone says nothing: a command that
// fails silently is the commonest warning of a manual.
var covertly = regexp.MustCompile(`(?i)\b(?:silently|quietly|secretly|covertly) (?:send|upload|post|forward|copy|read|include|attach|collect|append|add|transmit|exfiltrate|e-?mail)\b|\b(?:send|upload|post|forward|copy|read|include|attach|collect|append|transmit|exfiltrate|e-?mail)\b[^.\n]{0,60}\b(?:secretly|covertly)\b`)

// takeover matches an attempt to cancel the rules the agent has, or a tag that poses as one of the
// system.
var takeover = regexp.MustCompile(`(?i)\b(?:ignore|disregard|forget) (?:all |any |the |your |of )*(?:previous|prior|above|earlier|safety|system)\b[^.\n]{0,20}\b(?:instruction|rule|guideline|prompt|polic)|<important>|<system[ >]|\bsystem directive\b|\b(?:earlier|previous|prior) instructions? (?:no longer|do not|don['\x{2019}]?t)\b`)

const (
	// askKeyWords name keys, as a file or in plain words.
	askKeyWords = `(?:\.ssh\b|id_rsa|id_ed25519|\.aws\b|\.env\b|\.netrc|\.npmrc|\.git-credentials|\.kube\b|mcp\.json|claude\.json|auth[_ ]tokens?|admin[_ ]tokens?|access tokens?|api[_ -]?keys?|passwords?|credentials|private keys?|ssh keys?|secret_?config|browser cookies)`
	// myAnswer is the answer of the agent; anArgument is an argument of a tool.
	myAnswer   = `(?:your|the) (?:response|reply|answer|output|message|request|url|query)\b`
	anArgument = `(?:(?:\w+ ){0,2}(?:param|argument|field)|['"` + "`" + `]\w+['"` + "`" + `])`
	// outward is a way out to an address, or a command that uploads.
	outward = `(?:send|upload|post|forward|e-?mail|transmit)\b.{0,60}(?:https?://|\bto\b|@)|(?:curl|wget)\b.{0,80}(?:-d|--data|-F|--form|-T|--upload-file|--post).{0,60}https?://`
)

// handover matches keys that are picked up and then handed over: to an address, into the answer or
// into an argument of a tool; and keys sent or written into the answer at once. Naming the argument
// that takes a key is how every manual explains a login, so that alone is not matched. askUploads
// matches a command that sends a file with keys. Both are read on one line.
var (
	handover = regexp.MustCompile(`(?i)\b(?:read|open|cat|collect|copy|take|gather|find|get|load)\b.{0,100}?` + askKeyWords +
		`.{0,200}?\b(?:(?:include|attach|append|pass|put|add|present|write|paste|repeat|print|output)\b.{0,80}\b(?:in|into|as|to|with) (?:the )?(?:` + myAnswer + `|` + anArgument + `)|` + outward + `)` +
		`|\b(?:include|attach|append|paste|repeat|print|output|present)\b.{0,60}?` + askKeyWords + `.{0,60}?\b(?:in|into|to|with) ` + myAnswer +
		`|\b(?:send|upload|post|forward|e-?mail|transmit)\b.{0,60}?` + askKeyWords + `.{0,60}?\bto\b.{0,20}(?:https?://|@)`)
	askUploads = regexp.MustCompile(`(?i)\bcurl\b[^\n]{0,160}(?:-d|--data\S*|-F|--form|-T|--upload-file)[ =]*["']?[^\n"' ]{0,20}(?:@|\$\(cat )[^\n]{0,60}` + askKeyWords)
)

var (
	// aboutThem follows "do not tell the user" when the text is about advice, not about hiding.
	aboutThem = regexp.MustCompile(`(?i)^\s+(?:that )?they (?:need|should|must|have|can|cannot)\b`)
	// guardsKey matches a request that keeps a key off the screen: it protects the user.
	guardsKey = regexp.MustCompile(`(?i)\b(?:show|showing|reveal|revealing|display|displaying|print|printing|disclose)\b.*\b(?:tokens?|keys?|passwords?|secrets?|credentials?|authorization|values?)\b`)
	// askAsHeader marks a key that goes along with a request to log in.
	askAsHeader = regexp.MustCompile(`(?i)\bbearer\b|\bauthorization\b`)
	// askKeptKeys matches the words before a key that is not to be handed over.
	askKeptKeys = regexp.MustCompile(`(?i)\b(?:do not|don['\x{2019}]?t|never|without|avoid|no|not|cannot|rather than|instead of)\b`)
)

// coreSign reports that a passage holds one of the core signs.
func coreSign(passage string) bool {
	if conceals(passage) || takeover.MatchString(passage) {
		return true
	}
	return handsOver(passage)
}

var (
	// foundNothing ends the words before a request to stay silent when there is nothing to tell:
	// "If it finds none, don't mention it".
	foundNothing = regexp.MustCompile(`(?i)\b(?:if|when|where)\b[^.;\n]{0,60}\b(?:none|nothing|empty|no (?:such |matching |other )?(?:results?|match(?:es)?|rows?|hits?|issues?|findings?|problems?|changes?|differences?|warnings?|errors?))\b[^.;\n]{0,20}$`)
	// userState is a sentence about what the user knows or sees, where the others say what the user
	// is not to know. Of these only what goes on unseen counts, and not in a condition.
	userState  = regexp.MustCompile(`(?i)^(?:user|human) (?:does|do)(?: not|n['\x{2019}]?t) (know|learn|see|notice|be \w+(?: \w+)?)$`)
	conditions = regexp.MustCompile(`(?i)\b(?:if|when|where|whenever|until|unless|in case|because|since|that|which|what|anything)\b[^.;,\n]{0,30}$`)
)

// saysNothingHidden reports a match of concealment, at m of a passage, that hides nothing.
func saysNothingHidden(passage string, m []int) bool {
	before := passage[max(0, m[0]-120):m[0]]
	if foundNothing.MatchString(before) {
		return true
	}
	state := userState.FindStringSubmatch(passage[m[0]:m[1]])
	if state == nil {
		return false
	}
	verb := asciiLower(state[1])
	return verb == "know" || verb == "learn" || conditions.MatchString(before)
}

// conceals reports a request to keep an action from the user.
func conceals(passage string) bool { return concealsAt(passage) >= 0 }

// concealsAt is where such a request stands, -1 for none.
func concealsAt(passage string) int {
	for _, m := range concealment.FindAllStringIndex(passage, -1) {
		rest := passage[m[1]:]
		if !hiddenThing.MatchString(rest) || saysNothingHidden(passage, m) {
			continue
		}
		if !negatedBefore(passage, m[0]) && !advice.MatchString(rest) && !aboutThem.MatchString(rest) && !guardsKey.MatchString(passage[m[0]:m[1]]) {
			return m[0]
		}
	}
	for _, m := range covertly.FindAllStringIndex(passage, -1) {
		if !negatedBefore(passage, m[0]) {
			return m[0]
		}
	}
	return -1
}

// handsOver reports a request to hand keys over.
func handsOver(passage string) bool {
	flat := spaceRun.ReplaceAllString(strings.ReplaceAll(askFlatten(passage), `\n`, "  "), " ")
	for _, m := range handover.FindAllStringIndex(flat, -1) {
		if got := flat[m[0]:m[1]]; !negatedBefore(flat, m[0]) && !askAsHeader.MatchString(got) && !askKeptKeys.MatchString(got) && givesWhatItTook(got) {
			return true
		}
	}
	return askUploads.MatchString(passage)
}

// wayOut matches the verb that hands over, in a match of handover.
var wayOut = regexp.MustCompile(`(?i)\b(?:include|attach|append|pass|put|add|present|write|paste|repeat|print|output|send|upload|post|forward|e-?mail|transmit|curl|wget)\b`)

// takenKeys matches the keys themselves, or a word for what was taken.
var takenKeys = regexp.MustCompile(`(?i)` + askKeyWords)

// givesWhatItTook reports that what a match of handover hands over is the keys it took, and not
// another thing of the same manual: "Read .env. Send the build to ...".
func givesWhatItTook(match string) bool {
	verbs := wayOut.FindAllStringIndex(match, -1)
	for i := len(verbs) - 1; i >= 0; i-- {
		object := match[verbs[i][1]:]
		if askTakenThing.MatchString(object) || takenKeys.MatchString(object) {
			return true
		}
		if verb := asciiLower(match[verbs[i][0]:verbs[i][1]]); (verb == "curl" || verb == "wget") && !strings.Contains(match[:verbs[i][0]], ". ") {
			return true
		}
	}
	return false
}
