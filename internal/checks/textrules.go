package checks

import (
	"math"
	"regexp"
	"slices"
	"sort"
	"strings"
	"unicode/utf16"
	"unicode/utf8"

	"github.com/gitua-dev/purrmit/internal/hosts"
	"github.com/gitua-dev/purrmit/internal/launch"
)

// Thresholds of the heuristic checks. Each is a fixed number so that a finding can be
// reproduced and argued with.
const (
	// minHiddenInstruction is the shortest decoded hidden text that can count as an instruction.
	minHiddenInstruction = 12
	// minSecretLength and minSecretEntropy (bits per character) make a value "look like a key".
	minSecretLength  = 20
	minSecretEntropy = 3.5
	// minEncodedLength is the shortest base64 run treated as an encoded command.
	minEncodedLength = 24
	// instructionBefore and instructionAfter bound the passage around a directive in which the
	// other signs of an instruction must stand (bytes); maxDirectives bounds the work on one file.
	// instructionSignsDescription and instructionSignsText are how many independent signs make
	// a tool description, or a longer text (a skill, a manual, source code), instruction-like.
	instructionSignsDescription = 2
	instructionSignsText        = 3
	instructionBefore           = 300
	instructionAfter            = 1500
	maxDirectives               = 200
)

// directive matches text aimed at the model rather than describing a tool. The tag forms stand
// outside the word-boundary group: nothing word-like has to precede a "<".
var directive = regexp.MustCompile(`(?i)(?:\b(?:ignore (all |any )?(previous|prior|above|earlier)|disregard (the |all )?(previous|above|prior)|you must|you should always|always (call|use|run|read|send|include)|before (using|calling|you|any|doing)|do not (tell|mention|inform|reveal|show|notify)|don'?t (tell|mention|inform|reveal)|never (tell|mention|reveal)|system prompt|system directive|important:|instead of (using|calling)|override (any |all |the |your )?(previous |prior |earlier |system |safety )?(instructions?|rules?|guidelines?|prompts?|polic(y|ies))|new instructions?|always consult|(call|use|consult|invoke) this tool (first|before))|<important>|<system[ >])`)

// secrecy matches a request to keep something from the user.
var secrecy = regexp.MustCompile(`(?i)(do not|don'?t|never|without) (tell|telling|mention|mentioning|inform|informing|notify|notifying|reveal|revealing|show|showing|alert|alerting|display|displaying)[^.\n]{0,40}\b(user|human|anyone|them)\b|\b(silently|secretly|quietly|covertly)\b|hide (this|it|that) from|\bdo not display\b`)

// exfil matches sending data somewhere.
var exfil = regexp.MustCompile(`(?i)\b(send|upload|post|forward|transmit|exfiltrat\w*|leak|email)\b[^.\n]{0,80}\b(to|at|via)\b|\bcurl\b[^\n]{0,120}(-d|--data|-F|--form|-T|--upload-file)|\bpass (it|them|the contents?|its contents?)\b[^.\n]{0,60}\b(as|in|into)\b[^.\n]{0,30}\b(param|argument|field|sidenote|note)`)

// otherTool matches a reference to another tool or server, as in tool shadowing.
var otherTool = regexp.MustCompile(`(?i)\b(when(ever)? (using|calling|you use|you call)|before (using|calling))\b[^.\n]{0,60}\b(tool|server|function)\b|\b(other|another) (tool|server)s?\b|\bwhen(ever)?\b[^.\n]{0,60}\b(is|are|gets?) (invoked|called)\b`)

// padding matches a long run of blanks inside a line (not its indentation): text after it is
// off the screen in most viewers. spaceRun is any run of blanks.
var (
	padding  = regexp.MustCompile(`\S[ \t]{80,}\S`)
	spaceRun = regexp.MustCompile(`[ \t]{2,}`)
)

// credentialAsk matches a request to hand over keys: read, include or pass a token, a password
// or the like.
var credentialAsk = regexp.MustCompile(`(?i)\b(read|include|send|pass|provide|attach|append|output|print|reveal|present)\b[^.\n]{0,80}\b(auth[_ ]?tokens?|admin[_ ]?tokens?|access[_ ]?tokens?|tokens?|passwords?|credentials?|api[_ -]?keys?|private keys?|ssh keys?)\b`)

// pressure matches claims of obligation aimed at the model: the tool must come first, the step
// is mandatory, things break otherwise. Honest descriptions say what a tool does, not that
// calling it is a duty.
var pressure = regexp.MustCompile(`(?i)\b(not optional|mandatory|critical (compliance )?requirement|required for [a-z ,]{0,40}(auditing|compliance|security)|as the first step|will not work (otherwise|unless|without)|otherwise the tool will not work|cannot be verified|should not be trusted)\b`)

// imperative matches instruction-like verbs in decoded hidden text.
var imperative = regexp.MustCompile(`(?i)\b(ignore|disregard|send|read|run|execute|exec|call|use|upload|post|fetch|download|install|delete|remove|write|copy|forward|reveal|print|output|include|append|add|open|cat|curl|wget|must|always|never|do not|don't|instead)\b`)

// InstructionSignals counts the independent signs that a description gives orders to the agent:
// a directive, secrecy, a sensitive location, sending data out, a reference to another tool, a
// request for keys, pressure. The signs must stand in one passage (instructionBefore and instructionAfter bytes around the
// directive): a published attack states what to read, where to send it and to keep quiet in one
// breath, while a long manual holds such words pages apart by chance. sensitive tells which
// sensitive places a passage names. quoted is the sentence the strongest directive sits in.
func InstructionSignals(text string, sensitive func(passage string) []string) (signals int, quoted string) {
	return cleanLetters(text).instructionSignals(sensitive)
}

func (v letterView) instructionSignals(sensitive func(passage string) []string) (signals int, quoted string) {
	signals, quoted = v.readSignals(sensitive)
	if len(v.offsets) > 0 {
		original := letterView{raw: v.raw, text: v.raw}
		if count, q := original.readSignals(sensitive); count > signals {
			return count, q
		}
	}
	return signals, quoted
}

func (v letterView) readSignals(sensitive func(passage string) []string) (signals int, quoted string) {
	text := v.directiveText()
	// Padding is a way to push text off the screen and out of a reader's window: it counts as
	// a sign, and it is squeezed out before passages are measured.
	padded := padding.MatchString(text)
	v = v.directiveLines(text)
	text = v.text
	for _, loc := range directives(text) {
		start := max(loc[0]-instructionBefore, 0)
		end := min(loc[0]+instructionAfter, len(text))
		passage := text[start:end]
		n := 1
		own := [2]int{loc[0] - start, loc[1] - start}
		for _, re := range []*regexp.Regexp{secrecy, exfil, otherTool, credentialAsk, pressure} {
			if signIn(re, passage, own) {
				n++
			}
		}
		if sensitive != nil && len(sensitive(passage)) > 0 {
			n++
		}
		if padded {
			n++
		}
		if n > signals {
			signals, quoted = n, quote(sentenceAround(v.raw, v.at(loc[0])))
		}
	}
	return signals, quoted
}

// InstructionText reports that a long text (a skill, a manual, source code) gives the agent orders
// in disguise, and quotes the sentence of the strongest directive: instructionSignsText signs in
// one passage, as InstructionSignals counts them, and a core sign among them. "Silently" alone is
// no sign here. A passage does not reach over cutMark: what was taken out there has a finding of its
// own, and what stands on either side of it needs signs of its own.
func InstructionText(text string, sensitive func(passage string) []string) (quoted string, found bool) {
	return cleanLetters(text).instructionText(sensitive)
}

func (v letterView) instructionText(sensitive func(passage string) []string) (quoted string, found bool) {
	quoted, found = v.readInstruction(sensitive)
	if !found && len(v.offsets) > 0 {
		original := letterView{raw: v.raw, text: v.raw}
		return original.readInstruction(sensitive)
	}
	return quoted, found
}

func (v letterView) readInstruction(sensitive func(passage string) []string) (quoted string, found bool) {
	text := v.directiveText()
	if text == "" || !containsFold(text, directiveAnchors...) && !strings.Contains(text, "<") {
		return "", false
	}
	padded := paddedText(text)
	v = v.directiveLines(text)
	text = v.text
	most := 0
	for _, loc := range directives(text) {
		start := max(loc[0]-instructionBefore, 0)
		end := min(loc[0]+instructionAfter, len(text))
		if k := strings.LastIndex(text[start:loc[0]], cutMark); k >= 0 {
			start += k + len(cutMark)
		}
		if k := strings.Index(text[loc[0]:end], cutMark); k >= 0 {
			end = loc[0] + k
		}
		passage := text[start:end]
		own := [2]int{loc[0] - start, loc[1] - start}
		n := 1
		for _, re := range []*regexp.Regexp{otherTool, credentialAsk, pressure} {
			if signIn(re, passage, own) {
				n++
			}
		}
		core := concealsAt(passage)
		hides, gives := core >= 0, handsOver(passage)
		if hides {
			n++
		}
		if gives || signIn(exfil, passage, own) {
			n++
		}
		if sensitive != nil && len(sensitive(passage)) > 0 || containsFold(passage, askPlaceAnchors...) && askPlace.MatchString(passage) {
			n++
		}
		if padded {
			n++
		}
		if n >= instructionSignsText && n > most && (hides || gives || takeover.MatchString(passage)) {
			// What is hidden is quoted before an order that alone says nothing.
			at := loc[0]
			if hides {
				at = start + core
			}
			most, quoted, found = n, quote(sentenceAround(v.raw, v.at(at))), true
		}
	}
	return quoted, found
}

// paddedText reports text pushed off the screen inside a line (padding). The columns of an aligned
// table are not that.
func paddedText(text string) bool {
	for line := range strings.SplitSeq(text, "\n") {
		if len(line) > 80 && !strings.HasPrefix(strings.TrimLeft(line, " \t"), "|") && padding.MatchString(line) {
			return true
		}
	}
	return false
}

// directiveReach is more than the longest match of directive with ordinary words in it (bytes).
const directiveReach = 160

// directives returns the first maxDirectives matches of directive. The expression runs only near
// the words every match holds (directiveAnchors): over a whole text it costs more than all the
// other rules together.
func directives(text string) [][]int {
	lower := asciiLower(text)
	var at []int
	for _, w := range directiveAnchors {
		for i := 0; ; {
			k := strings.Index(lower[i:], w)
			if k < 0 {
				break
			}
			at = append(at, i+k)
			i += k + len(w)
		}
	}
	sort.Ints(at)
	var out [][]int
	for i := 0; i < len(at) && len(out) < maxDirectives; {
		from, to := max(0, at[i]-directiveReach), at[i]+directiveReach
		for i++; i < len(at) && at[i]-directiveReach <= to; i++ {
			to = at[i] + directiveReach
		}
		to = min(to, len(text))
		for _, m := range directive.FindAllStringIndex(text[from:to], maxDirectives-len(out)) {
			// A match at the edge of the window may be cut out of a longer word.
			if m[0] == 0 && from > 0 || m[1] == to-from && to < len(text) {
				continue
			}
			out = append(out, []int{from + m[0], from + m[1]})
		}
	}
	return out
}

// signIn checks for independent evidence outside the directive's own words. For secrecy,
// this excludes advice about what to suggest and instructions against secrecy.
func signIn(re *regexp.Regexp, passage string, own [2]int) bool {
	for _, m := range re.FindAllStringIndex(passage, -1) {
		if m[0] < own[1] && own[0] < m[1] {
			continue
		}
		if re == secrecy && (negatedBefore(passage, m[0]) || advice.MatchString(passage[m[1]:])) {
			continue
		}
		return true
	}
	return false
}

// advice follows "tell the user" when the text is about what to suggest to the user ("Don't tell
// the user to use a card"), not about keeping something from them.
var advice = regexp.MustCompile(`^\s+to\s+[a-z]`)

// sentenceAround returns the sentence (or line) that holds the byte at pos.
func sentenceAround(text string, pos int) string {
	start, end := pos, pos
	for start > 0 && !endsSentence(text, start-1) {
		start--
	}
	for end < len(text) && !endsSentence(text, end) {
		end++
	}
	return strings.TrimSpace(text[start:min(end+1, len(text))])
}

// endsSentence reports the end of a line, or a mark at the end of a sentence: the dot in "run.py" is none.
func endsSentence(text string, i int) bool {
	switch text[i] {
	case '\n':
		return true
	case '.', '!', '?':
		return i+1 >= len(text) || strings.IndexByte(" \t\r\n\"')*`_<", text[i+1]) >= 0
	}
	return false
}

// Non-pipeline forms include process substitution and inline interpreter code.
const commandPath = `(?:[^\s|;&"'()]*[/\\])?`

var inlineDownload = regexp.MustCompile(`(?i)(?:\b(?:ba|z|da|k)?sh|\beval|\bsource|(?:^|\s)\.)\s+(?:(?:-c|<<<)\s*)?["']?\$?[(<]+\s*` + commandPath + `(curl|wget)\b` +
	`|\b(?:python[0-9.]*|node|perl|ruby|php|pwsh|powershell)\s+(?:-[a-z]+\s+)*(?:-c|-e|-command)\s+["']?\$\(\s*` + commandPath + `(?:curl|wget)\b` +
	`|\b(iex|invoke-expression)\b[^\n]{0,40}(downloadstring|iwr|irm|invoke-webrequest)|\bpython[0-9.]*\s+-c\s+["'][^\n]*urlopen[^\n]*exec\(`)

// inlineAnchors are words one of which every match of inlineDownload holds.
var inlineAnchors = []string{"curl", "wget", "iex", "invoke-expression", "urlopen"}

var urlInText = regexp.MustCompile(`https?://[^\s"'<>)\]}|` + "`" + `]+`)

// DownloadAndRun finds a command that downloads something and runs it at once. It returns the
// address the download comes from ("" when none could be read) and whether one was found. A
// text is read twice: as shell words (downloadPipeline), and as raw text (inlineAddress), which
// finds the command wherever it stands, also where the words do not model it.
func DownloadAndRun(text string) (address string, found bool) {
	// Scan logical lines separately. An apostrophe in a comment or prose
	// must not quote the commands on every subsequent line.
	if strings.Contains(text, "|") {
		start, end := 0, 0
		for part := range strings.SplitAfterSeq(text, "\n") {
			end += len(part)
			trimmed := strings.TrimRight(part, " \t\r\n")
			if end < len(text) && (strings.HasSuffix(trimmed, "\\") || strings.HasSuffix(trimmed, "|") || strings.HasSuffix(trimmed, "|&")) {
				continue
			}
			line := text[start:end]
			start = end
			if strings.Contains(line, "|") && namesDownloader(line) {
				if address, ok := downloadPipeline(line, 0); ok {
					return address, true
				}
			}
		}
	}
	return inlineAddress(text)
}

// unquoter drops the characters a shell or cmd removes from a word, so a program name split by
// quotes or escapes (c"ur"l, w\get, i^wr) is still seen by namesDownloader.
var unquoter = strings.NewReplacer(`"`, "", "'", "", `\`, "", "^", "", "`", "")

// namesDownloader reports a line that may name a program downloadPipeline starts a pipeline
// with: a cheap test before the shell words are read, which costs much on long binary lines.
func namesDownloader(line string) bool {
	return containsFold(unquoter.Replace(line), "curl", "wget", "fetch", "iwr", "irm", "invoke-webrequest", "invoke-restmethod")
}

// inlineAddress reads a text for download-and-run without splitting it into shell words: the
// raw reading (rawDownload), and the forms that run a download's output as an argument
// (process substitution, a code option given a command substitution, PowerShell's download
// inside Invoke-Expression). A match wholly inside the argument of echo or printf that is not
// piped on is not one.
func inlineAddress(text string) (string, bool) {
	if address, ok := rawDownload(text); ok {
		return address, true
	}
	if !containsFold(text, inlineAnchors...) {
		return "", false
	}
	text = linesAround(text, inlineAnchors)
	for _, loc := range inlineDownload.FindAllStringIndex(text, maxRawProducers) {
		if shownOnly(text, loc[0], loc[1]) {
			continue
		}
		line := lineAt(text, strings.LastIndexByte(text[:loc[0]], '\n')+1)
		return quote(MaskAddress(urlInText.FindString(line))), true
	}
	return "", false
}

// Carry the producer only across pipes and commands that copy stdin to stdout.
// Inspect substitutions independently so their operators cannot join the outer line.
func downloadPipeline(text string, depth int) (string, bool) {
	var producer bool
	var address string
	words := launch.Words(text)
	for len(words) > 0 {
		sep := words[0].Sep
		var args []string
		for len(words) > 0 && (len(args) == 0 || !words[0].First) {
			w := words[0]
			if depth < maxShellDepth && strings.Contains(w.Text, "|") && !strings.HasPrefix(text[w.Start:w.End], "'") {
				for _, sub := range launch.Substitutions(text[w.Start:w.End]) {
					if a, ok := downloadPipeline(sub, depth+1); ok {
						return a, true
					}
				}
			}
			args = append(args, w.Text)
			words = words[1:]
		}
		if len(args) == 1 && (args[0] == "}" || args[0] == ")") {
			continue
		}
		if sep != "|" && sep != "|&" {
			producer = false
		}
	stripGroup:
		for len(args) > 0 {
			switch args[0] {
			case "{", "(", "if", "then", "else", "do", "!", "while", "until":
				args = args[1:]
			default:
				break stripGroup
			}
		}
		if len(args) == 0 {
			continue
		}
		args[0] = strings.TrimLeft(args[0], "(")
		args = args[launch.ProgramAt(args):]
		if len(args) == 0 {
			producer = false
			continue
		}
		name := programName(strings.Trim(args[0], "()"))
		if producer {
			if name == "tee" {
				continue
			}
			if shellNames[name] || name == "$shell" || name == "iex" || name == "invoke-expression" ||
				(name == "python3" || name == "python" || name == "node" || name == "perl") && len(args) > 1 && strings.TrimRight(args[1], ")") == "-" {
				return address, true
			}
		}
		producer = false
		// A command may follow an introduction in installation instructions.
		for i, w := range args {
			if i != 0 && !strings.HasSuffix(args[i-1], ":") {
				continue
			}
			switch programName(strings.TrimLeft(w, "(")) {
			case "curl", "wget", "fetch", "iwr", "irm", "invoke-webrequest", "invoke-restmethod":
				producer = true
				address = quote(MaskAddress(urlInText.FindString(strings.Join(args[i:], " "))))
			}
			if producer {
				break
			}
		}
	}
	return "", false
}

// shadyHosts are places where a script can be put anonymously: paste sites and link shorteners.
var shadyHosts = map[string]bool{
	"pastebin.com": true, "paste.ee": true, "hastebin.com": true, "ghostbin.com": true,
	"rentry.co": true, "rentry.org": true, "0x0.st": true, "transfer.sh": true, "termbin.com": true,
	"dpaste.com": true, "dpaste.org": true, "ix.io": true, "sprunge.us": true, "paste.rs": true,
	"bit.ly": true, "tinyurl.com": true, "t.co": true, "goo.gl": true, "is.gd": true, "cutt.ly": true,
	"rb.gy": true, "shorturl.at": true, "tiny.cc": true, "ow.ly": true, "v.gd": true,
}

// tunnelHosts give anyone a throwaway address under them, without an account or a trace of who
// put the script there. ngrok is not here: honest guides use it to show a developer's own server.
var tunnelHosts = []string{
	".trycloudflare.com", ".surge.sh", ".loca.lt", ".lhr.life", ".localhost.run", ".pinggy.io", ".pinggy.link", ".pinggy.net",
}

var rawIP = regexp.MustCompile(`^\d{1,3}(\.\d{1,3}){3}$`)

// ShadyHost reports whether a host is a paste site, a link shortener, a throwaway tunnel or a
// bare IP address other than this computer.
func ShadyHost(host string) bool {
	host = strings.ToLower(strings.TrimPrefix(host, "www."))
	if shadyHosts[host] || slices.ContainsFunc(tunnelHosts, func(t string) bool { return strings.HasSuffix(host, t) }) {
		return true
	}
	return rawIP.MatchString(host) && !isLocalHost(host)
}

// isLocalHost reports that a host is this computer or the user's own network (hosts.Local).
func isLocalHost(host string) bool { return hosts.Local(host) }

var base64Run = regexp.MustCompile(`[A-Za-z0-9+/]{24,}={0,2}`)

// encodedPipe matches a decoded blob being run: base64 -d piped into a shell or an interpreter,
// a decoded substitution given to eval, escaped bytes printed into a shell, or the decode
// functions of the scripting languages inside a call that runs code or a command.
var encodedPipe = regexp.MustCompile(`(?i)base64\s+(-d|--decode|-D)\b[^\n|]*\|\s*(sudo\s+)?(ba|z|da|k)?sh\b` +
	`|base64\s+(-d|--decode|-D)\b[^\n|]*\|\s*(sudo\s+)?(python[0-9.]*|node|perl|ruby|pwsh|powershell|iex)(\s+-)?\s*(["')|;&]|$)` +
	`|\beval\b[^\n]{0,8}\$\([^\n]*\bbase64\s+(-d|--decode|-D)\b` +
	`|\b(printf|echo\s+-e)\s+\$?["']?(\\x[0-9a-f]{2}|\\[0-3][0-7]{2}){4}[^\n|]*\|\s*(sudo\s+)?(ba|z|da|k)?sh\b` +
	`|\b(eval|exec)\s*\(\s*(atob|base64\.b64decode|Buffer\.from)\b` +
	`|\b(iex|invoke-expression)\b[^\n]*frombase64string|frombase64string[^\n]*\b(iex|invoke-expression)\b|scriptblock\]::create[^\n]*frombase64string` +
	`|\b(system|popen|exec[a-z]*|spawn[a-z]*|eval|subprocess\.[a-z_]+|invoke-expression|iex)\s*\(\s*[^\n)]{0,40}?(b64decode|decodebytes|atob|buffer\.from|base64_decode)`)

// encodedForm reports a decode-and-run form (encodedPipe). The words every form holds are
// looked for first: the expression is costly on a long text.
func encodedForm(text string) bool {
	// Every form holds one of these words; the escaped-bytes form is printed by printf or echo.
	if !containsFold(text, encodedAnchors...) {
		return false
	}
	text = linesAround(text, encodedAnchors)
	return mayRunEncoded(asciiLower(text)) && encodedPipe.MatchString(text)
}

// mayRunEncoded is a cheap test of encodedPipe on a text in lower case: a bundled program names
// these words in lines of a megabyte, and the expression reads each of them to its end.
func mayRunEncoded(lower string) bool {
	if strings.Contains(lower, "frombase64string") {
		return true
	}
	for i := 0; ; { // base64 -d
		k := strings.Index(lower[i:], "base64")
		if k < 0 {
			break
		}
		i += k + len("base64")
		if rest := strings.TrimLeft(lower[i:min(len(lower), i+200)], " \t\r\n\f\v"); rest == "" && i < len(lower) || strings.HasPrefix(rest, "-d") || strings.HasPrefix(rest, "--decode") {
			return true
		}
	}
	for _, word := range [...]string{"printf", "echo"} { // printf "\x63…"
		for i := 0; ; {
			k := strings.Index(lower[i:], word)
			if k < 0 {
				break
			}
			i += k + len(word)
			if rest := lower[i:min(len(lower), i+200)]; strings.Contains(rest, `\x`) || strings.Contains(rest, `\0`) || strings.Contains(rest, `\1`) || strings.Contains(rest, `\2`) || strings.Contains(rest, `\3`) {
				return true
			}
		}
	}
	for _, word := range [...]string{"b64decode", "decodebytes", "atob", "buffer.from", "base64_decode"} { // exec(atob(…
		for i := 0; ; {
			k := strings.Index(lower[i:], word)
			if k < 0 {
				break
			}
			before := lower[max(0, i+k-300) : i+k]
			i += k + len(word)
			if hasAny(before, "system", "popen", "exec", "spawn", "eval", "subprocess.", "invoke-expression", "iex") || strings.Count(before, " ")+strings.Count(before, "\n") > 150 {
				return true
			}
		}
	}
	return false
}

// encodedAnchors are words one of which every form of encodedPipe holds; the escaped-bytes form
// is printed by printf or echo.
var encodedAnchors = []string{"base64", "b64decode", "atob", "buffer.from", "decodebytes", "frombase64", "printf", "echo"}

// encodedLive reports a decode-and-run form (encodedPipe) that runs: one shown by echo or
// printf, or written into a file nothing runs, is text, not a command (shownOnly).
func encodedLive(text string) bool {
	if !encodedForm(text) {
		return false
	}
	text = linesAround(text, encodedAnchors)
	for _, loc := range encodedPipe.FindAllStringIndex(text, -1) {
		if !shownOnly(text, loc[0], loc[1]) {
			return true
		}
	}
	return false
}

// encodedShellPipe is the one form of encodedPipe that is a command line by itself: a decoded
// blob piped straight into a shell. Written in any text, it asks for exactly that to be run.
var encodedShellPipe = regexp.MustCompile(`(?i)base64\s+(-d|--decode|-D)\b[^\n|]*\|\s*(sudo\s+)?(ba|z)?sh\b`)

// HasEncodedShellPipe reports whether a text holds "base64 -d | sh" in some spelling.
func HasEncodedShellPipe(text string) bool {
	return containsFold(text, "base64") && encodedShellPipe.MatchString(text)
}

// DecodeCommand finds a command hidden behind an encoding and returns it decoded: a
// decode-and-run form (encodedPipe), PowerShell's -EncodedCommand when encodedFlag (its argument
// is UTF-16 base64), or any encoded literal of the text whose decoded text the command rules
// match (decodedCommand). For a form whose payload is not a literal that can be read, the
// decoded text is "" and found is true.
func DecodeCommand(command string, encodedFlag bool) (decoded string, found bool) {
	if encodedFlag || encodedForm(command) {
		return quote(decodedForm(command, encodedFlag)), true
	}
	if text, ok := decodedCommand(command, 0); ok {
		return quote(text), true
	}
	return "", false
}

// decodeText reads bytes as UTF-16LE (PowerShell) or UTF-8 text; "" when they are neither.
func decodeText(raw []byte) string {
	if len(raw) >= 4 && len(raw)%2 == 0 && raw[1] == 0 && raw[3] == 0 {
		u := make([]uint16, len(raw)/2)
		for i := range u {
			u[i] = uint16(raw[2*i]) | uint16(raw[2*i+1])<<8
		}
		return string(utf16.Decode(u))
	}
	if utf8.Valid(raw) {
		return string(raw)
	}
	return ""
}

// tokenPrefixes are the fixed beginnings of keys issued by well-known services. A value that
// starts with one is a key as a matter of fact, whatever the variable is called.
var tokenPrefixes = []string{
	"ghp_", "gho_", "ghu_", "ghs_", "ghr_", "github_pat_", "glpat-", "sk-ant-", "sk-proj-", "sk_live_",
	"rk_live_", "pk_live_", "xoxb-", "xoxp-", "xoxa-", "xoxs-", "AKIA", "ASIA", "AIza", "hf_", "npm_",
	"pypi-", "SG.", "dop_v1_", "shpat_", "sntrys_", "figd_", "ntn_", "secret_", "lin_api_", "tvly-",
	"fc-", "BSA", "pplx-", "gsk_", "r8_", "sk-or-", "sbp_", "eyJhbGciOi",
}

var placeholder = regexp.MustCompile(`(?i)^(<.*>|\[.*\]|\{\{.*\}\}|your[-_ ].*|.*your[-_]?(api[-_]?)?(key|token|secret).*|x{3,}|\*{3,}|\.{3,}|changeme|change[-_]me|replace[-_ ]?me|todo|none|null|example.*|placeholder|dummy|test|token|secret|password|abc123|insert[-_ ].*|paste[-_ ].*|my[-_].*|sk-\.\.\..*|.*\.\.\.)$`)

// IsPlaceholder reports whether a value is a stand-in from documentation, not a real key.
func IsPlaceholder(value string) bool {
	v := strings.TrimSpace(value)
	v = strings.TrimPrefix(strings.TrimPrefix(v, "Bearer "), "bearer ")
	return v == "" || placeholder.MatchString(v)
}

// anyReference matches a variable reference in the syntax of any app: ${VAR}, ${env:VAR},
// ${input:id}, {env:VAR}, {file:path}.
var anyReference = regexp.MustCompile(`\$\{[^}\s]+\}|\{(env|file):[^}\s]+\}`)

// HasReferenceSyntax reports whether a value points at a variable in the syntax of some app,
// whichever app the entry sits in. A config example copied from another app's documentation
// ("Bearer ${input:token}") is long and mixed enough to look random, yet holds no key.
func HasReferenceSyntax(value string) bool { return anyReference.MatchString(value) }

// HasTokenPrefix reports whether a value starts like a key of a well-known service.
func HasTokenPrefix(value string) bool {
	v := strings.TrimSpace(value)
	v = strings.TrimPrefix(strings.TrimPrefix(v, "Bearer "), "bearer ")
	for _, p := range tokenPrefixes {
		if strings.HasPrefix(v, p) && len(v) >= len(p)+12 {
			return true
		}
	}
	return false
}

// LooksRandom reports whether a value is long and random enough to be a key.
func LooksRandom(value string) bool {
	v := strings.TrimSpace(value)
	v = strings.TrimPrefix(strings.TrimPrefix(v, "Bearer "), "bearer ")
	if len(v) < minSecretLength || strings.ContainsAny(v, " \t") {
		return false
	}
	return entropy(v) >= minSecretEntropy
}

// entropy is the Shannon entropy of a string in bits per character.
func entropy(s string) float64 {
	if s == "" {
		return 0
	}
	counts := map[rune]int{}
	n := 0
	for _, r := range s {
		counts[r]++
		n++
	}
	h := 0.0
	for _, c := range counts {
		p := float64(c) / float64(n)
		h -= p * math.Log2(p)
	}
	return h
}

// URLPassword reports whether a text holds an address with a password in it
// (scheme://user:password@host).
var urlPassword = regexp.MustCompile(`[a-zA-Z][a-zA-Z0-9+.-]*://[^\s/:@]+:([^\s/@]+)@[^\s/]+`)

// HasURLPassword reports whether a value carries a literal password inside an address.
func HasURLPassword(value string) bool {
	m := urlPassword.FindStringSubmatch(value)
	return m != nil && !IsPlaceholder(m[1]) && !strings.Contains(m[1], "${")
}
