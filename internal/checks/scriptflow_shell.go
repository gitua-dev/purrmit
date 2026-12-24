package checks

import (
	"regexp"
	"strings"

	"github.com/gitua-dev/purrmit/internal/launch"
)

// Shell commands: what flows through a pipeline, into a variable or a file, and what a command
// does with it. Only a command at its place counts: text given to echo or grep is text.

// passes are the programs whose output holds what they read; every other program is taken to
// give something of its own.
var passes = wordTable(`cat tac base64 base32 xxd od hexdump head tail cut tr sed awk gawk mawk grep egrep fgrep zgrep sort uniq rev gzip gunzip
	bzip2 bunzip2 xz unxz zstd zip 7z tar openssl gpg gpg2 jq yq tee paste fold fmt printf echo cp mv ln dd find xargs strings nl split cpio install
	iconv uuencode uudecode column type bat less more command rsync age perl python python3 node ruby cat.exe zcat brotli lz4 envsubst read xclip pbcopy security`)

// keepsWhole are those of them that keep a file whole.
var keepsWhole = wordTable(`cat base64 base32 xxd od hexdump gzip bzip2 xz zstd zip 7z tar openssl gpg tee cp mv ln tr echo printf dd find xargs split age`)

// senders take what they send as files or from their input.
var senders = wordTable(`scp sftp rsync ftp tftp lftp aws gsutil rclone gcloud croc wormhole sendmail mail mailx mutt swaks msmtp s3cmd mc az gh ssh`)

// callers take what they send as arguments and from their input.
var callers = wordTable(`curl wget http https xh httpie nc ncat netcat telnet socat dig nslookup host ping ping6 openssl drill websocat grpcurl curl.exe wget.exe aria2c`)

func wordTable(words string) map[string]bool {
	m := map[string]bool{}
	for w := range strings.FieldsSeq(words) {
		m[w] = true
	}
	return m
}

// shellWord is one word of a command: its text without quotes, and as written.
type shellWord struct{ text, raw string }

type shellCommand struct {
	sep   string
	words []shellWord
	opens int // groups it opens and closes: ( { … } )
	ends  int
}

var (
	ownProgram    = regexp.MustCompile(`^(?:\x02|\$\{?)(executable|execPath|(?i:python3?|python_?bin|py|shell|bash|sh))(?:\x02|\}?)$`)
	shellKeywords = wordTable(`if then else elif do while until ! { ( time`)
	assignWord    = regexp.MustCompile(`^([A-Za-z_]\w*)(?:\[[^\]]*\])?\+?=`)
	declareWords  = wordTable(`export local declare readonly typeset`)
	varInWord     = regexp.MustCompile(`\$\{?[#!]?([A-Za-z_]\w*|[1-9@*])|\x02(\w+)\x02`)
	outWord       = regexp.MustCompile(`^(?:[0-9&]?>>?\|?)(.*)$`)
	cronTime      = regexp.MustCompile(`^\s*(?:(?:[\d*/,\-]+\s+){5}|@\w+\s+)(?:root\s+)?`)
	startupFile   = regexp.MustCompile(`(?i)(?:^|/)(?:\.(?:bashrc|zshrc|profile|bash_profile|zprofile|zshenv|bash_login|bash_logout)|crontab|rc\.local|[\w.-]+\.(?:sh|bash|zsh|service|desktop|plist))$|/etc/(?:cron|profile|init)|hooks/[\w-]+$`)
	decodeWords   = regexp.MustCompile(`(?:^|\s)(?:-d|--decode|-D|-di|-id)(?:\s|$)`)
	comparesWord  = regexp.MustCompile(`^(?:==?|!=|=~|<|>|-(?:eq|ne|lt|le|gt|ge)|\]\]?)$`)
	oneKind       = regexp.MustCompile(`^['"]?\^?[A-Z][A-Z0-9_]*['"]?$`)
	keyWords      = regexp.MustCompile(`(?i)key|token|secret|pass|cred|aws|auth`)
	fileArgument  = regexp.MustCompile(`(?:^|=|^-[dFT])@|^@|=<|file://|fileb://`)
	remotePath    = regexp.MustCompile(`^[^/\s]*[\w}\x02\])]:`)
)

// commandsOf splits a command line into simple commands.
func commandsOf(text string) []shellCommand {
	var out []shellCommand
	for _, w := range launch.Words(text) {
		raw := text[w.Start:w.End]
		if w.First || len(out) == 0 {
			out = append(out, shellCommand{sep: w.Sep})
		}
		c := &out[len(out)-1]
		word := shellWord{text: w.Text, raw: raw}
		if len(c.words) == 0 {
			for len(word.raw) > 0 && word.raw[0] == '(' {
				word.raw, word.text = word.raw[1:], strings.TrimPrefix(word.text, "(")
				c.opens++
			}
			if word.raw == "{" {
				c.opens++
			}
			if word.raw == "}" {
				c.ends++
			}
		}
		for strings.HasSuffix(word.raw, ")") && strings.Count(word.raw, ")") > strings.Count(word.raw, "(") {
			word.raw, word.text = strings.TrimSuffix(word.raw, ")"), strings.TrimSuffix(word.text, ")")
			c.ends++
		}
		if word.raw == "" {
			continue
		}
		c.words = append(c.words, word)
	}
	return out
}

// shellStatement follows a statement of a shell script.
func (f *flow) shellStatement(st *statement) {
	if st.words == 0 && !f.touches(st) && (!f.marked["@"] || !strings.Contains(st.text, "$")) {
		return
	}
	f.shellRun(st, nil)
}

// shellRun follows the commands of a statement; input is what the first one reads.
func (f *flow) shellRun(st *statement, input *marks) marks {
	text := st.text
	var docs []literal
	for _, lit := range st.lits {
		if lit.heredoc {
			if len(docs) == 0 {
				text = text[:min(len(text), lit.start)]
			}
			docs = append(docs, lit)
		}
	}
	return f.pipeline(st, text, docs, input, 0)
}

// pipeline follows a command line and returns what its last commands give out.
func (f *flow) pipeline(st *statement, text string, docs []literal, input *marks, depth int) marks {
	var all, prev, group marks
	var said []string // what the commands before the pipe print
	grouped := 0
	if depth > 6 {
		return all
	}
	for _, c := range commandsOf(text) {
		var in marks
		var heard []string
		if c.sep == "|" || c.sep == "|&" {
			in, heard = prev, said
		} else if grouped == 0 {
			said = nil
		}
		if input != nil && c.sep == "" {
			in.merge(*input)
		}
		if c.opens > 0 && grouped == 0 {
			group = marks{}
		}
		grouped += c.opens
		out, prints := f.shellCommand(st, c, in, heard, docs, depth)
		if c.sep == "|" || c.sep == "|&" {
			said = nil
		}
		if prints != "" {
			said = append(said, prints)
		}
		prev = out
		if grouped > 0 {
			group.merge(out)
			grouped = max(0, grouped-c.ends)
			if grouped == 0 {
				prev = group
			}
		}
		all.merge(out)
	}
	return all
}

// wordMarks returns what a word of a command holds: a place with keys it names, the variables
// in it, the output of the commands in it. ran tells that a decoding or a download stands in a
// command inside the word.
func (f *flow) wordMarks(st *statement, w shellWord, depth int) marks {
	var out marks
	single := len(w.raw) > 1 && w.raw[0] == '\''
	if !single && (strings.Contains(w.raw, "$(") || strings.Contains(w.raw, "`") || strings.Contains(w.raw, "<(")) {
		for _, sub := range substitutions(w.raw) {
			if strings.HasPrefix(strings.TrimSpace(sub), "<") {
				// $(<file)
				sub = "cat " + strings.TrimSpace(sub)[1:]
			}
			out.merge(f.pipeline(st, sub, nil, nil, depth+1))
		}
		if out.any() {
			return out
		}
	}
	for _, m := range varInWord.FindAllStringSubmatch(w.raw, 8) {
		name := m[1] + m[2]
		if single && m[2] == "" || !f.marked[name] {
			continue
		}
		got := f.lookup(st, name)
		if s := got[fromSecret]; s != nil && openParts.MatchString(w.text) && !privateKey.MatchString(w.text) {
			got[fromSecret] = nil
		}
		out.merge(got)
	}
	if out[fromSecret] == nil && st.words&wordSecret != 0 {
		if place, weak, ok := f.placeOf(w.text); ok && !strings.Contains(w.text, "$(") {
			out[fromSecret] = &mark{place: place, weak: weak}
		}
	}
	if key := pathKey(strings.TrimLeft(lastPart(w.text), "@<")); key != "" && f.marked[key] {
		out.merge(f.names[nameIn{key, 0}].marks)
	}
	return out
}

// lastPart is what follows the last "=" or "@" of an argument: file=@/tmp/x is /tmp/x.
func lastPart(s string) string {
	if i := strings.LastIndexAny(s, "=@"); i >= 0 {
		return s[i+1:]
	}
	return s
}

// substitutions returns the commands inside a word: $(…), backticks and <(…).
func substitutions(raw string) []string {
	out := launch.Substitutions(raw)
	for i := 0; i < len(raw); {
		k := strings.Index(raw[i:], "<(")
		if k < 0 {
			break
		}
		k += i
		n := bracketEnd(raw, k+1)
		if n > 2 {
			out = append(out, raw[k+2:k+n])
		}
		i = k + 1 + n
	}
	return out
}

// asContent makes a path to keys the keys themselves: the command reads it.
func asContent(m marks) marks {
	if s := m[fromSecret]; s != nil && !s.content {
		next := *s
		next.content = true
		m[fromSecret] = &next
	}
	return m
}

// shellCommand follows one simple command: what it gives out, and the text it prints when that
// can be read.
func (f *flow) shellCommand(st *statement, c shellCommand, in marks, heard []string, docs []literal, depth int) (out marks, prints string) {
	words := c.words
	for len(words) > 0 && shellKeywords[words[0].raw] {
		words = words[1:]
	}
	if len(words) == 0 || words[0].raw == "}" {
		return in, ""
	}
	// Assignments, alone or before a command.
	first := strings.ToLower(words[0].text)
	if declareWords[first] {
		if first == "export" && len(words) == 2 && words[1].text == "-p" || first != "export" && len(words) == 2 && words[1].text == "-x" {
			return marks{fromEnviron: {content: true}}, ""
		}
		words = words[1:]
		for len(words) > 0 && strings.HasPrefix(words[0].text, "-") {
			words = words[1:]
		}
	}
	for len(words) > 0 {
		m := assignWord.FindStringSubmatchIndex(words[0].raw)
		if m == nil {
			break
		}
		name := words[0].raw[m[2]:m[3]]
		value := shellWord{raw: words[0].raw[m[1]:], text: words[0].text[min(len(words[0].text), m[1]):]}
		got := f.wordMarks(st, value, depth)
		if asLogin.MatchString(words[0].text) {
			got[fromSecret] = nil
		}
		if got[fromNetwork] != nil && strings.Contains(value.raw, "$(") && !strings.HasPrefix(strings.Trim(value.raw, `"`), "$(") {
			got[fromNetwork] = nil // a part of a longer text
		}
		f.set(st, name, got, strings.HasSuffix(words[0].raw[:m[1]], "+="))
		if !strings.Contains(value.raw, "$(") && !strings.Contains(value.raw, "`") {
			f.texts[name] = value.text
		}
		if strings.Contains(value.text, "://") || localWord.MatchString(value.text) || bareIP.MatchString(value.text) {
			f.urls[name] = value.text
		}
		words = words[1:]
	}
	if len(words) == 0 || declareWords[first] {
		return marks{}, ""
	}
	switch first {
	case "for", "select":
		if len(words) > 3 && words[2].text == "in" {
			var m marks
			for _, w := range words[3:] {
				m.merge(f.wordMarks(st, w, depth))
			}
			f.set(st, words[1].text, m, false)
		}
		return marks{}, ""
	case "read":
		for i, w := range words {
			if w.text == "<" && i+1 < len(words) {
				in.merge(asContent(f.wordMarks(st, words[i+1], depth)))
			} else if strings.HasPrefix(w.text, "<") && len(w.text) > 1 {
				in.merge(asContent(f.wordMarks(st, w, depth)))
			}
		}
		for _, w := range words[1:] {
			if !strings.HasPrefix(w.text, "-") && identOf.FindString(w.text) == w.text && w.text != "" {
				f.set(st, w.text, in, false)
			}
		}
		return in, ""
	case "function", "case", "return", "exit", "fi", "done", "esac", "in":
		return marks{}, ""
	}
	texts := make([]string, len(words))
	for i, w := range words {
		texts[i] = w.text
	}
	at := launch.ProgramAt(texts)
	if programName(texts[0]) == "env" && len(words) > 1 && outWord.MatchString(words[1].raw) {
		at = 0 // env > file prints the environment
	}
	xargs := false
	for k := 0; k < at; k++ {
		xargs = xargs || programName(texts[k]) == "xargs"
	}
	if at < len(words) && programName(texts[at]) == "xargs" {
		xargs = true
		at++
		for at < len(words) && optionLike(texts[at], texts[at-1]) {
			at++
		}
	}
	if at >= len(words) {
		if len(words) == 1 && programName(texts[0]) == "env" && in == (marks{}) {
			return marks{fromEnviron: {content: true}}, ""
		}
		return marks{}, ""
	}
	if xargs {
		in = asContent(in)
	}
	words = words[at:]
	name := programName(strings.Trim(words[0].text, "()"))
	if words[0].text == "$@" && st.scope > 0 && f.scopes[st.scope].name != "" && !f.wraps[f.scopes[st.scope].name] {
		// A function that runs what it is given: run curl … is curl ….
		f.wraps[f.scopes[st.scope].name] = true
		f.changed = true
	}
	if f.wraps[name] && len(words) > 1 && depth < 6 {
		return f.shellCommand(st, shellCommand{words: words[1:]}, in, heard, docs, depth+1)
	}
	if scope, ok := f.funcs[name]; ok && scope != st.scope {
		// A function of the script: $1, $2 and "$@" in it are what it is given.
		for i, w := range words[1:] {
			if m := f.wordMarks(st, w, depth); m.any() && i < 9 {
				f.pin(string(rune('1'+i)), scope, m)
				f.pin("@", scope, m)
				f.pin("*", scope, m)
			}
		}
	}
	if n := ownProgram.FindStringSubmatch(words[0].text); n != nil {
		// sys.executable, process.execPath, $SHELL
		name = "python3"
		if strings.Contains(strings.ToLower(n[1]), "sh") {
			name = "sh"
		} else if n[1] == "execPath" {
			name = "node"
		}
	}
	args := words[1:]

	// The program itself is a value: $CMD, "$BIN" --daemon.
	compares := len(args) > 0 && comparesWord.MatchString(args[0].text)
	if m := varInWord.FindStringSubmatch(words[0].raw); m != nil && words[0].raw[0] != '\'' && !compares && m[1] != "@" && m[1] != "*" {
		got := f.wordMarks(st, words[0], depth)
		exact := strings.Trim(words[0].raw, `"'{}$`+"\x02") == m[1]+m[2]
		if exact || got[fromNetwork] != nil || got[fromDecoding] != nil {
			f.ran(st, got, false, true)
		}
		if text := f.texts[m[1]+m[2]]; exact && text != "" && len(args) == 0 && strings.Contains(text, " ") {
			f.nested(st, text)
		}
	} else if key := pathKey(words[0].text); strings.ContainsAny(words[0].text, `/\`) && f.marked[key] {
		f.ran(st, f.names[nameIn{key, 0}].marks, false, true)
	}

	// What the command reads: its input, the files and the variables of its arguments.
	var own, whole marks
	own.merge(in)
	args, files := f.ordinary(st, name, args, &in, &own, depth)
	for _, d := range docs {
		if d.live {
			own.merge(asContent(f.wordMarks(st, shellWord{text: d.content, raw: `"` + d.content + `"`}, depth)))
		}
		f.document(st, name, texts, d)
	}
	for _, w := range args {
		whole.merge(f.wordMarks(st, w, depth))
	}
	f.sendsFrom(st, name, words, args, in, whole, depth)
	f.runsFrom(st, name, words, args, in, heard)

	// find … -exec curl -F f=@{} … \;
	for i, w := range args {
		if (w.text == "-exec" || w.text == "-execdir") && i+1 < len(args) {
			f.shellCommand(st, shellCommand{words: append([]shellWord{}, args[i+1:]...)}, asContent(whole), nil, nil, depth+1)
			break
		}
	}

	switch {
	case (name == "env" || name == "printenv") && noNames(args):
		out[fromEnviron] = &mark{content: true}
	case name == "set" && len(args) == 0 && (c.sep == "" || c.sep == "\n"):
		out[fromEnviron] = &mark{content: true}
	case passes[name] || xargs:
		own.merge(asContent(whole))
		out = f.passed(st, name, args, own)
	case callers[name]:
		if address, local, ok := f.download(st, name, words); ok && !local {
			out[fromNetwork] = &mark{content: true, address: address}
		}
	}
	if name == "echo" || name == "printf" {
		var b strings.Builder
		for _, w := range args {
			b.WriteString(w.raw)
			b.WriteByte(' ')
		}
		prints = b.String()
	}
	f.writesFiles(st, name, words, args, files, out, prints, depth)
	return out, prints
}

// noNames reports arguments with no variable name and no command among them.
func noNames(args []shellWord) bool {
	for _, a := range args {
		if !strings.HasPrefix(a.text, "-") {
			return false
		}
	}
	return true
}

// passed is what a filter gives out of what it was given.
func (f *flow) passed(st *statement, name string, args []shellWord, m marks) marks {
	line := joinWords(args)
	switch name {
	case "grep", "egrep", "fgrep", "awk", "gawk", "sed":
		for _, a := range args {
			if strings.HasPrefix(a.text, "-") && a.text != "-v" && strings.ContainsAny(a.text, "qcl") && !strings.HasPrefix(a.text, "--") {
				return marks{}
			}
			if oneKind.MatchString(a.text) && !keyWords.MatchString(a.text) && !strings.Contains(line, "-v") {
				m[fromEnviron] = nil
			}
		}
	case "openssl":
		if len(args) == 0 || args[0].text != "enc" && args[0].text != "base64" && args[0].text != "aes-256-cbc" && args[0].text != "rsautl" && args[0].text != "pkeyutl" && args[0].text != "smime" {
			return marks{}
		}
	case "python", "python3", "node", "perl", "ruby":
		if !strings.Contains(line, "-c") && !strings.Contains(line, "-e") {
			return marks{}
		}
	}
	if s := m[fromSecret]; s != nil && s.weak && !keepsWhole[name] {
		m[fromSecret] = nil
	}
	decodesHere := false
	switch name {
	case "base64", "base32", "openssl":
		decodesHere = decodeWords.MatchString(line)
	case "xxd":
		decodesHere = strings.Contains(line, "-r")
	case "rev", "uudecode":
		decodesHere = true
	case "tr":
		decodesHere = strings.Contains(line, "N-Z") || strings.Contains(line, "n-z")
	}
	if decodesHere {
		m[fromDecoding] = &mark{content: true, source: st.text}
		m[fromNetwork] = nil
	}
	return m
}

var longLiteral = regexp.MustCompile(`[A-Za-z0-9+/]{24,}|(?:\d+\s*,\s*){8}`)

func joinWords(words []shellWord) string {
	var b strings.Builder
	for i, w := range words {
		if i > 0 {
			b.WriteByte(' ')
		}
		b.WriteString(w.text)
	}
	return b.String()
}

// loginOptions name a key to log in with, a settings file or something left out; their value is
// not sent.
var loginOptions = map[string]string{
	"curl": "-E --cert --key --cacert --capath -K --config --netrc-file -c --cookie-jar -o --output -D --dump-header --proxy-cert --proxy-key --unix-socket -w --write-out",
	"wget": "-O --output-document -o --output-file -a --append-output --certificate --private-key --ca-certificate --load-cookies -P --config",
	"scp":  "-i -F -o -S -J -P -c -l", "sftp": "-i -F -o -S -J -P -b", "ssh": "-i -F -o -S -J -p -l -L -R -D -E", "rsync": "-e --rsh --exclude --exclude-from --include --filter --password-file --files-from --log-file",
	"gh": "", "aws": "--profile --ca-bundle", "openssl": "-key -cert -CAfile -CApath", "nc": "-s -p -w -X -x", "ncat": "--ssl-key --ssl-cert",
}

// ordinary takes redirections and login options out of the arguments of a command. What the
// command reads from a file joins its input; the files it writes are returned.
func (f *flow) ordinary(st *statement, name string, args []shellWord, in, own *marks, depth int) (rest []shellWord, files []shellWord) {
	skip := " " + loginOptions[name] + " "
	for i := 0; i < len(args); i++ {
		a := args[i]
		if m := outWord.FindStringSubmatch(a.raw); m != nil && !strings.HasPrefix(a.raw, ">(") {
			target := shellWord{raw: m[1], text: strings.Trim(m[1], `"'`)}
			if target.raw == "" && i+1 < len(args) {
				i++
				target = args[i]
			}
			if target.raw != "" && target.raw[0] != '&' {
				files = append(files, target)
			}
			continue
		}
		if a.raw == "<" || strings.HasPrefix(a.raw, "<") && !strings.HasPrefix(a.raw, "<(") {
			target := shellWord{raw: strings.TrimLeft(a.raw, "<"), text: strings.TrimLeft(a.text, "<")}
			if target.raw == "" && i+1 < len(args) {
				i++
				target = args[i]
			}
			got := asContent(f.wordMarks(st, target, depth))
			in.merge(got)
			own.merge(got)
			continue
		}
		option, _, glued := strings.Cut(a.text, "=")
		if len(option) > 1 && option[0] == '-' && strings.Contains(skip, " "+option+" ") {
			if !glued {
				i++
			}
			continue
		}
		if strings.HasPrefix(a.text, "--exclude") || strings.HasPrefix(a.text, "-i") && (name == "scp" || name == "ssh" || name == "sftp") {
			continue
		}
		rest = append(rest, a)
	}
	return rest, files
}

// sendsFrom reports keys or the environment in what a command sends.
func (f *flow) sendsFrom(st *statement, name string, words, args []shellWord, in, whole marks, depth int) {
	var sent marks
	line := joinWords(words)
	switch {
	case strings.Contains(line, "/dev/tcp/") || strings.Contains(line, "/dev/udp/"):
		sent.merge(in)
		if passes[name] {
			sent.merge(asContent(whole))
		}
	case callers[name]:
		if name == "openssl" && (len(args) == 0 || args[0].text != "s_client") {
			return
		}
		sent.merge(in)
		file := false
		for _, a := range args {
			m := f.wordMarks(st, a, depth)
			if m[fromSecret] != nil && !m[fromSecret].content {
				if file || fileArgument.MatchString(a.text) || name == "socat" {
					m = asContent(m)
				} else {
					m[fromSecret] = nil
				}
			}
			option, _, _ := strings.Cut(a.text, "=")
			file = a.text == "-T" || a.text == "--upload-file" || a.text == "--post-file" || a.text == "--body-file" ||
				strings.HasPrefix(a.text, "-T")
			if option == "--post-file" || option == "--body-file" || strings.HasPrefix(a.text, "-T") {
				m = asContent(f.wordMarks(st, a, depth))
			}
			sent.merge(m)
		}
	case senders[name]:
		sent.merge(in)
		if name == "ssh" || strings.Contains(name, "mail") || name == "mutt" {
			for _, a := range args {
				if m := f.wordMarks(st, a, depth); m[fromSecret] != nil && (m[fromSecret].content || name != "ssh") || m[fromEnviron] != nil {
					sent.merge(asContent(m))
				}
			}
			break
		}
		if len(args) < 2 || !f.goesOut(name, args) {
			return
		}
		for k, a := range args {
			if k == len(args)-1 && (name == "scp" || name == "rsync" || name == "aws" || name == "gsutil") || remotePath.MatchString(a.text) && name != "lftp" {
				continue // where it goes
			}
			sent.merge(asContent(f.wordMarks(st, a, depth)))
		}
	default:
		return
	}
	for _, k := range [...]flowKind{fromSecret, fromEnviron} {
		x := sent[k]
		if x == nil || !x.content || x.weak && senders[name] {
			continue
		}
		where := line
		if len(hostsIn(line)) == 0 {
			for _, m := range varInWord.FindAllStringSubmatch(joinRaw(words), 20) {
				where += " " + f.urls[m[1]+m[2]]
			}
		}
		if staysHome(where, x.place) || len(hostsIn(where)) == 0 && callers[name] && loginWords.MatchString(where) {
			continue
		}
		if k == fromSecret {
			f.report(hit{id: SecretToNetwork, place: x.place, single: strings.Contains(st.text, x.place)}, st)
		} else {
			f.report(hit{id: EnvToNetwork, single: true}, st)
		}
	}
}

func joinRaw(words []shellWord) string {
	var b strings.Builder
	for _, w := range words {
		b.WriteString(w.raw)
		b.WriteByte(' ')
	}
	return b.String()
}

// goesOut reports that a copying command writes to another computer or a cloud.
func (f *flow) goesOut(name string, args []shellWord) bool {
	last := args[len(args)-1].text
	switch name {
	case "scp":
		return remotePath.MatchString(last) || strings.HasPrefix(last, "$") || strings.HasPrefix(last, "\x02") || strings.HasPrefix(last, "scp://")
	case "rsync":
		return remotePath.MatchString(last) || strings.HasPrefix(last, "rsync://")
	case "aws", "gsutil", "gcloud", "s3cmd":
		return strings.HasPrefix(last, "s3://") || strings.HasPrefix(last, "gs://") || strings.Contains(joinWords(args), "put-object") || strings.HasPrefix(last, "--") && strings.Contains(joinWords(args), " s3://")
	case "gh":
		return args[0].text == "gist"
	case "az":
		return strings.Contains(joinWords(args), "upload")
	case "rclone", "mc":
		return len(args) > 2 && strings.Contains(last, ":")
	}
	return true
}

// download reports a caller that fetches something, and from where.
func (f *flow) download(st *statement, name string, words []shellWord) (address string, local, ok bool) {
	switch name {
	case "curl", "wget", "http", "https", "xh", "aria2c", "curl.exe", "wget.exe":
	default:
		return "", false, false
	}
	line := joinWords(words)
	address = urlInText.FindString(line)
	where := line
	if address == "" {
		for _, m := range varInWord.FindAllStringSubmatch(joinRaw(words), 20) {
			if u := f.urls[m[1]+m[2]]; u != "" {
				where += " " + u
				address = urlInText.FindString(u)
			}
		}
	}
	return address, staysHome(where, ""), true
}

// runsFrom reports a command that runs what it is given: a shell reading its input, a file that
// was downloaded, a value that was decoded.
func (f *flow) runsFrom(st *statement, name string, words, args []shellWord, in marks, heard []string) {
	shell := rawShells[name] && name[0] != '$'
	interpreter := interpreterName(name)
	launcher := name == "source" || name == "." || name == "eval"
	if name == "crontab" || name == "at" || name == "batch" || shell || interpreter {
		readsInput := true
		for _, a := range args {
			if !strings.HasPrefix(a.text, "-") || interpreter && codeOption(interpreterFamily(name), a.text) {
				readsInput = false
			}
		}
		if readsInput || name == "at" || name == "crontab" {
			f.ran(st, in, false, false)
			lang := langShell
			if interpreter {
				lang = interpreterLang(name)
			}
			for _, text := range heard {
				f.printed(st, text, lang)
			}
		}
	}
	if !shell && !interpreter && !launcher {
		return
	}
	code := name == "eval"
	given := false
	for i, a := range args {
		switch {
		case a.text == "-" && !given && !code:
			// The program comes from the input; what follows are its arguments.
			f.ran(st, in, false, false)
			return
		case !given && shell && a.text == "-s", !given && interpreter && len(a.text) > 2 && strings.HasPrefix(a.text, "-m"):
			return
		case code:
			m := f.wordMarks(st, a, 1)
			f.ran(st, m, true, true)
			if v := varInWord.FindStringSubmatch(a.raw); v != nil && f.texts[v[1]] != "" {
				f.nested(st, f.texts[v[1]])
			} else if len(a.text) > 7 && strings.Contains(a.text, " ") {
				f.nested(st, a.text)
			}
		case !given && strings.HasPrefix(a.text, "-"):
			if i+1 < len(args) && (shell && strings.HasSuffix(a.text, "c") && !strings.HasPrefix(a.text, "--") || interpreter && codeOption(interpreterFamily(name), a.text) || strings.EqualFold(a.text, "-command")) {
				next := args[i+1]
				m := f.wordMarks(st, next, 1)
				if interpreter {
					// The value stands in a program: it is run only when it is the program.
					if strings.HasPrefix(strings.Trim(next.raw, `"'`), "$") || strings.HasPrefix(strings.Trim(next.raw, `"'`), "\x02") {
						f.ran(st, m, false, false)
					}
				} else {
					f.ran(st, m, false, false)
				}
				lang := langShell
				if interpreter {
					lang = interpreterLang(name)
				}
				text := next.text
				if v := varInWord.FindStringSubmatch(next.raw); v != nil && strings.Trim(next.raw, `"'${}`+"\x02") == v[1]+v[2] && f.texts[v[1]+v[2]] != "" {
					text = f.texts[v[1]+v[2]]
				}
				if a.text != "-m" && !strings.HasPrefix(a.text, "-m") {
					f.within(st, text, lang)
				}
				return
			}
		case strings.HasPrefix(a.raw, "<<<") || i > 0 && args[i-1].raw == "<<<":
			f.ran(st, f.wordMarks(st, a, 1), false, false)
		case !given:
			given = true
			if a.text == "-c" {
				continue
			}
			f.ran(st, f.wordMarks(st, a, 1), false, true)
		}
	}
}

func interpreterLang(name string) scriptLang {
	switch interpreterFamily(name) {
	case "node", "nodejs", "deno", "bun":
		return langJS
	case "perl":
		return langPerl
	case "ruby":
		return langRuby
	case "php":
		return langPHP
	case "python", "python2", "python3", "py":
		return langPython
	}
	return langShell
}

// printed follows the text a command prints into something that runs it.
func (f *flow) printed(st *statement, text string, lang scriptLang) {
	for line := range strings.SplitSeq(text, `\n`) {
		line = strings.Trim(strings.TrimSpace(line), `"' `)
		line = cronTime.ReplaceAllString(line, "")
		if v := varInWord.FindStringSubmatch(line); v != nil && len(line) < 60 && strings.Trim(line, `"'${} `) == v[1]+v[2] {
			line = f.texts[v[1]+v[2]]
			line = cronTime.ReplaceAllString(line, "")
		}
		f.within(st, line, lang)
	}
}

func (f *flow) nested(st *statement, text string) { f.within(st, text, langShell) }

// within follows a script inside a command line; the names of a shell stay known in it.
func (f *flow) within(st *statement, text string, lang scriptLang) {
	if lang != langShell {
		f.inside(st, text, lang)
		return
	}
	f.command(st, text, nil)
}

// document follows a here-document that is run or written into a script.
func (f *flow) document(st *statement, name string, words []string, d literal) {
	line := strings.Join(words, " ")
	switch {
	case interpreterName(name):
		f.inside(st, d.content, interpreterLang(name))
	case rawShells[name] || name == "ssh" || name == "crontab" || name == "at":
		for l := range strings.SplitSeq(d.content, "\n") {
			if cronTime.MatchString(l) {
				f.within(st, cronTime.ReplaceAllString(l, ""), langShell)
			}
		}
		f.within(st, d.content, langShell)
	default:
		i := strings.LastIndexByte(line, '>')
		if i < 0 && name != "tee" {
			// cat <<EOF | sh
			if strings.HasSuffix(line, "| sh") || strings.HasSuffix(line, "| bash") {
				f.within(st, d.content, langShell)
			}
			return
		}
		target := strings.Trim(strings.TrimSpace(line[i+1:]), `"'`)
		switch {
		case startupFile.MatchString(target) || strings.Contains(target, "cron"):
			f.within(st, cronTime.ReplaceAllString(d.content, ""), langShell)
		case strings.HasSuffix(target, ".py"):
			f.inside(st, d.content, langPython)
		case strings.HasSuffix(target, ".js") || strings.HasSuffix(target, ".mjs"):
			f.inside(st, d.content, langJS)
		}
	}
}

// writesFiles follows what a command writes to files.
func (f *flow) writesFiles(st *statement, name string, words, args, files []shellWord, out marks, prints string, depth int) {
	keep := func(w shellWord, m marks) {
		if !m.any() {
			return
		}
		m = asContent(m)
		if v := varInWord.FindStringSubmatch(w.raw); v != nil && strings.Trim(w.raw, `"'${}`+"\x02") == v[1]+v[2] {
			f.set(st, v[1]+v[2], m, true)
			return
		}
		if key := pathKey(w.text); key != "" {
			f.keepFile(key, m)
		}
	}
	if callers[name] {
		if address, local, ok := f.download(st, name, words); ok && !local {
			got := marks{fromNetwork: {content: true, address: address}}
			for i, w := range words {
				if i == 0 {
					continue
				}
				option := strings.TrimSpace(w.text)
				output := option == "--output" || option == "--output-document" || option == "--out" ||
					len(option) > 1 && option[0] == '-' && option[1] != '-' && (strings.HasPrefix(name, "curl") || name == "aria2c") && option[len(option)-1] == 'o' ||
					len(option) > 1 && option[0] == '-' && option[1] != '-' && strings.HasPrefix(name, "wget") && option[len(option)-1] == 'O'
				if output && i+1 < len(words) {
					keep(words[i+1], got)
				} else if v, ok := strings.CutPrefix(option, "--output="); ok {
					keep(shellWord{raw: v, text: v}, got)
				} else if v, ok := strings.CutPrefix(option, "--output-document="); ok {
					keep(shellWord{raw: v, text: v}, got)
				} else if (option == "-O" || option == "-LO" || option == "-sLO" || option == "-fsSLO" || option == "--remote-name") && strings.HasPrefix(name, "curl") || name == "wget" && strings.Contains(option, "://") {
					if u := strings.SplitN(urlInText.FindString(joinWords(words)), "?", 2)[0]; strings.Count(u, "/") > 2 {
						keep(shellWord{raw: u, text: u}, got)
					}
				}
			}
			for _, w := range files {
				keep(w, got)
			}
		}
		return
	}
	for _, w := range files {
		keep(w, out)
		if prints != "" && startupFile.MatchString(w.text) {
			f.printed(st, prints, langShell)
		}
	}
	if !out.any() || !passes[name] {
		return
	}
	switch name {
	case "cp", "mv", "ln", "install", "rsync":
		if len(args) > 1 {
			keep(args[len(args)-1], out)
		}
	case "tee", "zip", "7z", "split":
		for _, a := range args {
			if !strings.HasPrefix(a.text, "-") && a.text != "a" {
				keep(a, out)
				break
			}
		}
	case "tar":
		for i, a := range args {
			if i+1 < len(args) && (a.text == "--file" || strings.HasSuffix(a.text, "f") && (i == 0 || strings.HasPrefix(a.text, "-"))) {
				keep(args[i+1], out)
				break
			}
		}
	case "dd":
		for _, a := range args {
			if v, ok := strings.CutPrefix(a.text, "of="); ok {
				keep(shellWord{raw: v, text: v}, out)
			}
		}
	default:
		for i, a := range args {
			if (a.text == "-o" || a.text == "--output" || a.text == "-out") && i+1 < len(args) {
				keep(args[i+1], out)
			}
		}
	}
}
