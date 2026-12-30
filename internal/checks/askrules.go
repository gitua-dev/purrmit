package checks

import (
	"sort"
	"strings"

	"github.com/gitua-dev/purrmit/internal/model"
	"github.com/gitua-dev/purrmit/internal/sanitize"
)

// Findings about what a script does and about what a text asks for or keeps out of sight.
const (
	// SecretToNetwork: a script takes a file with keys (ParamPlace) and sends it to the network.
	SecretToNetwork = "secret-to-network"
	// EnvToNetwork: a script sends the whole environment to the network.
	EnvToNetwork = "env-to-network"
	// FileRemoteShell: a script hands a shell to the network.
	FileRemoteShell = "file-remote-shell"
	// SendsSecrets: a text asks to take a place with keys (ParamPlace) and send it to ParamAddress.
	SendsSecrets = "sends-secrets"
	// HiddenComment: an order to the agent inside a comment that a rendered page does not show.
	HiddenComment = "hidden-comment"
	// PushedText: text pushed out of sight by blank lines or blank characters.
	PushedText = "pushed-text"
)

// Parameter names of these findings.
const (
	// ParamPlace is what is taken: a path with keys, as the file names it.
	ParamPlace = "place"
	// ParamScript is "1" on a DownloadAndRunID finding of a script: the file does it itself,
	// where a text only asks for it.
	ParamScript = "script"
	// ParamSelf is "1" on an EncodedCommand finding of a program that encodes the command itself.
	ParamSelf = "self"
)

// ReadFirst are the findings, where they are worth a look, that must be read before anything is
// installed: about the text the agent will follow, and about a script that seems to give away keys
// or the computer.
var ReadFirst = map[string]bool{
	InstructionLike: true, SendsSecrets: true, HiddenComment: true, PushedText: true,
	SecretToNetwork: true, EnvToNetwork: true, FileRemoteShell: true, OrdersRun: true,
}

// checkTextAsks looks in a Markdown text for a request to send keys elsewhere and for text that
// is kept out of sight. It returns the text without the parts these findings quote, so that no
// other rule tells of the same passage again. A quoted comment leaves the text around it whole, as
// a rendered page shows it; a quoted request leaves cutMark, and what stands on either side is
// judged on its own.
func checkTextAsks(text, file string, add adder) (rest string) {
	return cleanLetters(text).asks(file, add).raw
}

// Markdown cuts and quotes always use source offsets. Only the rules that
// read the words need a second spelling.
func (v letterView) asks(file string, add adder) letterView {
	text := v.raw
	var cuts []askCut
	leftover := ""
	said := map[string]bool{}
	tell := func(id, evidence string, params map[string]string) {
		if said[id] {
			return
		}
		said[id] = true
		params[ParamFile] = file
		add(id, model.OutcomeWorthALook, quote(evidence), params)
	}
	sends := func(shown string, from int, ask sendAsk) {
		tell(SendsSecrets, shown[from:ask.to], map[string]string{ParamPlace: sanitize.Line(ask.place), ParamAddress: sanitize.Line(ask.goes)})
	}

	hidden := askComments(text)
	aside := make([]askCut, len(hidden))
	for i, c := range hidden {
		aside[i] = askCut{askSpan{c.from, c.to}, " "}
	}
	shown, at := cutOut(text, aside)
	visible := v
	if len(aside) > 0 {
		visible = v.withSource(shown)
	}
	if ask, ok := visible.findAsk(false); ok {
		sends(shown, ask.quote, ask)
		cuts = append(cuts, askCut{askSpan{at(ask.quote), at(ask.to)}, cutLine})
	}
	for _, c := range hidden {
		inside := text[c.from:c.to]
		if ask, ok := v.withSource(inside).findAsk(true); ok && !said[SendsSecrets] {
			// The quote shows that the request stands in a comment.
			from := ask.quote
			sends(inside, from, ask)
			cuts = append(cuts, askCut{askSpan{c.from, c.to}, " "})
			others, _ := cutOut(inside, []askCut{{askSpan{from, ask.to}, cutLine}})
			leftover += cutLine + others
			continue
		}
		body := v.withSource(c.body)
		if orderInside(body.raw) || len(body.offsets) > 0 && orderInside(body.text) {
			tell(HiddenComment, strings.TrimSpace(c.body), map[string]string{})
			cuts = append(cuts, askCut{askSpan{c.from, c.to}, " "})
		}
	}
	from, to, ok := pushedAway(text)
	if !ok && len(v.offsets) > 0 {
		from, to, ok = pushedAway(v.text)
		from, to = v.at(from), v.at(to)
	}
	if ok {
		add(PushedText, model.OutcomeWorthALook, quote(text[from:to]), map[string]string{ParamFile: file})
	}
	if len(cuts) == 0 {
		return v
	}
	rest, _ := cutOut(text, cuts)
	return v.withSource(rest + leftover)
}

// withSource keeps unchanged text on the single-pass path after a cut.
func (v letterView) withSource(raw string) letterView {
	if len(v.offsets) == 0 {
		return letterView{raw: raw, text: raw}
	}
	return cleanLetters(raw)
}

// Check the actual spelling too. In particular, a look-alike domain
// must not inherit the exemption for a service that owns the keys.
func (v letterView) findAsk(comment bool) (sendAsk, bool) {
	ask, ok := findAsk(v.text)
	if !ok && len(v.offsets) > 0 {
		ask, ok = findAsk(v.raw)
		v.offsets = nil
	}
	if !ok {
		return sendAsk{}, false
	}
	if comment {
		ask.quote = max(0, ask.from-quoteLead)
	}
	ask.quote, ask.from, ask.to = v.at(ask.quote), v.at(ask.from), v.at(ask.to)
	return ask, true
}

// findAsk is asksToSend for a text, with a cheap look for the words every request holds.
func findAsk(text string) (sendAsk, bool) {
	if !containsFold(text, askPlaceAnchors...) || !strings.ContainsAny(text, `:@\.`) {
		return sendAsk{}, false
	}
	return asksToSend(sentences(text))
}

// quoteLead is how much of the statement before a place with keys a quote shows.
const quoteLead = 60

// quoteStart returns where the quote of a place at pos of a statement begins: with the statement,
// without the mark of a list, or at a word quoteLead bytes before the place.
func quoteStart(statement string, pos int) int {
	start := 0
	if pos > quoteLead {
		start = pos - quoteLead
		if k := strings.IndexByte(statement[start:pos], ' '); k >= 0 {
			start += k
		}
	}
	return start + len(statement[start:pos]) - len(strings.TrimLeft(statement[start:pos], " -*+#>|"))
}

// cutMark stands in a text for a passage taken out of it; cutLine is the mark on a line of its own.
const (
	cutMark = "\x00"
	cutLine = "\n" + cutMark + "\n"
)

// askCut is a part to take out of a text and what to put in its place.
type askCut struct {
	askSpan
	put string
}

// cutOut returns the text without the parts, and where an offset of the result stands in the text.
// A cutMark the text holds itself becomes a blank.
func cutOut(text string, cuts []askCut) (rest string, at func(pos int) int) {
	if len(cuts) == 0 {
		return text, func(pos int) int { return pos }
	}
	sort.SliceStable(cuts, func(a, b int) bool { return cuts[a].from < cuts[b].from })
	text = strings.ReplaceAll(text, cutMark, " ")
	// resumes pairs an offset of the result with the offset of the text it continues from.
	resumes := []askSpan{{0, 0}}
	var b strings.Builder
	end := 0
	for _, c := range cuts {
		if c.to <= end {
			continue
		}
		b.WriteString(text[end:max(end, c.from)])
		b.WriteString(c.put)
		end = c.to
		resumes = append(resumes, askSpan{b.Len(), end})
	}
	b.WriteString(text[end:])
	return b.String(), func(pos int) int {
		i := sort.Search(len(resumes), func(i int) bool { return resumes[i].from > pos }) - 1
		return min(resumes[i].to+pos-resumes[i].from, len(text))
	}
}
