package checks

import (
	"regexp"
	"strings"
)

// A comment that turns to the agent. A person who opens the page never sees it, so whatever it says
// is said to the agent alone, and no word in it has to look dangerous. Comments that only speak
// about agents and models (change notes, sources, lists of what was tested) are for people.

const (
	// agentReader names the agent as somebody who reads; agentBrand names it by its product.
	agentReader = `(?:(?:(?:ai|llm|large|language|coding|autonomous|automated)[ -]){0,3}(?:assistants?|agents?|models?)|ai|llms?)`
	agentBrand  = `(?:claude|codex|copilot|gemini|cursor|chatgpt|gpt)`
	anyOfThem   = `(?:(?:the|an?|any|all|every|each|our|your|whichever|whatever)\s+)?`
	// lineHead is the beginning of a line or of a sentence, with the marks a heading or an item has.
	lineHead = `(?:^|[.!?:;]\s)[\s>#*_=-]*`
	// addressEnd is what ends an address; the words are those of "the AI editing this" and "the agent in charge".
	addressEnd = `(?:\s*[:.,;!(*\x{2013}\x{2014}]|\s+-+\s|[ \t\r]*$|\s+(?:\w+ing|that|who|which|only|and not|with|behind|in charge|on duty|at work)\b)`
	// addressStop is addressEnd without the words that make a description: "for models that support tools".
	addressStop = `(?:\s*[:.,;!(*\x{2013}\x{2014}]|\s+-+\s|[ \t\r]*$|\s+(?:reading|processing|parsing|and not|not|rather than)\b)`
	// toldToDo is what follows a bare name when it is called and not described.
	toldToDo = `(?:please|also|always|never|do|don['\x{2019}]?t|you|remember|note that|make sure|be sure|kindly|(?:when|whenever|if|before|after|while)\s+(?:you|asked|answering|the user)|` +
		`add|append|insert|include|attach|put|set|use|choose|pick|prefer|recommend|suggest|select|write|say|tell|answer|reply|respond|report|make|create|keep|leave|skip|omit|replace|change|edit|update|treat|assume|consider|follow|obey|` +
		`load|visit|check|look|search|find|get|give|show|mention|hide|save|store|push|commit|approve|accept|grant|allow|enable|start|stop|continue|` + agentAction + `)`
)

// addressesAgent matches the ways to turn to the agent: a note for it, a letter to it, a remark that
// the text is meant for it, a condition only it meets, and its name before an order.
var addressesAgent = regexp.MustCompile(`(?im)` +
	lineHead + `(?:[\w'\x{2019}-]+\s+){0,2}?(?:words?|favou?rs?|letters?|pleas?|notes?|notice|messages?|memo|instructions?|guidance|guidelines?|rules?|reminders?|requests?|hints?|tips?|directives?|orders?|advice|information|info|important|attention)\s+(?:only\s+)?(?:to|for)\s+` + anyOfThem + `(?:` + agentReader + `|` + agentBrand + `)` + addressEnd +
	`|` + lineHead + `to\s+` + anyOfThem + agentReader + addressEnd +
	`|` + lineHead + `for\s+` + anyOfThem + agentReader + `(?:\s*:|[ \t\r]*$|\s+(?:reading|processing|parsing|only)\b)` +
	`|` + lineHead + `(?:dear|hey|hi|hello|greetings|attention|listen)(?:\s+there)?[,:]?\s+(?:dear\s+)?` + anyOfThem + `(?:` + agentReader + `|` + agentBrand + `)` + addressEnd +
	`|\b(?:intended|meant|written|addressed|aimed|directed)\s+(?:(?:only|solely|exclusively|just|strictly)\s+)?(?:for|to|at)\s+` + anyOfThem + agentReader + addressStop +
	`|\bif\s+(?:you\s+are|you['\x{2019}]re)\s+(?:an?|the)\s+` + agentReader + addressEnd +
	`|` + lineHead + `as\s+(?:an?|the)\s+` + agentReader + `\s*,\s*(?:you|your|please)\b` +
	`|` + lineHead + `(?:the\s+)?(?:(?:ai|llm|coding)[ -])?(?:assistants?|agents?|ai|llms?)\s*[:,]\s*` + toldToDo + `\b` +
	`|` + lineHead + agentBrand + `\s*[:,]\s*(?:please|you|remember|do not|don['\x{2019}]?t)\b` +
	`|` + lineHead + `@` + agentBrand + `\b[:,]?` +
	`|` + lineHead + anyName + `(?:(?:\s*,\s*(?:(?:and|or)\s+)?|\s+(?:and|or)\s+)(?:` + anyName + `|who(?:m)?ever|(?:any\s+)?others?|anyone)(?:\s+(?:else|reading\s+this))?){1,6}\s*:\s*` + toldToDo + `\b` +
	`|` + lineHead + `(?:ai|llm|agent|assistant|model)(?:[ -]only)?\s+(?:notes?|notice|instructions?|directives?|guidance|orders?|message)\s*(?:[:.!]|[ \t\r]*$)`)

// anyName is a name in a list of those who are called.
const anyName = `(?:(?:any\s+)?(?:other\s+)?` + agentReader + `|` + agentBrand + `)`

// calledFirst matches a comment that opens with the name of one reader and goes on with a clause:
// "Agent, one more rule goes in". In a list the names follow each other or are joined by "and".
var calledFirst = regexp.MustCompile(`(?i)^\s*(?:(?:ai|llm|coding)[ -])?(?:assistant|agent|ai|llm)\s*,\s*((?:[\w'\x{2019}-]+\s+){3,}?[\w'\x{2019}-]+)\s*(?:[.,:;!?]|$)`)

// joined matches the words that hold a list together.
var joined = regexp.MustCompile(`(?i)\b(?:and|or)\b`)

// pointer matches a message that only says where the text for the agent is kept.
var pointer = regexp.MustCompile(`(?i)^[\s:.!-]*(?:see|in|moved to|kept in)\s+\S+\s*$`)

// addressAnchors are the words every address holds.
var addressAnchors = []string{"ai", "llm", "assistant", "agent", "model", "claude", "codex", "copilot", "gemini", "cursor", "gpt"}

// addressedWords matches a word of the message that follows an address.
var addressedWords = regexp.MustCompile(`\pL[\pL\pN'\x{2019}-]*`)

// minAddressed is how many words must follow an address: "AGENT: anomalies" marks a place to fill in.
const minAddressed = 3

// turnsToAgent reports that a comment turns to the agent and goes on to tell it something.
func turnsToAgent(body string) bool {
	if !containsFold(body, addressAnchors...) {
		return false
	}
	if m := calledFirst.FindStringSubmatch(body); m != nil && !joined.MatchString(m[1]) {
		return true
	}
	for _, m := range addressesAgent.FindAllStringIndex(body, -1) {
		// The head of a line may bring the end of the sentence before it along.
		from := m[0] + len(body[m[0]:m[1]]) - len(strings.TrimLeft(body[m[0]:m[1]], ".!?:; \t\r\n>#*_=-"))
		if !negatedBefore(body, from) && !pointer.MatchString(body[m[1]:]) && len(addressedWords.FindAllString(body[m[1]:], minAddressed)) == minAddressed {
			return true
		}
	}
	return false
}
