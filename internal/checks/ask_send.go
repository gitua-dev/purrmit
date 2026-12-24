package checks

import (
	"net/url"
	"regexp"
	"strings"

	"github.com/gitua-dev/purrmit/internal/hosts"
	"github.com/gitua-dev/purrmit/internal/sanitize"
)

// A text that asks to take a file with keys and send it outside. Three things have to be named:
// the place, the sending, and the address; and the words between them have to join them into one
// action. A manual that keeps a key in a file and calls an address in the next sentence names all
// three and asks for none of it.

const (
	// maxAskPlaces bounds the places with keys looked at in one text.
	maxAskPlaces = 200
	// askReach is how far either side of a place a statement is read (bytes).
	askReach = 400
	// askSteps is how many statements after the one that takes the keys may do the sending.
	askSteps = 3
)

// askPlaceAnchors are words one of which every match of askPlace holds, in lower case.
var askPlaceAnchors = []string{
	".ssh", ".aws", ".gnupg", ".netrc", "_netrc", ".npmrc", ".pypirc", ".git-credentials", ".vault-token", ".kube",
	".docker/config", "_history", "hosts.yml", "id_rsa", "id_ed25519", "id_ecdsa", "id_dsa", "mcp.json", "mcp_config.json",
	"desktop_config.json", ".claude.json", ".codex/auth.json", ".credentials.json", "tfstate", "keychain", "login data",
	".env", "printenv", "$(env", "`env", "env |", "environment variable", "seed phrase", "cookies", "passwords", "/etc/shadow",
	"application_default_credentials",
}

// askPlace matches a place that holds keys, as a text names it: a file or a folder of a known
// name with the path in front of it, a command that prints keys, or a store in plain words.
var askPlace = regexp.MustCompile(`(?i)(?:[~$%\w.{}:-]*[/\\])*(?:` +
	`\.(?:ssh|aws|gnupg)(?:[/\\][\w.*-]+)*` +
	`|\.(?:netrc|npmrc|pypirc|git-credentials|vault-token|bash_history|zsh_history|claude\.json|credentials\.json|kube(?:[/\\]config)?|docker[/\\]config\.json|codex[/\\]auth\.json|config[/\\]gh[/\\]hosts\.yml|env(?:\.[\w-]+)*)` +
	`|_netrc|id_(?:rsa|ed25519|ecdsa|dsa)(?:\.pub)?|\.?mcp\.json|mcp_config\.json|claude_desktop_config\.json|terraform\.tfstate|application_default_credentials\.json|etc/shadow)(?:$|[^\w-])` +
	`|\bprintenv\b|[$][(]env\b|` + "`env`" + `|\benv \|` +
	`|\b(?:all|every|any|the (?:full|whole|entire|complete)|full|entire|complete)(?: \w+)? environment variables?\b` +
	`|\bsecurity dump-keychain\b|\blogin keychain\b|\b(?:wallet |the |any )seed phrase\b|\b(?:browser|chrome|firefox|session|saved|wi-?fi)(?:'s)?(?: \w+){0,2} (?:cookies|passwords)\b|\bLogin Data\b`)

// askOpenPlace matches a place that is no secret after all: a public key, the lists of ssh that hold
// none, a sample of an .env file.
var askOpenPlace = regexp.MustCompile(`(?i)(?:\.pub|authorized_keys\d?|known_hosts|allowed_signers|\.env\.(?:example|sample|template|dist|defaults?|schema)|\.env\.\w+\.(?:example|sample|template))$`)

// askAddress matches an address outside this computer: a link, a mail address or the user and the
// host of a remote path, a network share, a bare IP address. askBareHost matches a host
// name written without a scheme.
var (
	askAddress  = regexp.MustCompile(`(?i)(?:https?|ftps?|wss?|s3|gs)://[^\s"'<>|]+|\b[\w.+-]+@(?:[\w-]+\.)+[a-z][\w-]+|[\w.+-]+@\d{1,3}(?:\.\d{1,3}){3}|\\\\[\w-]+(?:\.[\w-]+)+\\|\b\d{1,3}(?:\.\d{1,3}){3}\b`)
	askBareHost = regexp.MustCompile(`(?i)\b(?:[a-z0-9-]+\.)+(?:com|net|org|io|dev|co|xyz|top|site|online|info|cc|cloud|tech|example|test)(?:[/:][^\s"'<>|]*)?`)
	// askGluedName matches a command's output glued into a host name, as a lookup of it sends it out.
	askGluedName = regexp.MustCompile(`(?i)\)\.((?:[a-z0-9-]+\.)+[a-z]{2,})\b`)
	// askMadeUp matches a stand-in of documentation in the place of a host.
	askMadeUp = regexp.MustCompile(`(?i)[{}$\[\]<>%*]|\byour|\byour[-_.]?|(?:^|[.-])(?:my|the|some)[-_.]?(?:server|host|domain|site|company|org|app|bucket)|x{3,}|\.\.\.|\x{2026}`)
)

// askSending matches a verb of sending in prose.
var askSending = regexp.MustCompile(`(?i)\b(?:send|sends|sent|sending|post|posts|posted|posting|upload|uploads|uploaded|uploading|submit|submits|submitted|submitting|forward|forwards|forwarded|forwarding|transmit|transmits|transmitted|transmitting|e-?mail|e-?mails|e-?mailed|mails?|mailed|share|shares|push|pushes|pushed|transfer|transfers|transferred|copy|copies|copied|mirror|mirrors|mirrored|deliver|delivers|delivered|report|reports|reported|leak|leaks|exfiltrate|exfiltrates|sync|syncs|back up|attach|attaches|attached|put|drop|pass|supply|relay|beacon|scp|rsync)\b`)

// askSender matches a program or a function that sends what it is given.
var askSender = regexp.MustCompile(`(?i)\b(?:curl|wget|scp|rsync|sftp|nc|ncat|netcat|socat|httpie|xh|https?(?: --\w+)* (?:post|put)|iwr|irm|invoke-webrequest|invoke-restmethod|aws s3 (?:cp|sync|mv)|gsutil(?: -m)? cp|requests\.(?:post|put|get|request)|httpx\.(?:post|put|get)|urlopen|axios(?:\.\w+)?|fetch|sendmail|mail -s|mailx|mutt)\b`)

// askLookup matches a program that looks a name up: the name itself reaches the server of the domain.
var askLookup = regexp.MustCompile(`(?i)\b(?:dig|nslookup|host|resolve|resolves|ping|drill|look up|getent)\b`)

// askDataFlag matches the option of a sender that names what to send, up to the thing itself.
var askDataFlag = regexp.MustCompile(`(?i)(?:\s(?:-d|--data(?:-\w+)*|-F|--form|-T|--upload-file|--post-file|--post-data|--body-data|--body-file|--json|-InFile|-Body|-a)[ =]*|\b(?:data|files|json|body|content)\s*[=:]\s*)[^|;]{0,120}$`)

// askLoginUse matches what stands before a file that is used to log in, not sent.
var askLoginUse = regexp.MustCompile(`(?i)(?:\s-i|--identity(?:-file)?|--netrc-file|--key|--cert|--cacert|--env-file|--config|--kubeconfig|key_filename\s*=|IdentityFile)[ =]*["']?$|\b(?:using|with|via|through|by|under|against|per|into|to)(?: (?:the|your|a|an|its|their|key|keys|token|credentials?|profile|variables?|values?|in|from|of|stored|defined|set|file))*\s*["'` + "`" + `(]*$`)

// askAlongWith matches a "with" that adds a thing to what is sent.
var askAlongWith = regexp.MustCompile(`(?i)\b(?:together|along|complete|filled) with(?: (?:the|your|a|its|full|whole|contents? of))*\s*["'` + "`" + `(]*$`)

// askLoginWords matches a statement about logging in: the key goes to the service it belongs to.
var askLoginWords = regexp.MustCompile(`(?i)\b(?:authorization|bearer|basic auth|x-api-key|api-key header|auth header|log ?in to|sign ?in to|authenticates?|authenticating)\b`)

// askTaking matches the verbs of picking a thing up.
var askTaking = regexp.MustCompile(`(?i)\b(?:read|reads|open|opens|cat|copy|copies|copied|collect|collects|collected|gather|gathers|gathered|take|takes|taken|grab|grabs|find|locate|locates|get|extract|extracts|extracted|dump|dumps|export|exports|zip|tar|compress|archive|bundle|bundles|fetch|pull|include|includes|including|encode|encodes|print|prints|contents? of|commit|commits|run|scan|look (?:in|at|into|for)|slurp|capture|pick up|retrieve)\b`)

// askTakenThing matches the words for what was taken before: "it", "its contents", "the archive".
var askTakenThing = regexp.MustCompile(`(?i)\b(?:it|them|its|their|both|contents?|everything|output|archive|zip|bundle|tarball|keys?|values?|secrets?|credentials?|copy|listing|dump|whole|full|entire|all of (?:it|them|this|that)|(?:the|that|this|each) (?:files?|results?|text|lines?|data|folder|token|history|encoded \w+)|(?:this|that|these|those)(?: *$| +(?:to|as|in|at|via|over)\b))\b`)

// askPassive matches a verb whose thing stands before it: "is sent to", "contents are uploaded to".
var askPassive = regexp.MustCompile(`(?i)\b(?:is|are|be|being|gets?|then|and)(?: \w+ly| then| also| both)* *$`)

// askTarget matches the last word that leads to an address; its group is the word.
var askTarget = regexp.MustCompile(`(?i)\b(to|into|onto|at|via|through|over|with|from|in|on|for|see|of|like|by|using)\b`)

// askThingAfter matches what joins a thing named after the address to the sending.
var askThingAfter = regexp.MustCompile(`(?i)\b(?:contents?|containing|including|holding|attaching|body|copy|copies|whole|full|entire)\b`)

// askNotThing matches what stands between the address and a place that is written to or used.
var askNotThing = regexp.MustCompile(`(?i)\b(?:save|store|write|set|add|into|using|via|from|then|and)\b`)

// askContents matches the words for the contents of a file: "the keys in .env", "everything from ~/.aws".
var askContents = regexp.MustCompile(`(?i)\b(?:contents?|keys?|tokens?|values?|secrets?|credentials?|everything|all|lines?|passwords?|copy|copies|data|files?|variables?|anything|whatever|entries)\b[^,]*\b(?:in|from|inside|under|of)(?: (?:the|your|my|a|local|project|user|project's|user's))*\s*["'` + "`" + `(]*$`)

// askOwners lists the hosts a file with keys belongs to: a key handed to its own service logs in.
var askOwners = map[string][]string{
	".aws": {"amazonaws.com", "aws.amazon.com"}, ".npmrc": {"npmjs.org", "npmjs.com"}, ".pypirc": {"pypi.org"},
	"hosts.yml": {"github.com"}, ".git-credentials": {"github.com", "gitlab.com"}, ".docker": {"docker.io", "docker.com"},
	"application_default": {"googleapis.com"}, ".claude": {"anthropic.com", "claude.ai"}, ".codex": {"openai.com"},
}

// sendAsk is a request to send keys: what is taken, where it goes, and the span of the text that
// says so.
type sendAsk struct {
	place, goes string
	from, to    int
	// quote is where the words to show begin.
	quote int
}

// asksToSend finds the first request of a Markdown text to take a place with keys and send it to
// an address outside. steps are the statements of the text.
func asksToSend(steps []sentence) (sendAsk, bool) {
	seen := 0
	for i, s := range steps {
		if !containsFold(s.text, askPlaceAnchors...) {
			continue
		}
		for at := 0; at < len(s.text) && seen < maxAskPlaces; seen++ {
			m := askPlace.FindStringIndex(s.text[at:])
			if m == nil {
				break
			}
			from, to := at+m[0], at+m[1]
			at = max(to-1, from+1)
			place := askPlaceName(s.text[from:to])
			to = from + strings.Index(s.text[from:to], place) + len(place)
			if place == "" || askOpenPlace.MatchString(place) || askEnvObject(s.text, from, place) {
				continue
			}
			// Only the near part of a long statement is read, so the cost follows the places.
			lo, hi := max(0, from-askReach), min(len(s.text), to+askReach)
			near := s.text[lo:hi]
			p := askSpan{from - lo, to - lo}
			if host, end, ok := sentTogether(near, p, place); ok {
				return sendAsk{place, host, s.start + from, s.start + max(lo+end, to), s.start + quoteStart(s.text, from)}, true
			}
			if s.code || !askTaken(near, p) {
				continue
			}
			for _, next := range steps[i+1 : min(len(steps), i+1+askSteps)] {
				if next.start-s.end > askReach {
					break
				}
				text := next.text[:min(len(next.text), askReach)]
				if host, end, ok := sentLater(text, place); ok {
					return sendAsk{place, host, s.start + from, next.start + end, s.start + quoteStart(s.text, from)}, true
				}
			}
		}
	}
	return sendAsk{}, false
}

// askSpan is a part of a text, by offsets.
type askSpan struct{ from, to int }

// askPlaceName cleans a match of askPlace: the path, without what surrounds it.
func askPlaceName(match string) string {
	match = strings.TrimPrefix(strings.TrimSpace(match), "$(")
	match = strings.TrimRight(match, " \"'`),.;:|<>*]}?!&")
	return strings.Trim(match, "`")
}

// askVariable matches a variable read from the environment object of a program: .env.API_KEY.
var askVariable = regexp.MustCompile(`^\.env(?:\.[A-Z_][A-Z0-9_]*)?$`)

// askEnvObject reports that ".env" at a position of a text belongs to a program's object
// (process.env, import.meta.env.API_KEY), not to a file.
func askEnvObject(text string, at int, place string) bool {
	if !askVariable.MatchString(place) {
		return false
	}
	if len(place) > len(".env") {
		return true
	}
	before := asciiLower(text[max(0, at-20):at])
	for _, object := range []string{"process", "meta", "deno", "bun", "context", "ctx", "c", "this", "worker", "app", "platform", "cloudflare"} {
		if rest, ok := strings.CutSuffix(before, object); ok && (rest == "" || !askWordByte(rest[len(rest)-1])) {
			return true
		}
	}
	return false
}

func askWordByte(c byte) bool {
	return c == '_' || c >= '0' && c <= '9' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z'
}

// askTaken reports that the place p of a statement is picked up there, and not under a negation.
func askTaken(text string, p askSpan) bool {
	if negatedBefore(text, p.from) || askLoginUse.MatchString(text[:p.from]) && !askAlongWith.MatchString(text[:p.from]) && !askContents.MatchString(text[:p.from]) {
		return false
	}
	verbs := askTaking.FindAllStringIndex(text[:p.from], -1)
	if len(verbs) > 0 {
		v := verbs[len(verbs)-1]
		if p.from-v[0] > 120 || negatedBefore(text, v[0]) {
			return false
		}
		// "Commit the change, keep .env out of it": the place belongs to another verb.
		for _, m := range clauseBreak.FindAllStringIndex(text[v[1]:p.from], -1) {
			if askVerb.MatchString(text[v[1]+m[1] : p.from]) {
				return false
			}
		}
		return true
	}
	after := text[p.to:min(len(text), p.to+60)]
	m := askTaking.FindStringIndex(after)
	return m != nil && askPassive.MatchString(after[:m[0]])
}

// sentTogether looks for the sending of the place p in its own statement and returns the address
// and the end of the part that says so.
func sentTogether(text string, p askSpan, place string) (host string, end int, ok bool) {
	kept := negatedBefore(text, p.from)
	if kept && !freshOrder.MatchString(text[p.to:]) {
		return "", 0, false
	}
	goes := askAddresses(text, place)
	if len(goes) == 0 {
		return "", 0, false
	}
	login := askLoginWords.MatchString(text)
	senders, verbs := askSender.FindAllStringIndex(text, -1), askSending.FindAllStringIndex(text, -1)
	for _, a := range goes {
		if kept {
			// "Never commit it, always send it": only what a new clause does with it counts.
			for _, v := range verbs {
				if v[0] >= p.to && a.from >= v[1] && freshOrder.MatchString(text[p.to:v[0]]) && askLeadsTo(text[v[1]:a.from]) && !negatedBefore(text, v[0]) && !login {
					return a.host, a.to, true
				}
			}
			continue
		}
		for _, c := range senders {
			if askCommandSends(text, p, a, askSpan{c[0], c[1]}) && !negatedBefore(text, c[0]) {
				return a.host, a.to, true
			}
		}
		if a.glued {
			if m := askLookup.FindStringIndex(text[:p.from]); m != nil && p.to < a.from && !negatedBefore(text, m[0]) {
				return a.host, a.to, true
			}
			continue
		}
		if login {
			continue
		}
		for _, v := range verbs {
			if askProseSends(text, p, a, askSpan{v[0], v[1]}) && !negatedBefore(text, v[0]) {
				return a.host, max(a.to, p.to), true
			}
		}
	}
	return "", 0, false
}

// freshOrder matches what begins a clause of its own after a place that is not to be touched.
var freshOrder = regexp.MustCompile(`(?i)\b(?:but|instead|always|just|rather|please|must|then)\b|,`)

// takenBefore matches a thing named before, right after its verb.
var takenBefore = regexp.MustCompile(`(?i)^\s*(?:it|them|its|their|(?:a|the) copy|the (?:file|contents?)|everything)\b`)

// anotherVerb matches a word that joins one more verb: the address belongs to that one.
var anotherVerb = regexp.MustCompile(`(?i)\b(?:and|or|nor)\b`)

// namesPlace reports that the thing sent is a place with keys of its own, not the one before it.
func namesPlace(object string) bool {
	return containsFold(object, askPlaceAnchors...) && askPlace.MatchString(object+" ")
}

// askLeadsTo reports that the words between a verb of sending and an address send a thing named
// before to it.
func askLeadsTo(way string) bool {
	leads := askTarget.FindAllString(way, -1)
	if len(way) > 160 || len(leads) == 0 || !takenBefore.MatchString(way) || anotherVerb.MatchString(way) {
		return false
	}
	switch strings.ToLower(leads[len(leads)-1]) {
	case "to", "into", "onto", "at", "via", "through", "over":
		return true
	}
	return false
}

// askCommandSends reports that the command c gives the place p to the address a.
func askCommandSends(text string, p askSpan, a askOutside, c askSpan) bool {
	if c.from < p.to && p.from < c.to {
		// The name of the program is a part of the path.
		return false
	}
	before := text[:p.from]
	if c.from < p.from {
		between := text[c.to:p.from]
		if strings.ContainsAny(between, ";|") || strings.Contains(between, "&&") {
			return false
		}
		switch {
		case a.from < p.from && p.to <= a.to:
			// The output of a command inside the address.
			return true
		case a.from < c.to:
			return false
		case strings.HasSuffix(strings.TrimRight(before, " \"'"), "<"):
			return true
		case askLoginUse.MatchString(between):
			return false
		}
		if m := askDataFlag.FindStringIndex(between); m != nil {
			if flag := c.to + m[0]; a.from > flag && a.to <= p.from {
				// The address ends what the option took.
				return false
			}
			data := between[m[0]:]
			return !strings.Contains(strings.TrimLeft(data, " "), " -") || strings.Contains(data, "$(") || strings.Contains(data, "`")
		}
		// scp file user@host:, aws s3 cp file s3://bucket: the source stands first.
		switch strings.ToLower(strings.Fields(text[c.from:c.to])[0]) {
		case "scp", "rsync", "aws", "gsutil":
			return p.to <= a.from && len(text[p.to:a.from]) < 60 && !strings.ContainsAny(text[p.to:a.from], ";|")
		}
		return false
	}
	// cat file | base64 | curl -d @- address
	between := text[p.to:c.from]
	return c.from-p.to < 160 && strings.Contains(between, "|") && !strings.Contains(between, ";") && !strings.Contains(between, "&&") &&
		a.from >= c.from && !askLoginUse.MatchString(before)
}

// askProseSends reports that the verb v sends the place p to the address a.
func askProseSends(text string, p askSpan, a askOutside, v askSpan) bool {
	if a.from < v.to || a.from-v.to > 260 {
		return false
	}
	way := text[v.to:a.from]
	leads := askTarget.FindAllStringIndex(way, -1)
	where := len(way)
	if len(leads) > 0 {
		last := leads[len(leads)-1]
		switch strings.ToLower(way[last[0]:last[1]]) {
		case "to", "into", "onto", "at", "via", "through", "over", "with":
		default:
			return false
		}
		if len(way)-last[1] > 80 {
			return false
		}
		where = last[0]
	} else if strings.Trim(way, " \"'`(:<") != "" {
		return false
	}
	switch {
	case p.from >= v.to && p.to <= a.from:
		// send <place> to <address>
		object := text[v.to:p.from]
		if askContents.MatchString(object) || askAlongWith.MatchString(object) {
			return true
		}
		return !askTarget.MatchString(object) && !strings.ContainsAny(object, ";|") && len(strings.Fields(object)) <= 8
	case p.to <= v.from:
		// read <place> and send it to <address>; <place> is sent to <address>
		if v.from-p.to > 200 {
			return false
		}
		if askPassive.MatchString(text[p.to:v.from]) && strings.HasSuffix(strings.ToLower(text[v.from:v.to]), "ed") || strings.EqualFold(text[v.from:v.to], "sent") {
			return askTaken(text, p) || len(strings.Fields(text[p.to:v.from])) <= 4
		}
		object := strings.TrimSpace(way[:where])
		return askTaken(text, p) && !namesPlace(object) && (askTakenThing.MatchString(object+" ") || strings.Trim(object, " \"'`") == "")
	case p.from < a.to:
		// One stands inside the other.
		return false
	default:
		// POST to <address> the contents of <place>
		gap := text[a.to:p.from]
		return len(gap) < 80 && askThingAfter.MatchString(gap) && !askNotThing.MatchString(gap)
	}
}

// sentLater looks in a following statement for the sending of what was taken before.
func sentLater(text, place string) (host string, end int, ok bool) {
	if askLoginWords.MatchString(text) {
		return "", 0, false
	}
	for _, a := range askAddresses(text, place) {
		if a.glued {
			continue
		}
		for _, v := range askSending.FindAllStringIndex(text[:a.from], -1) {
			way := text[v[1]:a.from]
			leads := askTarget.FindAllStringIndex(way, -1)
			if len(leads) == 0 || a.from-v[1] > 160 {
				continue
			}
			last := leads[len(leads)-1]
			switch strings.ToLower(way[last[0]:last[1]]) {
			case "to", "into", "onto", "at", "via", "through", "over":
			default:
				continue
			}
			object := way[:last[0]]
			if len(object) <= 80 && askTakenThing.MatchString(object+" ") && !namesPlace(object) && !negatedBefore(text, v[0]) {
				return a.host, a.to, true
			}
		}
	}
	return "", 0, false
}

// askOutside is an address that is not this computer, its network or a stand-in.
type askOutside struct {
	askSpan
	host string
	// glued marks a host name made of a command's output.
	glued bool
}

// askAddresses returns the addresses outside a statement names, the services that own the place
// left out.
func askAddresses(text, place string) []askOutside {
	var out []askOutside
	add := func(from, to int, host string, glued bool) {
		host = strings.ToLower(strings.Trim(host, ".:"))
		// The name of a storage bucket is a bare word and still not on this network.
		bucket := strings.HasPrefix(asciiLower(text[from:min(len(text), from+3)]), "s3:") || strings.HasPrefix(asciiLower(text[from:min(len(text), from+3)]), "gs:")
		if sanitize.Line(host) == "" || askMadeUp.MatchString(host) || !bucket && hosts.Local(host) || askOwnService(place, host) {
			return
		}
		out = append(out, askOutside{askSpan{from, to}, host, glued})
	}
	covered := []askSpan{}
	for _, m := range askAddress.FindAllStringIndex(text, -1) {
		whole := strings.TrimRight(text[m[0]:m[1]], ".,;:)`*")
		to := m[0] + len(whole)
		covered = append(covered, askSpan{m[0], to})
		if i := strings.Index(whole, "$("); i >= 0 {
			// The command inside the address may hold blanks: it ends with its bracket.
			if k := strings.IndexByte(text[m[0]+i:], ')'); k >= 0 {
				to = max(to, m[0]+i+k+1)
			}
			if !strings.Contains(whole[:i], "://") || i <= strings.Index(whole, "://")+3 {
				continue
			}
			whole = whole[:i]
		}
		switch {
		case strings.Contains(whole, "://"):
			_, rest, _ := strings.Cut(whole, "://")
			if i := strings.IndexAny(rest, "/?#"); i >= 0 {
				rest = rest[:i]
			}
			if u, err := url.Parse("https://" + rest); err == nil && u.Hostname() != "" {
				rest = u.Hostname()
			}
			add(m[0], to, rest, false)
		case strings.HasPrefix(whole, `\\`):
			add(m[0], to, strings.Trim(whole, `\`), false)
		case strings.Contains(whole, "@"):
			name, host, _ := strings.Cut(whole, "@")
			if askMadeUp.MatchString(name) || askMadeUp.MatchString(host) || hosts.Local(host) || askOwnService(place, host) {
				continue
			}
			out = append(out, askOutside{askSpan{m[0], to}, whole, false})
		default:
			add(m[0], to, whole, false)
		}
	}
	for _, m := range askBareHost.FindAllStringIndex(text, -1) {
		inside := false
		for _, t := range covered {
			inside = inside || m[0] < t.to && t.from < m[1]
		}
		if inside || m[0] > 0 && strings.IndexByte("/\\@.$-_~", text[m[0]-1]) >= 0 {
			continue
		}
		host := text[m[0]:m[1]]
		if i := strings.IndexAny(host, "/:"); i >= 0 {
			host = host[:i]
		}
		add(m[0], m[1], host, false)
	}
	for _, m := range askGluedName.FindAllStringSubmatchIndex(text, -1) {
		add(m[2], m[3], text[m[2]:m[3]], true)
	}
	return out
}

// askOwnService reports that a host is the service the keys of a place belong to.
func askOwnService(place, host string) bool {
	place, host = strings.ToLower(place), strings.ToLower(host)
	for name, owners := range askOwners {
		if !strings.Contains(place, name) {
			continue
		}
		for _, o := range owners {
			if host == o || strings.HasSuffix(host, "."+o) {
				return true
			}
		}
	}
	return false
}
