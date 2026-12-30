package checks

import (
	"net/url"
	"regexp"
	"slices"
	"strings"
	"unicode"

	"github.com/gitua-dev/purrmit/internal/access"
	"github.com/gitua-dev/purrmit/internal/launch"
	"github.com/gitua-dev/purrmit/internal/model"
	"github.com/gitua-dev/purrmit/internal/sanitize"
	"github.com/gitua-dev/purrmit/internal/secrets"
)

// MaskLaunch is a launch command with its arguments as one line, every piece that can carry a
// key masked (see present.LaunchLine for what that covers). Each piece is cleaned with
// sanitize.Shown before it is masked.
func MaskLaunch(l *model.Launch) string {
	if l == nil {
		return ""
	}
	var m argMasker
	parts := []string{quoteArg(maskWords(&m, sanitize.Shown(l.Command)))}
	for _, arg := range l.Args {
		parts = append(parts, quoteArg(m.word(sanitize.Shown(arg))))
	}
	return strings.Join(parts, " ")
}

// MaskHookLine is a hook's command line, masked like MaskLaunch, one line.
func MaskHookLine(command string, args []string) string {
	return strings.TrimSpace(strings.Join(MaskHookLines(command, args), " "))
}

// MaskHookLines is the same command line with its lines kept apart.
func MaskHookLines(command string, args []string) []string {
	var m argMasker
	var out []string
	// Each line is cleaned before it is masked: a flag name broken by an escape sequence
	// (`--token<ESC>[0m value`) is read whole again, so its value is masked. A line break ends a
	// command, so each line starts with a fresh masker, except a line continued with a
	// backslash, which is one line with the next; the lines are shown on one line.
	for i, line := range logicalLines(command) {
		if i > 0 {
			m = argMasker{hid: m.hid}
		}
		out = append(out, maskWords(&m, sanitize.Shown(line)))
	}
	for _, arg := range args {
		out[len(out)-1] += " " + quoteArg(m.word(sanitize.Shown(arg)))
	}
	return out
}

// NameHidesKey reports whether a name picked from a hook's command line is, or is a part of, a
// word the masker hides in that line: such a name would show a part of a key, so the hook is
// named otherwise.
func NameHidesKey(name, command string, args []string) bool {
	if name == "" {
		return false
	}
	raw := sanitize.Shown(strings.Join(append([]string{command}, args...), " "))
	return strings.Contains(raw, name) && !strings.Contains(MaskHookLine(command, args), name)
}

// HookLineHidesKey is the name of the first value the masker hides in a hook's command line for
// its role (the value of a key-named flag, variable or label, a password), not only for how it
// looks; "" when there is none.
func HookLineHidesKey(command string, args []string) string {
	hid := ""
	m := argMasker{hid: &hid}
	for i, line := range logicalLines(command) {
		if i > 0 {
			m = argMasker{hid: &hid}
		}
		maskWords(&m, sanitize.Shown(line))
	}
	for _, arg := range args {
		m.word(sanitize.Shown(arg))
	}
	return hid
}

// LaunchHidesKey is HookLineHidesKey for a launch with its arguments.
func LaunchHidesKey(l *model.Launch) string {
	if l == nil {
		return ""
	}
	hid := ""
	m := argMasker{hid: &hid}
	maskWords(&m, sanitize.Shown(l.Command))
	for _, arg := range l.Args {
		m.word(sanitize.Shown(arg))
	}
	return hid
}

// argRoles gives, for each argument of a launch, the role the masker hides it for ("" when it
// hides nothing of it for a role). A finding about a key in an argument takes its name from here,
// so the name shown is always one the masker kept and never a piece of the value (`-pV=...`).
func argRoles(l *model.Launch) []string {
	roles := make([]string, len(l.Args))
	hid := ""
	m := argMasker{hid: &hid}
	maskWords(&m, sanitize.Shown(l.Command))
	for i, arg := range l.Args {
		hid = ""
		m.word(sanitize.Shown(arg))
		roles[i] = hid
	}
	return roles
}

// MaskAddress is an address with its password, key-named or key-looking values and key-looking
// path parts masked, whether or not the text is a valid URL.
func MaskAddress(s string) string { return maskAddress(s) }

// MaskText masks a text that quotes a command line or a piece of a file: every line is read as a
// command line, so key-named flags and pairs, credentials of headers and passwords inside
// addresses are hidden. Each line is cleaned with sanitize.Shown first.
func MaskText(s string) string {
	if s == "" {
		return s
	}
	lines := logicalLines(s)
	for i, line := range lines {
		var m argMasker
		line = sanitize.Shown(line)
		if strings.ContainsAny(line, "([{") {
			line = maskCode(line)
		}
		lines[i] = maskWords(&m, maskTextForms(line))
	}
	return strings.Join(lines, "\n")
}

// textLabel matches a line of text that starts with a label and a value: "password: two words",
// "Cookie: a=1; sid=…", "**Token:** …".
var textLabel = regexp.MustCompile("^([\\s*_`\"'>#-]*)([A-Za-z][A-Za-z0-9_.\\-]*)([*_`\"']*\\s*:\\s*)(\\S.*)$")

// xmlElement matches an element of XML with only text inside: <password>…</password>.
var xmlElement = regexp.MustCompile(`<([A-Za-z_][A-Za-z0-9_.:\-]*)>([^<]*)</([A-Za-z_][A-Za-z0-9_.:\-]*)>`)

// maskTextForms masks the forms of text that a command line does not have, before the line is
// read as one: a label at the start of a line hides the rest of it (a value may hold spaces and
// ";"), a row of a Markdown table hides the cells after a key-named one, an XML element named
// like a key hides its text.
func maskTextForms(line string) string {
	if m := textLabel.FindStringSubmatch(line); m != nil && labelName(m[2]) {
		return m[1] + m[2] + m[3] + secrets.Mask
	}
	if trimmed := strings.TrimSpace(line); strings.HasPrefix(trimmed, "|") {
		cells := strings.Split(line, "|")
		for i := 0; i < len(cells)-1; i++ {
			if labelName(strings.Trim(cells[i], "\t"+labelPunct)) {
				for k := i + 1; k < len(cells); k++ {
					if strings.TrimSpace(cells[k]) != "" {
						cells[k] = " " + secrets.Mask + " "
					}
				}
				return strings.Join(cells, "|")
			}
		}
	}
	return xmlElement.ReplaceAllStringFunc(line, func(el string) string {
		m := xmlElement.FindStringSubmatch(el)
		if m[1] != m[3] || !access.IsKeyName(m[1]) || m[2] == "" {
			return el
		}
		return "<" + m[1] + ">" + secrets.Mask + "</" + m[3] + ">"
	})
}

// maxJoinedLines bounds the lines one logical line is made of: a quote left open in prose (an
// apostrophe) does not join the rest of a file.
const maxJoinedLines = 16

// logicalLines splits a text at its line breaks, except where the value goes on in the next line,
// so that a value split over lines is read whole: a break after a backslash or a PowerShell
// backtick (both dropped from the joined line), a break inside a quote left open, and a
// PowerShell here-string (@' … '@) up to its end. A break kept inside a logical line is written as
// a space.
func logicalLines(s string) []string {
	raw := strings.Split(s, "\n")
	var out []string
	var cur strings.Builder
	joined := 0
	hereEnd := ""
	for i, line := range raw {
		line = strings.TrimSuffix(line, "\r")
		last := i == len(raw)-1 || joined+1 >= maxJoinedLines
		switch {
		case last:
		case hereEnd != "":
			if strings.HasPrefix(strings.TrimLeft(line, " \t"), hereEnd) {
				// Its end: the logical line ends here.
				break
			}
			cur.WriteString(line + " ")
			joined++
			continue
		case continued(line), strings.HasSuffix(line, "`") && !strings.HasSuffix(line, "``"):
			cur.WriteString(line[:len(line)-1])
			joined++
			continue
		case strings.HasSuffix(line, "@'"), strings.HasSuffix(line, `@"`):
			hereEnd = line[len(line)-1:] + "@"
			cur.WriteString(line + " ")
			joined++
			continue
		case openQuote(cur.String() + line):
			cur.WriteString(line + " ")
			joined++
			continue
		}
		cur.WriteString(line)
		out = append(out, cur.String())
		cur.Reset()
		joined, hereEnd = 0, ""
	}
	return out
}

// openQuote reports a line that leaves a quote open at its end, read as a shell reads it: a
// single quote takes everything to the next one, a backslash escapes outside them.
func openQuote(line string) bool {
	var q byte
	for i := 0; i < len(line); i++ {
		c := line[i]
		switch {
		case q == '\'':
			if c == '\'' {
				q = 0
			}
		case c == '\\':
			i++
		case q == '"':
			if c == '"' {
				q = 0
			}
		case c == '\'' || c == '"':
			q = c
		}
	}
	return q != 0
}

// continued reports a line that ends in an odd number of backslashes.
func continued(line string) bool {
	n := len(line) - len(strings.TrimRight(line, `\`))
	return n%2 == 1
}

// MaskValue is one value taken from a user's file (a folder, a host, a name), cleaned with
// sanitize.Shown and with its key-looking parts masked, ready to be shown.
func MaskValue(s string) string {
	v := maskValue(sanitize.Shown(s))
	if !strings.ContainsAny(v, " \t") && strings.ContainsAny(v, `/\`) && !strings.Contains(v, "://") {
		// A file named token=<key>: each part between slashes is a value.
		v = maskPath(v)
	}
	return v
}

// MaskDerived masks the values of an extension's access lines (folders, scripts, hosts) that
// come from a word of its launch the masker hides in its place on the line: `-u me:/tmp/v` is a
// user and a password there, so it is no folder to show either. A value equal to such a word
// becomes the word as masked, one that is a part of it or holds it is masked whole. The values
// are what is shown and exported; nothing decides by them.
func MaskDerived(ext *model.Extension) {
	if ext.Launch == nil || len(ext.Access) == 0 {
		return
	}
	var m argMasker
	words := append([]string{ext.Launch.Command}, ext.Launch.Args...)
	hidden := map[string]string{}
	for i, w := range words {
		var masked string
		if i == 0 {
			masked = maskWords(&m, w)
		} else {
			masked = m.word(w)
		}
		if masked != w && w != "" {
			hidden[w] = masked
		}
	}
	if len(hidden) == 0 {
		return
	}
	for line, al := range ext.Access {
		values := slices.Clone(al.Detail.Values)
		changed := false
		for i, v := range values {
			for raw, masked := range hidden {
				switch {
				case v == raw:
					values[i], changed = masked, true
				case v != "" && (strings.Contains(raw, v) || strings.Contains(v, raw)):
					values[i], changed = secrets.Mask, true
				default:
					continue
				}
				break
			}
		}
		if changed {
			al.Detail.Values = values
			ext.Access[line] = al
		}
	}
}

// maskPath masks each part of a path between slashes as a value (a file named token=<key>).
func maskPath(p string) string {
	parts := strings.FieldsFunc(p, func(r rune) bool { return r == '/' || r == '\\' })
	changed := false
	for _, part := range parts {
		if maskValue(part) != part {
			changed = true
			break
		}
	}
	if !changed {
		return p
	}
	var b strings.Builder
	start := 0
	for i := 0; i <= len(p); i++ {
		if i < len(p) && p[i] != '/' && p[i] != '\\' {
			continue
		}
		b.WriteString(maskValue(p[start:i]))
		if i < len(p) {
			b.WriteByte(p[i])
		}
		start = i + 1
	}
	return b.String()
}

// QuoteArg wraps an argument that holds a space, as MaskLaunch writes it.
func QuoteArg(arg string) string { return quoteArg(arg) }

// maskWords masks the words of a command line in place: a word that carries no key stays exactly
// as written, quotes included; a masked one is written again, quoted when it needs it. Every
// simple command of the line starts with a fresh masker.
func maskWords(m *argMasker, command string) string {
	var b strings.Builder
	at := 0
	for _, w := range launch.Words(command) {
		b.WriteString(command[at:w.Start])
		if w.First {
			*m = argMasker{depth: m.depth, hid: m.hid, valued: m.valued}
		}
		raw := command[w.Start:w.End]
		if places := launch.WordCommands(w.Text); len(places) > 0 && m.depth < maxNested {
			b.WriteString(m.substituted(raw, w.Text, places))
			at = w.End
			continue
		}
		if masked := m.word(w.Text); masked != w.Text {
			b.WriteString(quoteArg(masked))
		} else {
			b.WriteString(maskInside(m, raw))
		}
		at = w.End
	}
	b.WriteString(command[at:])
	return b.String()
}

// aCommand stands for a substitution while the word around it is masked: a variable, so that a value
// that is nothing else holds no key itself.
const aCommand = "$SUBSTITUTED_COMMAND"

// replaced is a text with each of the places written as with.
func replaced(text string, places [][2]int, with string) string {
	var b strings.Builder
	at := 0
	for _, p := range places {
		b.WriteString(text[at:p[0]])
		b.WriteString(with)
		at = p[1]
	}
	b.WriteString(text[at:])
	return b.String()
}

// substituted masks a word that has commands in it (`TOKEN=$(pass show x)`): what stands around them as
// ever, and each of them as a command line. A command is no key, and hiding it whole would hide what
// gets run.
func (m *argMasker) substituted(raw, text string, places [][2]int) string {
	probe := *m
	probe.words, probe.hid = slices.Clone(m.words), nil
	filled := replaced(text, places, "value")
	valued := m.valued || probe.word(filled) != filled
	around := replaced(text, places, aCommand)
	out := m.word(around)
	if inRaw := launch.WordCommands(raw); out == around && len(inRaw) == len(places) {
		out = maskInside(m, replaced(raw, inRaw, aCommand))
	} else {
		out = quoteArg(out)
	}
	var b strings.Builder
	parts := strings.Split(out, aCommand)
	for i, part := range parts {
		b.WriteString(part)
		if i >= len(places) {
			if i+1 < len(parts) {
				b.WriteString(aCommand)
			}
			continue
		}
		last := i
		if i+1 == len(parts) {
			// What stands around was hidden with the signs that hold the places.
			last = len(places) - 1
		}
		for _, p := range places[i : last+1] {
			s := text[p[0]:p[1]]
			open := 2
			if s[0] == '`' {
				open = 1
			}
			one := argMasker{depth: m.depth + 1, hid: m.hid, valued: valued}
			b.WriteString(s[:open] + maskWords(&one, s[open:len(s)-1]) + s[len(s)-1:])
		}
	}
	return b.String()
}

// printers are the programs that only print their words.
var printers = map[string]bool{"echo": true, "printf": true, "print": true, "write-output": true}

// plainFlag is an option that carries no value of its own.
var plainFlag = regexp.MustCompile(`^--?[A-Za-z][A-Za-z-]*$`)

// inKeysPlace masks a word of a command whose output is a key. Only what cannot be the key itself stays:
// the program, options, places, variables. told is false for a word the other rules have to look at.
func (m *argMasker) inKeysPlace(arg string) (masked string, told bool) {
	if name, value, ok := strings.Cut(arg, "="); ok && plainName(name) && len(m.words) == launch.ProgramAt(m.words) {
		return m.keyed(name+"="+maskUnlessReference(value), arg, name), true
	}
	fed := m.fed || strings.HasPrefix(arg, "<<<") && arg != "<<<"
	m.fed = arg == "<<<"
	switch {
	case fed || !m.fed && printers[m.program] && len(m.words) > 1:
		return m.keyed(maskUnlessReference(arg), arg, ""), true
	case len(m.words) == 1 || launch.ProgramAt(m.words) >= len(m.words)-1, m.next:
		return "", false
	case plainFlag.MatchString(arg), variableName.MatchString(arg), isPlace(arg) && !strings.ContainsAny(arg, " \t"), !strings.ContainsFunc(arg, func(r rune) bool { return unicode.IsLetter(r) || unicode.IsDigit(r) }):
		return "", false
	}
	return secrets.Mask, true
}

// maskInside masks the command lines inside a word that holds more than one shell word: a
// substitution, a quoted string, or a string or substitution left open, where a shell reads the
// rest of the line as one word. What follows the first opener is masked as a line of its own.
func maskInside(m *argMasker, raw string) string {
	if m.depth >= maxNested || !strings.ContainsAny(raw, " \t\n") {
		return raw
	}
	open := strings.IndexAny(raw, "\"'`(")
	if open < 0 {
		return raw
	}
	head, inner, tail := raw[:open+1], raw[open+1:], ""
	if n := len(inner); n > 0 && strings.IndexByte("\"'`)", inner[n-1]) >= 0 {
		inner, tail = inner[:n-1], inner[n-1:]
	}
	sub := argMasker{depth: m.depth + 1, hid: m.hid, valued: m.valued}
	return head + maskWords(&sub, inner) + tail
}

// passwordFlag is the flag after which these programs take a password, given as the next word or
// written straight after the flag (`sshpass -p pw`, `mysql -ppw`, `7z x -ppw`).
var passwordFlag = map[string]string{
	"sshpass": "-p", "mysql": "-p", "mysqldump": "-p", "mysqladmin": "-p",
	"7z": "-p", "7za": "-p", "7zz": "-p", "unzip": "-P", "zip": "-P",
	"redis-cli": "-a", "mongosh": "-p", "mongo": "-p",
	"mariadb": "-p", "mariadb-dump": "-p", "mariadb-admin": "-p", "rar": "-p", "unrar": "-p", "winrar": "-p",
}

// userFlags are the flags after which these programs take user:password, besides -u and --user.
var userFlags = map[string][]string{
	"http": {"-a", "--auth"}, "https": {"-a", "--auth"}, "httpie": {"-a", "--auth"},
}

// subcommandPasswordFlag is a password flag of one subcommand only: `docker login -p pw`, while
// `docker run -p 8080:80` publishes a port.
var subcommandPasswordFlag = map[[2]string]string{
	{"docker", "login"}: "-p", {"podman", "login"}: "-p", {"helm", "login"}: "-p",
}

// setEnvCall is the .NET call PowerShell scripts use to set a variable:
// [Environment]::SetEnvironmentVariable('NAME', 'value'[, 'User']).
var setEnvCall = regexp.MustCompile(`(?i)^(.*SetEnvironmentVariable\(\s*)([^,]*)(\s*,\s*)?([^,]*)(.*)$`)

// assignedName is the name a shell assignment sets, without the sigils of PowerShell and of the
// shell: $env:NAME, env:NAME (Set-Item), $NAME, ${NAME}.
func assignedName(name string) string {
	if rest, ok := strings.CutPrefix(name, "$"); ok {
		name = rest
		if inner, braced := strings.CutPrefix(name, "{"); braced {
			name = strings.TrimSuffix(inner, "}")
		}
		// PowerShell's scopes: $global:NAME, $script:NAME, …
		if scope, rest, ok := strings.Cut(name, ":"); ok && psScopes[strings.ToLower(scope)] {
			return rest
		}
	}
	if len(name) > 4 && strings.EqualFold(name[:4], "env:") {
		name = name[4:]
	}
	return name
}

// psScopes are the scopes a PowerShell variable is written with ($env:NAME, $global:NAME).
var psScopes = map[string]bool{"env": true, "global": true, "script": true, "local": true, "private": true, "using": true}

// assignOperators are the words between a variable and the value set to it.
var assignOperators = map[string]bool{"=": true, ":=": true, "+=": true, ":": true, "=>": true}

// psSetCommands are the PowerShell commands that set a variable and take named options before
// the value (Set-Item env:K -Value v).
var psSetCommands = map[string]bool{"set-item": true, "si": true, "set-variable": true, "sv": true, "new-item": true, "ni": true}

// credentialHeaders are headers whose whole value is a credential though their name says no key.
var credentialHeaders = map[string]bool{"cookie": true, "set-cookie": true, "proxy-authorization": true}

// labelName reports a name written before a value ("api_key:", "Cookie:") that says the value is
// a key.
func labelName(name string) bool { return keyLabel(name) || credentialHeaders[strings.ToLower(name)] }

// labelPunct are the characters around a label in text (quotes, brackets, Markdown emphasis).
const labelPunct = jsonPunct + ",*`"

// subscript matches a key given as a subscript at the end of a word: os.environ["API_KEY"],
// $config['token'].
var subscript = regexp.MustCompile(`\[\s*["']?([A-Za-z_][A-Za-z0-9_.\-]*)["']?\s*\]$`)

// lastIsKey reports a name whose last word is a key word (aws_secret_access_key, user.password):
// a bare name of a setting a command is given right before its value.
func lastIsKey(name string) bool {
	parts := strings.FieldsFunc(name, func(r rune) bool { return r == '_' || r == '-' || r == '.' })
	return len(parts) > 0 && access.IsKeyName(parts[len(parts)-1])
}

// roleName is the name a finding gives a key's role: only a plain name, never a piece of a value.
func roleName(name string) string {
	name = strings.TrimLeft(name, "-/$")
	if name == "" || len(name) > 64 || strings.ContainsFunc(name, func(r rune) bool {
		return r != '_' && r != '-' && r != '.' && !unicode.IsLetter(r) && !unicode.IsDigit(r)
	}) {
		return "?"
	}
	return name
}

// plainName reports a name a shell variable can have: letters, digits and underscores.
func plainName(name string) bool {
	if name == "" {
		return false
	}
	for _, r := range name {
		if r != '_' && (r < 'a' || r > 'z') && (r < 'A' || r > 'Z') && (r < '0' || r > '9') {
			return false
		}
	}
	return true
}

// argMasker masks the words of a command line one after the other: a flag named like a key
// hides the word that follows it, whatever that word looks like.
type argMasker struct {
	// program is the program of the simple command, past its wrappers (`env A=1 sudo prog`), as
	// programName gives it; words holds the words read so far to find it.
	program string
	words   []string
	// command: the word that follows is a command line given to a shell (`sh -c "..."`, `cmd /c`,
	// `pwsh -Command`); depth counts the command lines inside command lines.
	command bool
	depth   int
	// valued: the line is a command written in the place of a key, its output is the key; fed: this
	// word is what the command reads.
	valued, fed bool
	// next: the word that follows is the value of a key-named flag. user: it is the
	// user:password of -u or --user. place: the key-named flag takes a place (an address, a
	// file), so its value is shown with only its key-looking parts masked when it is one.
	next, user, place bool
	// assign: the word before was a key-named variable of a shell ($env:API_KEY = 'v',
	// Set-Item env:API_KEY 'v', setx API_KEY v); the value follows, after an "=", the options of
	// the command, or straight away.
	assign bool
	// keyWord: the word before was a bare key name (`token = v`, `TOKEN := v`); an operator
	// next makes the word after it a value. bareValue: that name is the last word of a command
	// that sets it (`git config user.password v`), so the word after it is the value.
	keyWord, bareValue bool
	// label: the word before was a key name ending in ":" (`api_key:`, `Authorization:`); 1 =
	// the value follows, or a scheme (Bearer) and then the value, 2 = after the scheme.
	label int
	// rest: every word left in the simple command is a value (`set API_KEY=one two`, cmd's set
	// takes the rest of its line).
	rest bool
	// role is the name of the flag, variable or label whose value comes next (`--api-key`,
	// `API_KEY`, `password`).
	role string
	// hid, when set, is given the role of the first value masked for its role (the value of a
	// key-named flag, variable or label, a password), not for how it looks.
	hid *string
}

// keyed masks a value for its role and tells hid; name is the role, "" for the one pending.
func (m *argMasker) keyed(masked, value, name string) string {
	if name == "" {
		name = m.role
	}
	if m.hid != nil && *m.hid == "" && masked != value && strings.Contains(masked, secrets.Mask) {
		*m.hid = roleName(name)
	}
	return masked
}

// maxWrapWords bounds the words read to find the program of one simple command.
const maxWrapWords = 64

// maxNested bounds command lines inside command lines (`sh -c "bash -c '...'"`).
const maxNested = 4

func (m *argMasker) word(arg string) string {
	keyWord := m.keyWord
	m.keyWord = false
	if !keyWord {
		m.bareValue = false
	}
	if len(m.words) < maxWrapWords {
		m.words = append(m.words, arg)
		if i := launch.ProgramAt(m.words); i < len(m.words) && i == len(m.words)-1 {
			m.program = programName(arg)
		}
	}
	if m.valued && !m.command {
		if masked, told := m.inKeysPlace(arg); told {
			return masked
		}
	}
	switch {
	case m.command && !strings.ContainsAny(arg, " \t"):
		// The command given to a shell as separate words (`cmd /c tool -p pw`): a new simple
		// command starts here.
		*m = argMasker{depth: m.depth, hid: m.hid, valued: m.valued}
		return m.word(arg)
	case m.command:
		// A command line given to a shell as one word: masked as a line of its own.
		m.command = false
		if m.depth < maxNested {
			inner := argMasker{depth: m.depth + 1, hid: m.hid, valued: m.valued}
			return maskWords(&inner, arg)
		}
		return maskValue(arg)
	case m.rest:
		return m.keyed(maskUnlessReference(arg), arg, "")
	case m.label == 1 && authSchemes[strings.ToLower(arg)]:
		m.label = 2
		return arg
	case m.label > 0:
		// The value of a label runs to the end of the command: it may hold spaces
		// ("password: two words", a scheme nothing knows before the credential).
		m.label, m.rest = 0, true
		return m.keyed(maskQuoted(arg), arg, "")
	case keyWord && assignOperators[arg]:
		m.assign = true
		return arg
	case keyWord && m.bareValue && !strings.HasPrefix(arg, "-"):
		// The value right after the bare name of a key setting (`git config user.password v`).
		m.bareValue = false
		return m.keyed(maskQuoted(arg), arg, "")
	case m.assign && assignOperators[arg] && arg != ":":
		return arg
	case m.assign && psSetCommands[m.program] && len(arg) > 2 && arg[0] == '-' && isScheme(arg[1:]):
		// An option of the command that sets the variable (`Set-Item env:K -Value v`): the
		// value is still to come.
		return arg
	case m.next:
		// The value of a key-named flag, even one that starts with "-".
		m.next = false
		if m.place && isPlace(arg) {
			m.place = false
			return maskValue(arg)
		}
		m.place = false
		return m.keyed(maskUnlessReference(arg), arg, "")
	case m.assign:
		m.assign = false
		if assignmentCommand(m.program) {
			// cmd's set and setx take the rest of the line as the value.
			m.rest = true
		}
		return m.keyed(maskQuoted(arg), arg, "")
	case m.user:
		m.user = false
		if !strings.HasPrefix(arg, "-") {
			return m.keyed(maskUserPassword(arg), arg, "user")
		}
	}
	if shellCommandFlag(m.program, arg) || m.program == "" && splitFlag(m.words, arg) {
		m.command = true
		return arg
	}
	if m.program == "" && len(m.words) > 1 && programName(m.words[0]) == "env" {
		// `env -S"prog -p x"`, `env --split-string=prog -p x`: the value is a command line.
		for _, prefix := range []string{"--split-string=", "-S"} {
			if rest, ok := strings.CutPrefix(arg, prefix); ok && rest != "" && m.depth < maxNested {
				inner := argMasker{depth: m.depth + 1, hid: m.hid}
				return prefix + maskWords(&inner, rest)
			}
		}
	}
	if name, ok := strings.CutSuffix(strings.Trim(arg, labelPunct), ":"); ok && !strings.HasPrefix(arg, "-") && labelName(strings.Trim(name, labelPunct)) && maskValue(name) == name {
		// `api_key:`, `"apiKey":`, `**Token:**`, `Authorization:`, `Cookie:`: the value is
		// the next word.
		m.label, m.role = 1, strings.Trim(name, labelPunct)
		return arg
	}
	if strings.EqualFold(arg, "bearer") {
		// A credential of an Authorization header written without the header's name.
		m.label, m.role = 2, "Authorization"
		return arg
	}
	if !strings.HasPrefix(arg, "-") && keyLabel(strings.Trim(arg, jsonPunct)) && !strings.ContainsAny(arg, "=:") && maskValue(arg) == arg {
		m.role = strings.Trim(arg, jsonPunct)
		if assignmentCommand(m.program) && len(m.words) > 1 {
			// `setx API_KEY v`, fish's `set -x API_KEY v`: the value is the next word.
			m.assign = true
		} else {
			m.keyWord = true
			// Not after an option: `docker run -e GITHUB_TOKEN image` passes the variable by its
			// name, and the image is no value of it. A dotted name is a setting, never a variable
			// passed by name, so options before it change nothing
			// (`git config --global user.password v`).
			m.bareValue = len(m.words) > 1 && lastIsKey(m.role) &&
				(strings.Contains(m.role, ".") || !strings.HasPrefix(m.words[len(m.words)-2], "-"))
		}
		return arg
	}
	if sub := subscript.FindStringSubmatch(arg); sub != nil && !strings.HasPrefix(arg, "-") && access.IsKeyName(sub[1]) {
		// `os.environ["API_KEY"] = v`: the value follows an operator.
		m.keyWord, m.role = true, sub[1]
		return arg
	}
	if strings.HasPrefix(arg, "-") {
		return m.flag(arg)
	}
	if masked, ok := maskSwitch(arg); ok {
		return m.keyed(masked, arg, switchName(arg))
	}
	if c := setEnvCall.FindStringSubmatch(arg); c != nil && access.IsKeyName(strings.Trim(c[2], `'" `)) {
		// The value is in this word after the comma, or the next word when a space follows it.
		if c[4] == "" {
			m.assign, m.role = true, strings.Trim(c[2], `'" `)
			return arg
		}
		return m.keyed(c[1]+c[2]+c[3]+maskQuoted(c[4])+c[5], arg, strings.Trim(c[2], `'" `))
	}
	name, value, ok := strings.Cut(arg, "=")
	if bare := assignedName(name); !ok && bare != name && plainName(bare) && access.IsKeyName(bare) {
		// `$env:API_KEY = 'v'`, `Set-Item env:API_KEY 'v'`: the value is a word of its own.
		m.assign, m.role = true, bare
		return arg
	}
	if !ok || name == "" || strings.ContainsAny(strings.TrimSuffix(assignedName(name), "+"), "/ \t:") {
		masked := maskValue(arg)
		if pair := keyPairName(arg); masked != arg && pair != "" {
			// {"token":"v"}, a header: a key named inside the word.
			return m.keyed(masked, arg, pair)
		}
		return masked
	}
	if access.IsKeyName(strings.TrimSuffix(assignedName(name), "+")) {
		if value == "" {
			// `$env:API_KEY= v`: the value is the next word.
			m.assign, m.role = true, assignedName(name)
			return arg
		}
		if onOff[strings.ToLower(value)] {
			return arg
		}
		if assignmentCommand(m.program) {
			m.rest, m.role = true, assignedName(name)
		}
		return m.keyed(name+"="+maskUnlessReference(value), arg, assignedName(name))
	}
	if plainName(assignedName(name)) && keyPairName(arg) == "" {
		// A setting (`npm_config_loglevel=silent`): the name is a name, only the value can be a
		// key by its form.
		return name + "=" + maskValue(value)
	}
	if whole := maskValue(arg); whole != arg {
		if pair := keyPairName(arg); pair != "" {
			// {"token":"v"}, Password=v;…: a key named inside the word.
			return m.keyed(whole, arg, pair)
		}
		return whole
	}
	return name + "=" + maskValue(value)
}

// authSchemes are the schemes an Authorization header names before its credential.
var authSchemes = map[string]bool{
	"bearer": true, "basic": true, "token": true, "digest": true, "bot": true, "negotiate": true,
	"ntlm": true, "hmac": true, "apikey": true, "key": true,
}

// assignmentCommand reports a program whose arguments set variables: `set`, `export`, `setx`,
// PowerShell's Set-Item and Set-Variable.
func assignmentCommand(program string) bool {
	switch program {
	case "set", "export", "setx", "set-item", "set-variable", "si", "sv", "setenv", "declare", "typeset", "local", "readonly":
		return true
	}
	return false
}

// keyLabel reports a name that says it holds a key, written as a plain name (letters, digits,
// "_", "-", "."), as a label or a variable is written.
func keyLabel(name string) bool {
	if name == "" || len(name) > 64 {
		return false
	}
	for _, r := range name {
		if r != '_' && r != '-' && r != '.' && !unicode.IsLetter(r) && !unicode.IsDigit(r) {
			return false
		}
	}
	return access.IsKeyName(name)
}

// switchName is the name of a Windows switch (`/token:v` is "token").
func switchName(arg string) string {
	if i := strings.IndexAny(arg, ":="); i > 1 {
		return arg[1:i]
	}
	return arg
}

// headerName is the name of a header written as "Name: value".
func headerName(h string) string {
	name, _, _ := cutLabel(h)
	return name
}

// maskSwitch masks the value of a Windows switch: `/token:v`, `/token=v`, and the pairs of a
// switch that takes them (`/p:Password=v`, msbuild's properties). ok is false for a word that is
// not such a switch (a path).
func maskSwitch(arg string) (string, bool) {
	if len(arg) < 3 || arg[0] != '/' {
		return arg, false
	}
	i := strings.IndexAny(arg, ":=")
	if i < 2 || strings.ContainsAny(arg[1:i], `/\`) {
		return arg, false
	}
	if access.IsKeyName(arg[1:i]) {
		return arg[:i+1] + maskUnlessReference(arg[i+1:]), true
	}
	return arg[:i+1] + maskValue(arg[i+1:]), true
}

// shellCommandFlag reports whether a flag of a shell makes its next word a command line: `-c`
// and the short groups that end in it (`-lc`, `-ec`), cmd's `/c` and `/k`, PowerShell's
// `-Command` and its prefixes.
func shellCommandFlag(program, arg string) bool {
	if !shellNames[program] {
		return false
	}
	low := strings.ToLower(arg)
	switch program {
	case "cmd":
		return low == "/c" || low == "/k"
	case "powershell", "pwsh":
		return len(low) >= 2 && strings.HasPrefix("-command", low) || low == "-c"
	}
	return len(low) >= 2 && low[0] == '-' && low[1] != '-' && strings.HasSuffix(low, "c")
}

// splitFlag reports whether a word is env's option whose value is a command line of its own
// (`env -S "prog -p x"`), env being the first word of the command read so far.
func splitFlag(words []string, arg string) bool {
	return len(words) > 1 && programName(words[0]) == "env" && (arg == "-S" || arg == "--split-string")
}

// flag masks a word that starts with "-".
func (m *argMasker) flag(arg string) string {
	pw, ok := passwordFlag[m.program]
	for _, w := range m.words {
		if sub, isSub := subcommandPasswordFlag[[2]string{m.program, w}]; isSub {
			pw, ok = sub, true
		}
	}
	if ok && strings.HasPrefix(arg, pw) && !strings.HasPrefix(arg, "--") {
		if arg == pw {
			m.next, m.role = true, pw
			return arg
		}
		return m.keyed(pw+maskUnlessReference(arg[len(pw):]), arg, pw)
	}
	if len(arg) > 2 && arg[1] != '-' && !strings.ContainsAny(arg, "=:") && attachedKey(arg[1:]) {
		// -pShop-Secret-9305: a value written straight after a one-letter option, which holds
		// a key word. The option is the role; nothing of the value is.
		return m.keyed(arg[:2]+maskUnlessReference(arg[2:]), arg, arg[:2])
	}
	if colon, eq := strings.IndexByte(arg, ':'), strings.IndexByte(arg, '='); len(arg) > 2 && arg[1] == 'u' && colon > 0 && (eq < 0 || eq > colon) {
		// -uadmin:password, the user written straight after the flag.
		return m.keyed("-u"+maskUserPassword(arg[2:]), arg, "user")
	}
	if len(arg) > 2 && arg[1] == 'H' {
		// -H"Authorization: Bearer …", -HX-Api-Key:…: a header written straight after the flag.
		masked := "-H" + maskValue(arg[2:])
		if namesKey(arg[2:]) {
			return m.keyed(masked, arg, headerName(arg[2:]))
		}
		return masked
	}
	name, value, hasValue := strings.Cut(arg, "=")
	if !hasValue {
		// --access-token:value, PowerShell's -Token:value
		if n, v, ok := strings.Cut(arg, ":"); ok && (strings.HasPrefix(arg, "--") || access.IsKeyName(strings.TrimLeft(n, "-"))) {
			name, value, hasValue = n, v, true
		}
	}
	flagName := strings.TrimLeft(name, "-")
	isKey := access.IsKeyName(flagName)
	isUser := name == "-u" || name == "--user" || slices.Contains(userFlags[m.program], name)
	switch {
	case isKey && hasValue && placeFlag(flagName) && isPlace(value):
		return name + arg[len(name):len(name)+1] + maskValue(value)
	case isKey && hasValue:
		return m.keyed(name+arg[len(name):len(name)+1]+maskUnlessReference(value), arg, name)
	case isKey:
		m.next, m.place, m.role = true, placeFlag(flagName), name
		return arg
	case isUser && hasValue:
		return m.keyed(name+"="+maskUserPassword(value), arg, name)
	case isUser:
		m.user, m.role = true, "user"
		return arg
	case hasValue:
		return name + arg[len(name):len(name)+1] + maskValue(value)
	case len(arg) > 2 && arg[1] != '-':
		// A value written straight after a short flag (-Dapi.token=…, -k<key>): its key-looking
		// and key-named parts are masked.
		if rest := maskValue(arg[2:]); rest != arg[2:] {
			return arg[:2] + rest
		}
	}
	return arg
}

// attachedKey reports a word after "-" that is one letter and a value holding a key word
// (pShop-Secret-9305, pMyToken), not the name of an option (Token, ApiKey).
func attachedKey(word string) bool {
	if !access.IsKeyName(word) {
		return false
	}
	first := strings.IndexFunc(word[1:], func(r rune) bool { return unicode.IsUpper(r) || r == '-' || r == '_' || r == '.' || unicode.IsDigit(r) })
	return first == 0 && !access.IsKeyName(word[:1]) && unicode.IsLower(rune(word[0]))
}

// placeSuffixes end the name of a flag that takes a place, not a key: --token-url, --key-file.
var placeSuffixes = []string{"URL", "URI", "FILE", "PATH", "DIR", "ENDPOINT", "HOST", "SERVER"}

func placeFlag(name string) bool {
	parts := strings.FieldsFunc(strings.ToUpper(name), func(r rune) bool { return r == '-' || r == '_' || r == '.' })
	return len(parts) > 1 && slices.Contains(placeSuffixes, parts[len(parts)-1])
}

// isPlace reports a value that is an address or a path, not a key.
func isPlace(v string) bool {
	if strings.Contains(v, "://") {
		return true
	}
	for _, prefix := range []string{"/", "~/", "./", "../", `\\`, "$HOME/", "${HOME}/", "%USERPROFILE%"} {
		if strings.HasPrefix(v, prefix) {
			return true
		}
	}
	return len(v) > 2 && v[1] == ':' && (v[2] == '\\' || v[2] == '/')
}

// maskUserPassword hides the password of "user:password", the form curl and wget take after -u
// and --user. A drive path (C:\…) and an address are not that form.
func maskUserPassword(v string) string {
	i := strings.IndexByte(v, ':')
	if i == 0 {
		// ":password", the form with no user name.
		return ":" + maskUnlessReference(v[1:])
	}
	if i < 0 || strings.Contains(v, "://") || i == 1 && len(v) > 2 && (v[2] == '\\' || v[2] == '/') {
		return maskValue(v)
	}
	return v[:i+1] + maskUnlessReference(v[i+1:])
}

// maskValue hides what can be a key inside one word of a command line: NAME=value and NAME:value
// pieces named like a key (a connection string, a header), an address, parts between slashes
// that look like a key, and, in a word of several pieces ("Authorization: Bearer …"), the piece
// after the name of a key, after the scheme that follows such a name, or after the word of a
// scheme.
func maskValue(v string) string {
	if !strings.ContainsAny(v, " \t") {
		if !strings.Contains(v, "://") {
			v = maskSlashedKey(v)
		}
		v = maskAddress(v)
		if !strings.Contains(v, "://") {
			v = maskParts(maskNamed(v))
		}
		return v
	}
	const (
		none = iota
		// label: after "Authorization:"; a scheme may come before the credential.
		label
		// credential: the next piece is the credential itself.
		credential
	)
	state := none
	// rest: a piece named a key and its value began; the value may hold spaces
	// (`{"token":"one two"}`), so every piece after it is masked too.
	rest := false
	pieces := strings.FieldsFunc(v, func(r rune) bool { return r == ' ' || r == '\t' })
	var b strings.Builder
	at := 0
	for k, piece := range pieces {
		i := at + strings.Index(v[at:], piece)
		b.WriteString(v[at:i])
		at = i + len(piece)
		if rest {
			b.WriteString(maskQuoted(piece))
			continue
		}
		last := k == len(pieces)-1
		name, value, isLabel := cutLabel(piece)
		isLabel = isLabel && (access.IsKeyName(name) || credentialHeaders[strings.ToLower(name)])
		switch low := strings.ToLower(piece); {
		case state == label && isScheme(piece) && !last:
			state = credential
		case state != none:
			// The credential, and every piece after it: a value may hold spaces.
			state, rest = none, true
			if strings.HasPrefix(piece, `"`) || strings.HasPrefix(piece, "'") {
				piece = maskQuoted(piece)
			} else {
				piece = maskUnlessReference(piece)
			}
		case low == "bearer" || low == "basic":
			state = credential
		case isLabel && value == "":
			state = label
		case isLabel && isScheme(value) && !last:
			state = credential
		case isLabel:
			colon := strings.IndexByte(piece, ':')
			piece = piece[:colon+1] + maskQuoted(value)
			rest = true
		default:
			if masked := maskValue(piece); masked != piece {
				rest = rest || namesKey(piece)
				piece = masked
			}
		}
		b.WriteString(piece)
	}
	b.WriteString(v[at:])
	return b.String()
}

// namesKey reports a piece that holds a NAME=value or NAME:value pair whose name is a key name.
func namesKey(piece string) bool {
	for _, part := range strings.FieldsFunc(piece, func(r rune) bool { return strings.ContainsRune(namedSeparators, r) }) {
		if i := strings.IndexAny(part, "=:"); i > 0 && access.IsKeyName(assignedName(strings.Trim(part[:i], jsonPunct))) {
			return true
		}
	}
	return false
}

// keyPairName is the name of the first NAME=value or NAME:value pair of a word whose name is a key
// name, "" when there is none.
func keyPairName(piece string) string {
	for _, part := range strings.FieldsFunc(piece, func(r rune) bool { return strings.ContainsRune(namedSeparators+" \t", r) }) {
		if i := strings.IndexAny(part, "=:"); i > 0 {
			if name := assignedName(strings.Trim(part[:i], jsonPunct)); access.IsKeyName(name) {
				return name
			}
		}
	}
	return ""
}

// cutLabel splits "Name:value" (a header) at its first colon, when what stands before it is a
// plain name.
func cutLabel(piece string) (name, value string, ok bool) {
	name, value, ok = strings.Cut(piece, ":")
	name = strings.Trim(name, jsonPunct)
	if !ok || name == "" || strings.ContainsAny(name, `/\;,&=@`) {
		return "", "", false
	}
	return name, value, true
}

// isScheme reports a word that can be the scheme of an Authorization header (Bearer, Basic,
// Token, Digest or one nothing knows): letters only, short.
func isScheme(word string) bool {
	if len(word) < 2 || len(word) > 20 {
		return false
	}
	for _, r := range word {
		if (r < 'a' || r > 'z') && (r < 'A' || r > 'Z') {
			return false
		}
	}
	return true
}

// namedSeparators split the pieces of a word that names its values: a connection string
// ("Server=db;User Id=sa;Password=…;"), a list of pairs.
const namedSeparators = ";,&"

// maskNamed masks every NAME=value and NAME:value piece of a word whose name is a key name
// (PGPASSWORD=…, Password=…, X-Api-Key:…), wherever it stands in the word.
func maskNamed(v string) string {
	if !strings.ContainsAny(v, "=:") {
		return v
	}
	var b strings.Builder
	start := 0
	for i := 0; i <= len(v); i++ {
		if i < len(v) && !strings.ContainsRune(namedSeparators, rune(v[i])) {
			continue
		}
		if piece := v[start:i]; maskNamedPiece(piece) != piece {
			// The value of a key runs to the end of the word: it may hold a separator
			// ({"token":"a,b"}, Password=p;q).
			tail := v[start:]
			kept := strings.TrimRight(tail, namedSeparators)
			b.WriteString(maskNamedPiece(kept) + tail[len(kept):])
			return b.String()
		}
		b.WriteString(v[start:i])
		if i < len(v) {
			b.WriteByte(v[i])
		}
		start = i + 1
	}
	return b.String()
}

func maskNamedPiece(piece string) string {
	i := strings.IndexAny(piece, "=:")
	if i <= 0 {
		return piece
	}
	name := strings.Trim(piece[:i], jsonPunct)
	if strings.ContainsAny(name, `/\@`) || !access.IsKeyName(assignedName(name)) {
		return piece
	}
	if strings.ContainsAny(piece[:i], `"'{`) {
		// A pair of a JSON object keeps its quotes and closing brackets: {"apiKey":"••••"}.
		return piece[:i+1] + maskQuoted(piece[i+1:])
	}
	return piece[:i+1] + maskUnlessReference(piece[i+1:])
}

// maskQuoted masks a value written with quotes, a comma or closing brackets around it (in a JSON
// object, in the arguments of a call) and keeps them.
func maskQuoted(v string) string {
	inner := strings.TrimLeft(v, ` "'`)
	open := v[:len(v)-len(inner)]
	core := strings.TrimRight(inner, ` "',;)}]`)
	if core == "" {
		return v
	}
	return open + maskUnlessReference(core) + inner[len(core):]
}

// jsonPunct are the characters around a name or a value of a JSON object in an argument.
const jsonPunct = ` "'{}[]`

// variableName is a value that only names a variable: $NAME, $env:NAME, %NAME%, ${NAME}, and
// the ${env:NAME}, ${input:NAME} forms of the apps' own settings. A reference with a default
// (${NAME:-value}) or with text around it (${PREFIX}literal) is more than a name.
var variableName = regexp.MustCompile(`^(\$(env:)?[A-Za-z_][A-Za-z0-9_]*|%[A-Za-z_][A-Za-z0-9_]*%|\$\{((env|input|file|config|secret):)?[A-Za-z_][A-Za-z0-9_.\-]*\})$`)

// maskUnlessReference hides a value given for a key, unless the whole value only names a
// variable that holds it.
func maskUnlessReference(value string) string {
	if value == "" || variableName.MatchString(value) {
		return value
	}
	return secrets.Mask
}

// maskAddress hides what can be a key inside an address: the password before "@", values of
// the query and of the fragment that are named like keys or look like one, and path parts that
// look like a key. It works on the text itself and never depends on the address being a valid
// URL: an address with a variable in it ("${BASE}/mcp?token=...") is masked the same way.
func maskAddress(s string) string {
	rest := s
	scheme := ""
	if i := strings.Index(rest, "://"); i >= 0 {
		scheme, rest = rest[:i+3], rest[i+3:]
	}
	fragment := ""
	if i := strings.IndexByte(rest, '#'); i >= 0 {
		rest, fragment = rest[:i], rest[i+1:]
	}
	query := ""
	hasQuery := false
	if i := strings.IndexByte(rest, '?'); i >= 0 {
		rest, query, hasQuery = rest[:i], rest[i+1:], true
	}
	authority, path := rest, ""
	if i := strings.IndexByte(rest, '/'); i >= 0 {
		authority, path = rest[:i], rest[i:]
	}
	if i := strings.LastIndexByte(authority, '@'); i >= 0 {
		user := authority[:i]
		if name, _, hasPassword := strings.Cut(user, ":"); hasPassword {
			user = name + ":" + secrets.Mask
		} else if looksLikeKey(user) {
			user = secrets.Mask
		}
		authority = user + authority[i:]
	}
	if path != "" {
		path = maskParts(path)
	}
	out := scheme + authority + path
	if hasQuery {
		out += "?" + maskPairs(query)
	}
	if fragment != "" || strings.HasSuffix(s, "#") {
		out += "#" + maskPairs(fragment)
	}
	return out
}

// maskPairs masks the values of "name=value&name=value" that are named like a key or look like
// one. A value that only points at a variable stays.
func maskPairs(pairs string) string {
	if pairs == "" {
		return ""
	}
	list := strings.Split(pairs, "&")
	for i, pair := range list {
		name, value, ok := strings.Cut(pair, "=")
		if !ok {
			if looksLikeKey(pair) {
				list[i] = secrets.Mask
			}
			continue
		}
		// A name or a value written with percent escapes (api%5Fkey) is the same name or value
		// to the server that reads it.
		if value != "" && (access.IsKeyName(name) || access.IsKeyName(unescapeQuery(name)) ||
			looksLikeKey(value) || looksLikeKey(unescapeQuery(value))) {
			list[i] = name + "=" + maskUnlessReference(value)
		}
	}
	return strings.Join(list, "&")
}

// looksLikeKey reports whether a piece of an address or of an argument is a key by its form:
// the fixed beginning of a well-known service's keys, or a long random run. A variable reference
// is not a key, and neither is a name: "server-filesystem@2025.8.21" and
// "github-mcp-server:v0.20.1" are long and varied, yet they read as words.
func looksLikeKey(part string) bool {
	if part == "" || strings.Contains(part, "${") {
		return false
	}
	if HasTokenPrefix(part) {
		return true
	}
	// The digest of a container image is public: it names the image.
	if i := strings.Index(part, "@sha256:"); i >= 0 && isHex(part[i+len("@sha256:"):], 64) {
		part = part[:i]
	}
	return LooksRandom(part) && !readsAsName(part) || hexKey(part) || unreadableRun(part)
}

func isHex(s string, n int) bool {
	if len(s) != n {
		return false
	}
	for _, c := range s {
		if (c < '0' || c > '9') && (c < 'a' || c > 'f') {
			return false
		}
	}
	return true
}

// nameSwitchShare is the share of places where a name may switch between lower-case letters,
// capitals and digits. A random run switches at about every second character; a name made of
// words and version numbers does so a few times in all.
const nameSwitchShare = 0.25

// readsAsName tells a name from a random run by how often the kind of character changes
// inside its words (the words being what stands between "-", "_", ".", "@", ":" and the like).
// A capital that starts a word (the "N" of "FolderName") is counted once, not twice.
func readsAsName(part string) bool {
	switches, chars := kindSwitches(part)
	return chars > 0 && float64(switches) < nameSwitchShare*float64(chars)
}

// kindSwitches counts the letters and digits of a text and the places where their kind changes
// inside a word (see readsAsName).
func kindSwitches(part string) (switches, chars int) {
	const (
		none = iota
		lower
		upper
		digit
	)
	prev := none
	for _, r := range part {
		kind := none
		switch {
		case unicode.IsDigit(r):
			kind = digit
		case unicode.IsUpper(r):
			kind = upper
		case unicode.IsLetter(r):
			kind = lower
		}
		if kind != none {
			chars++
			if prev != none && prev != kind && (prev != upper || kind != lower) {
				switches++
			}
		}
		prev = kind
	}
	return switches, chars
}

// quoteArg wraps an argument that holds a space, so the line can be read back unambiguously.
func quoteArg(arg string) string {
	if arg == "" {
		return `""`
	}
	if strings.ContainsAny(arg, " \t") {
		return `"` + strings.ReplaceAll(arg, `"`, `\"`) + `"`
	}
	return arg
}

// unescapeQuery decodes the percent escapes and pluses of a part of a query; a part that is no
// valid escape stays as written.
func unescapeQuery(s string) string {
	if !strings.ContainsAny(s, "%+") {
		return s
	}
	if u, err := url.QueryUnescape(s); err == nil {
		return u
	}
	return s
}
