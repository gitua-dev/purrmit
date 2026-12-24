package checks

import (
	"path"
	"regexp"
	"slices"
	"strings"
)

// The raw reading of download-and-run. The parsed pipeline (downloadPipeline) reads a line the
// way a shell splits it into words, so it cannot see a command that stands in a string of
// another language, a function body, a case arm or any other place its word model does not
// cover, and a file is not known to be shell at all. This reading does not split words: it
// looks at the text itself, wherever a download stands, for its output reaching something that
// runs it, through a pipe (with any filters in between) or through a file or a variable the
// download fills and a later command runs. Whatever the text around it, the one form it lets
// pass is a match lying wholly inside the argument of echo or printf whose output goes nowhere
// but the screen or a file.

const (
	// maxRawSegment bounds how far after a download its pipeline is followed (bytes).
	maxRawSegment = 4096
	// maxRawPipes bounds the commands of a pipeline followed after a download.
	maxRawPipes = 16
	// maxRawWindow bounds how far after a download a run of the file or the value it filled is
	// looked for (bytes), and maxRawSites how many mentions of it there are looked at.
	maxRawWindow = 16 << 10
	maxRawSites  = 64
	// maxRawProducers bounds the downloads of one text that are followed.
	maxRawProducers = 4096
	// maxContext bounds how far back the command around a mention is read (bytes).
	maxContext = 256
)

// producerWords are the programs that download, and the download methods of .NET's WebClient
// (with their dot), in lower case.
var producerWords = []string{"curl", "wget", "fetch", "iwr", "irm", "invoke-webrequest", "invoke-restmethod", ".downloadstring", ".downloaddata", ".downloadfile"}

// producers returns where the words of producerWords stand in the text as whole words, in
// order, at most maxRawProducers of them. It scans the lower-cased text with strings.Index, so
// its cost stays linear in the text.
func producers(text string) [][2]int {
	lower := asciiLower(text)
	var out [][2]int
	for _, w := range producerWords {
		for i := 0; i < len(lower) && len(out) < maxRawProducers; {
			k := strings.Index(lower[i:], w)
			if k < 0 {
				break
			}
			k += i
			i = k + len(w)
			if w[0] != '.' && strings.HasPrefix(lower[i:], ".exe") {
				// curl.exe, the name PowerShell users write to get past its curl alias.
				i += len(".exe")
			}
			if w[0] != '.' && k > 0 && isNameByte(lower[k-1]) || i < len(lower) && isNameByte(lower[i]) {
				continue
			}
			out = append(out, [2]int{k, i})
		}
	}
	slices.SortFunc(out, func(a, b [2]int) int { return a[0] - b[0] })
	return out
}

// rawShells read their standard input as commands; rawInterpreters do too when they are given
// no program file and no code of their own.
var (
	rawShells = map[string]bool{
		"sh": true, "bash": true, "zsh": true, "dash": true, "ksh": true, "mksh": true, "ash": true, "yash": true,
		"fish": true, "csh": true, "tcsh": true, "cmd": true, "powershell": true, "pwsh": true,
		"iex": true, "invoke-expression": true, "$shell": true,
	}
	rawInterpreters = map[string]bool{
		"python": true, "python2": true, "python3": true, "py": true, "node": true, "nodejs": true, "perl": true,
		"ruby": true, "php": true, "bun": true, "deno": true, "lua": true, "tclsh": true, "osascript": true,
	}
	// codeLetters are, per interpreter, the short options that give it its program in the next
	// word or straight after the letter (code, a module, a file), so it does not read one from
	// standard input. Per interpreter: the same letter means something else elsewhere (`-E` is
	// code for perl and "ignore the environment" for python).
	codeLetters = map[string]string{
		"python": "cm", "py": "cm", "node": "ep", "nodejs": "ep", "bun": "ep", "deno": "", "perl": "eE",
		"ruby": "e", "php": "rf", "lua": "e", "tclsh": "", "osascript": "e",
	}
	// codeLong are long options and words that give any interpreter its program.
	codeLong = map[string]bool{"--eval": true, "--print": true, "eval": true, "--command": true}
	// valueOptions are, per interpreter, options whose value is the next word (not a program
	// file): `python3 -X dev -`, `node -r ./setup.js`.
	valueOptions = map[string]map[string]bool{
		"python": {"-X": true, "-W": true}, "py": {"-X": true, "-W": true},
		"node":   {"-r": true, "--require": true, "--import": true, "--loader": true, "-C": true, "--conditions": true},
		"nodejs": {"-r": true, "--require": true, "--import": true, "--loader": true, "-C": true, "--conditions": true},
		"ruby":   {"-r": true, "-I": true}, "lua": {"-l": true}, "php": {"-d": true, "-c": true},
	}
	// passThrough are programs that run the command after their own options and values.
	passThrough = map[string]bool{
		"sudo": true, "doas": true, "env": true, "command": true, "exec": true, "nohup": true, "nice": true, "time": true,
		"busybox": true, "stdbuf": true, "timeout": true, "xargs": true, "ionice": true, "chrt": true, "setsid": true,
	}
	// launchers run the file or the value named after them (with options in between).
	launchers = map[string]bool{
		"source": true, ".": true, "call": true, "start": true, "start-process": true, "invoke-item": true,
		"wscript": true, "cscript": true, "eval": true, "iex": true, "invoke-expression": true,
	}
)

// rawName is a word as a program name: lower case, without its folder, quotes and ".exe".
func rawName(word string) string {
	word = strings.Trim(word, `"'`+"`()")
	if strings.HasPrefix(word, "$") {
		return "$" + strings.ToLower(strings.Trim(word[1:], "{}"))
	}
	return programName(strings.Trim(word, "{}"))
}

// interpreterName reports an interpreter by name, version numbers included ("python3.12").
func interpreterName(name string) bool {
	return rawInterpreters[name] || rawInterpreters[strings.TrimRight(name, "0123456789.")]
}

// joinContinuations returns the text with every line that goes on in the next one joined to
// it: a line ending in a backslash, a pipe, "&&" or "||". The joins are written as blanks, so
// every position of the text stays where it was.
func joinContinuations(text string) string {
	var b []byte
	start := 0
	for start < len(text) {
		nl := strings.IndexByte(text[start:], '\n')
		if nl < 0 {
			break
		}
		nl += start
		line := strings.TrimRight(text[start:nl], " \t\r")
		end := start + len(line)
		switch {
		case strings.HasSuffix(line, `\`):
			if b == nil {
				b = []byte(text)
			}
			for i := end - 1; i <= nl; i++ {
				b[i] = ' '
			}
		case strings.HasSuffix(line, "|") || strings.HasSuffix(line, "&&"):
			if b == nil {
				b = []byte(text)
			}
			for i := end; i <= nl; i++ {
				b[i] = ' '
			}
		}
		start = nl + 1
	}
	if b == nil {
		return text
	}
	return string(b)
}

// rawDownload reads a text for download-and-run without splitting it into shell words. It
// returns the address of the first download found to be run, masked.
func rawDownload(text string) (address string, found bool) {
	if !containsFold(text, "curl", "wget", "fetch", "iwr", "irm", "invoke-web", "invoke-rest", ".download") {
		return "", false
	}
	text = joinContinuations(text)
	downloads := producers(text)
	for n, loc := range downloads {
		start, end := loc[0], loc[1]
		method := text[start] == '.'
		if !method && start > 0 && strings.IndexByte("-._$", text[start-1]) >= 0 {
			continue
		}
		if end >= len(text) {
			continue
		}
		// A download's words follow a blank, or $IFS written to stand for one.
		ifs := strings.HasPrefix(text[end:], "$IFS") || strings.HasPrefix(text[end:], "${IFS}")
		if method && text[end] != '(' || !method && text[end] != ' ' && text[end] != '\t' && !ifs {
			continue
		}
		segEnd, _ := scanCommand(text, end)
		if n+1 < len(downloads) {
			// The next download starts a command of its own: reading each download's words to
			// the end of a long line would cost the square of the downloads on it.
			segEnd = max(end, min(segEnd, downloads[n+1][0]))
		}
		if strings.TrimSpace(text[end:segEnd]) == "" {
			// A download with nothing to download: a name in a list or an expression.
			continue
		}
		address := quote(MaskAddress(urlInText.FindString(text[start:segEnd])))
		if runEnd, ok := pipedToRunner(text, end); ok && !shownOnly(text, start, runEnd) {
			return address, true
		}
		if runEnd, ok := fetchedThenRun(text, start, end, segEnd); ok && !shownOnly(text, start, runEnd) {
			return address, true
		}
	}
	return "", false
}

// scanCommand reads from i to the end of a command: the index of the first character after it
// and whether it ends in a pipe into a next command. Quotes opened after i hold separators and
// pipes as text; a line break always ends the command.
func scanCommand(text string, i int) (end int, pipe bool) {
	limit := min(len(text), i+maxRawSegment)
	var q byte
	for ; i < limit; i++ {
		c := text[i]
		switch {
		case c == '\n':
			return i, false
		case q != 0:
			if c == q {
				q = 0
			} else if c == '\\' && q == '"' && i+1 < limit {
				i++
			}
		case c == '\\':
			i++
		case c == '\'' || c == '"':
			q = c
		case c == ';':
			return i, false
		case c == '&':
			if i+1 >= len(text) || text[i+1] == '&' || text[i+1] == ' ' || text[i+1] == '\t' || text[i+1] == '\r' || text[i+1] == ')' {
				return i, false
			}
		case c == '|':
			if i+1 < len(text) && text[i+1] == '|' {
				return i, false
			}
			return i, true
		}
	}
	return limit, false
}

// pipedToRunner follows the pipeline that starts in the command at from: whether a later
// command of it runs its standard input, and where that command's name ends.
func pipedToRunner(text string, from int) (int, bool) {
	i := from
	for range maxRawPipes {
		end, pipe := scanCommand(text, i)
		if !pipe {
			return 0, false
		}
		i = end + 1
		if i < len(text) && text[i] == '&' {
			i++
		}
		if runEnd, ok := runsInput(text, i); ok {
			return runEnd, true
		}
	}
	return 0, false
}

// rawWords splits a command into words at blanks, up to its end (a separator, a pipe, a
// closing quote or bracket), with the start of each word.
func rawWords(text string, i int) (words []string, starts []int) {
	limit := min(len(text), i+maxRawSegment)
	for i < limit {
		for i < limit && (text[i] == ' ' || text[i] == '\t' || text[i] == '\r' || text[i] == '\\') {
			i++
		}
		if i >= limit || strings.IndexByte(";&|)'\"`\n,", text[i]) >= 0 {
			return words, starts
		}
		j := i
		for j < limit && strings.IndexByte(" \t\r;&|)'\"`\n,", text[j]) < 0 {
			j++
		}
		words, starts = append(words, text[i:j]), append(starts, i)
		i = j
	}
	return words, starts
}

// runsInput reports whether the command at i runs what it reads on standard input: a shell, or
// an interpreter given no program of its own, after any pass-through programs.
func runsInput(text string, i int) (int, bool) {
	for i < len(text) && strings.IndexByte(" \t\r({\"'\\", text[i]) >= 0 {
		i++
	}
	words, starts := rawWords(text, i)
	for k := 0; k < len(words); k++ {
		name := rawName(words[k])
		switch {
		case rawShells[name]:
			return starts[k] + len(words[k]), true
		case interpreterName(name):
			family := interpreterFamily(name)
			rest := words[k+1:]
			for n := 0; n < len(rest); n++ {
				w := rest[n]
				switch {
				case w == "-":
					return starts[k] + len(words[k]), true
				case codeOption(family, w):
					return 0, false
				case valueOptions[family][w]:
					n++
				case strings.HasPrefix(w, "-"), w == "run" && (name == "deno" || name == "bun"):
				default:
					// A program file of its own: the input is its data.
					return 0, false
				}
			}
			return starts[k] + len(words[k]), true
		case passThrough[name]:
			// Its options and their values, then the command it runs.
			for k+1 < len(words) && optionLike(words[k+1], words[k]) {
				k++
			}
		default:
			return 0, false
		}
	}
	return 0, false
}

// interpreterFamily is the interpreter without its version (python3.12 -> python).
func interpreterFamily(name string) string {
	if _, ok := codeLetters[name]; ok {
		return name
	}
	return strings.TrimRight(name, "0123456789.")
}

// codeOption reports an option that gives the interpreter its program, alone or in a cluster
// of short options (`-uc`, `-mjson.tool`). An interpreter not in codeLetters takes any of the
// common letters, so a doubt costs a finding missed on a rare spelling, never one made up.
func codeOption(family, w string) bool {
	if codeLong[w] {
		return true
	}
	letters, known := codeLetters[family]
	if !known {
		letters = "cmeErp"
	}
	if len(w) < 2 || w[0] != '-' || w[1] == '-' {
		return false
	}
	// The first letter of a cluster that is not a code option may take a value of its own
	// (`-W ignore`), so only the letters up to the first one with a value count.
	for _, r := range w[1:] {
		if strings.ContainsRune(letters, r) {
			return true
		}
		if valueOptions[family]["-"+string(r)] {
			return false
		}
	}
	return false
}

// optionLike reports a word after a pass-through program that is one of its options, an
// option's value (after a short option), a setting or a number, not the command it runs.
func optionLike(word, prev string) bool {
	switch {
	case strings.HasPrefix(word, "-"), strings.Contains(word, "="):
		return true
	case word[0] >= '0' && word[0] <= '9':
		// A number, a duration: `timeout 5`, `nice -n 10`.
		return true
	case len(prev) == 2 && prev[0] == '-' && prev[1] != '-':
		return !rawShells[rawName(word)] && !interpreterName(rawName(word))
	}
	return false
}

// fetchedThenRun reports a download that fills a file or a variable which a later command runs,
// and where the run ends. start and end are the download's name, segEnd the end of its command.
func fetchedThenRun(text string, start, end, segEnd int) (int, bool) {
	limit := min(len(text), segEnd+maxRawWindow)
	if name := assignedTo(text, start); name != "" {
		if runEnd, ok := runsValue(text, segEnd, limit, name); ok {
			return runEnd, true
		}
	}
	target, from := downloadTarget(text, start, end, segEnd)
	if target == "" {
		return 0, false
	}
	return runsFile(text, from, limit, target)
}

// assignedTo returns the variable a download at start is assigned to (`$s = iwr …`,
// `s=$(curl …)`, `$c = (New-Object Net.WebClient).DownloadString(…)`), or "". It reads back
// from the download, so its cost does not grow with the text before it.
func assignedTo(text string, start int) string {
	i := start
	skipBlank := func() {
		for i > 0 && (text[i-1] == ' ' || text[i-1] == '\t') {
			i--
		}
	}
	skipBlank()
	// (New-Object Net.WebClient) before a method.
	if i > 0 && text[i-1] == ')' {
		open := strings.LastIndexByte(text[max(0, i-maxContext):i], '(')
		if open < 0 {
			return ""
		}
		open += max(0, i-maxContext)
		if !strings.HasPrefix(strings.ToLower(strings.TrimSpace(text[open+1:i-1])), "new-object") {
			return ""
		}
		i = open
		skipBlank()
	}
	// The openings of a substitution or a group: $( ( `
	for n := 0; n < 4 && i > 0 && (text[i-1] == '(' || text[i-1] == '`' || text[i-1] == '$' && i < len(text) && text[i] == '('); n++ {
		i--
		skipBlank()
	}
	if i == 0 || text[i-1] != '=' {
		return ""
	}
	i--
	if i > 0 && strings.IndexByte("=!<>+-*/:.", text[i-1]) >= 0 {
		// A comparison or a compound operator, not an assignment.
		return ""
	}
	skipBlank()
	end := i
	for i > 0 && isNameByte(text[i-1]) {
		i--
	}
	if i == end || text[i] >= '0' && text[i] <= '9' {
		return ""
	}
	return text[i:end]
}

// valueRunner matches the end of a command that runs the value given right after it.
var valueRunner = regexp.MustCompile(`(?i)(?:\b(?:iex|invoke-expression|eval|exec|source)|\b(?:ba|z|da|k|mk)?sh\s+(?:-[a-z]+\s+)*-[a-z]*c|\bpython[0-9.]*\s+-c|\b(?:node|perl|ruby)\s+-e|<<<)\s*(?:-command\s+)?[("'\s]*$`)

// runsValue reports a later command that runs the variable name: as the code of a runner
// (`iex $s`, `eval "$s"`, `bash -c "$s"`) or piped into one (`$s | iex`, `echo "$s" | sh`).
func runsValue(text string, from, limit int, name string) (int, bool) {
	for _, ref := range []string{"$" + name, "${" + name + "}"} {
		sites := 0
		for i := from; i < limit && sites < maxRawSites; {
			k := strings.Index(text[i:limit], ref)
			if k < 0 {
				break
			}
			k += i
			i = k + len(ref)
			if i < len(text) && isNameByte(text[i]) {
				continue
			}
			sites++
			ctx := max(0, k-maxContext)
			if nl := strings.LastIndexByte(text[ctx:k], '\n'); nl >= 0 {
				ctx += nl + 1
			}
			if valueRunner.MatchString(text[ctx:k]) {
				return i, true
			}
			if runEnd, ok := pipedToRunner(text, k); ok {
				return runEnd, true
			}
		}
	}
	return 0, false
}

func isNameByte(c byte) bool {
	return c == '_' || c >= '0' && c <= '9' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z'
}

// downloadTarget returns the file a download writes (its last path element as written) and
// where a run of it may start being looked for: the option of the program (`-o`, `-O`,
// `--output`, `-OutFile`), a redirection, WebClient's DownloadFile, or for wget and curl -O the
// last element of the address.
func downloadTarget(text string, start, end, segEnd int) (string, int) {
	name := strings.ToLower(strings.Trim(text[start:end], "."))
	if name == "downloadfile" {
		// DownloadFile('address', 'file')
		args := text[end:segEnd]
		if c := strings.IndexByte(args, ','); c >= 0 {
			return fileTarget(strings.Trim(strings.TrimSpace(strings.TrimRight(args[c+1:], ") ;")), `"'`)), segEnd
		}
		return "", 0
	}
	words, starts := splitBlank(text[end:segEnd])
	remoteName := name == "wget"
	var url string
	urlEnd := 0
	for k := 0; k < len(words); k++ {
		w := strings.Trim(words[k], `"'`)
		lw := strings.ToLower(w)
		next := func() (string, int) {
			if k+1 < len(words) {
				return fileTarget(strings.Trim(words[k+1], `"'`)), end + starts[k+1] + len(words[k+1])
			}
			return "", 0
		}
		switch {
		case strings.HasPrefix(w, ">"):
			if t := strings.TrimLeft(w, ">"); t != "" {
				return fileTarget(strings.Trim(t, `"'`)), end + starts[k] + len(words[k])
			}
			return next()
		case name == "curl" && w == "--output", name == "wget" && w == "--output-document":
			return next()
		case name == "curl" && strings.HasPrefix(w, "--output="), name == "wget" && strings.HasPrefix(w, "--output-document="):
			_, v, _ := strings.Cut(w, "=")
			return fileTarget(v), end + starts[k] + len(words[k])
		case (name == "curl" || name == "wget") && len(w) >= 2 && w[0] == '-' && w[1] != '-':
			// A cluster of short options; the output option takes the rest of the word or the
			// next word as its file (-o file, -fsSLo file, -ofile, -qO-).
			letter := byte('o')
			if name == "wget" {
				letter = 'O'
			}
			if i := strings.IndexByte(w, letter); i > 0 {
				if i == len(w)-1 {
					return next()
				}
				return fileTarget(w[i+1:]), end + starts[k] + len(words[k])
			}
			if name == "curl" && strings.IndexByte(w, 'O') > 0 {
				remoteName = true
			}
		case name == "curl" && w == "--remote-name":
			remoteName = true
		case (name == "iwr" || name == "irm" || strings.HasPrefix(name, "invoke-")) && len(lw) > 2 && strings.HasPrefix("-outfile", lw):
			return next()
		case strings.Contains(lw, "://") && url == "":
			url, urlEnd = w, end+starts[k]+len(words[k])
		}
	}
	if remoteName && url != "" {
		u := url
		if q := strings.IndexAny(u, "?#"); q >= 0 {
			u = u[:q]
		}
		if _, p, ok := strings.Cut(u, "://"); ok && strings.Contains(p, "/") {
			return fileTarget(path.Base(p)), urlEnd
		}
	}
	return "", 0
}

// fileTarget returns the last path element of a file a download writes, or "" for none that
// can be run (standard output, the null device, an empty name).
func fileTarget(file string) string {
	file = strings.Trim(file, `"'();`)
	switch strings.ToLower(file) {
	case "", "-", "/dev/null", "/dev/stdout", "/dev/stderr", "nul", "$null", ".", "..":
		return ""
	}
	if i := strings.LastIndexAny(file, `/\`); i >= 0 {
		file = file[i+1:]
	}
	if file == "" || file == "." || file == ".." {
		return ""
	}
	return file
}

// splitBlank splits a text at blanks, with the start of each word.
func splitBlank(s string) (words []string, starts []int) {
	i := 0
	for i < len(s) {
		for i < len(s) && (s[i] == ' ' || s[i] == '\t' || s[i] == '\r') {
			i++
		}
		j := i
		for j < len(s) && s[j] != ' ' && s[j] != '\t' && s[j] != '\r' {
			j++
		}
		if j > i {
			words, starts = append(words, s[i:j]), append(starts, i)
		}
		i = j
	}
	return words, starts
}

// runsFile reports a later command that runs the file: given to a shell, an interpreter or a
// launcher (`sh x`, `python3 x`, `. x`), or started by its path (`./x`, `/tmp/x`, `& .\x.ps1`).
func runsFile(text string, from, limit int, file string) (int, bool) {
	sites := 0
	for i := from; i < limit && sites < maxRawSites; {
		k := strings.Index(text[i:limit], file)
		if k < 0 {
			return 0, false
		}
		k += i
		i = k + len(file)
		after := k + len(file)
		if after < len(text) && strings.IndexByte(" \t\r\n;&|)}'\"`", text[after]) < 0 {
			continue
		}
		// The word the mention ends: back to a blank, a quote or a separator.
		w := k
		for w > 0 && k-w < maxContext && (strings.IndexByte(" \t\r\n;&|({'\"`=", text[w-1]) < 0 || paramBrace(text, w-1)) {
			w--
		}
		if w < k && strings.IndexByte(`/\`, text[k-1]) < 0 {
			// The name is the end of a longer name.
			continue
		}
		sites++
		if startsFile(text, w, k) {
			return after, true
		}
	}
	return 0, false
}

// startsFile reads the command around the word at w (whose file name starts at k) and reports
// whether it runs that word.
func startsFile(text string, w, k int) bool {
	ctx := max(0, w-maxContext)
	for i := w - 1; i >= ctx; i-- {
		if strings.IndexByte(";&|({\n`", text[i]) >= 0 && !paramBrace(text, i) {
			ctx = i + 1
			break
		}
	}
	prefix := text[ctx:w]
	// The word's own opening quote, then the inside of a string the command stands in.
	prefix = strings.TrimRight(prefix, `"'`)
	if i := unbalancedQuote(prefix); i >= 0 {
		prefix = prefix[i+1:]
	}
	words := strings.Fields(prefix)
	for i := range words {
		words[i] = strings.Trim(words[i], `"'`)
	}
	if len(words) == 0 {
		// The file is the command: only by a path, a bare name is looked up on PATH.
		return w < k
	}
	for i := len(words) - 1; i >= 0; i-- {
		name := rawName(words[i])
		if !rawShells[name] && !interpreterName(name) && !launchers[name] && !passThrough[name] {
			continue
		}
		// Between the runner and the file only options, each with its value if it has one
		// (-ExecutionPolicy Bypass -File x.ps1, cmd /c x.bat, deno run x.ts).
		afterOption := false
		for _, rest := range words[i+1:] {
			if rest == "-" {
				// The program comes from standard input; the words after it are its arguments
				// (node - file.tgz <<'EOF', sh -s - file).
				return false
			}
			option := strings.HasPrefix(rest, "-") || name == "cmd" && strings.HasPrefix(rest, "/") && len(rest) <= 3
			if !option && !afterOption && rest != "run" {
				return false
			}
			afterOption = option
		}
		if passThrough[name] {
			return w < k
		}
		return true
	}
	return false
}

// paramBrace reports a "{" at i that opens a parameter expansion ("${dir}"): part of a word, not
// a group of commands.
func paramBrace(text string, i int) bool {
	return text[i] == '{' && i > 0 && text[i-1] == '$'
}

// unbalancedQuote returns the index of the last quote of a text left open, or -1.
func unbalancedQuote(s string) int {
	open := -1
	var q byte
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case q != 0 && c == q:
			q, open = 0, -1
		case q == 0 && (c == '\'' || c == '"'):
			q, open = c, i
		}
	}
	return open
}

// echoWord matches the commands that only show their arguments.
// A path to them counts too (/bin/echo, /usr/bin/printf).
var echoWord = regexp.MustCompile(`(?i)(?:^|[^A-Za-z0-9_./\\-])(?:/(?:usr/)?bin/)?(echo|printf)[ \t]`)

// shownOnly reports a match from start to end that lies wholly inside the arguments of echo or
// printf whose output is not piped on: the command is shown or written, not run. A command
// substitution inside those arguments runs, so a match after one is not shown only; nor is one
// written into a file that a later command runs.
func shownOnly(text string, start, end int) bool {
	from := max(0, start-maxRawSegment)
	if nl := strings.LastIndexByte(text[from:start], '\n'); nl >= 0 {
		from += nl + 1
	}
	for _, m := range echoWord.FindAllStringSubmatchIndex(text[from:start], -1) {
		argStart := from + m[3]
		stop, piped, live, redirect := echoExtent(text, argStart, start)
		if live || piped || stop < end {
			continue
		}
		if redirect >= 0 {
			if words, _ := rawWords(text[:stop], redirect); len(words) > 0 {
				if file := fileTarget(words[0]); file != "" {
					if _, runs := runsFile(text, stop, min(len(text), stop+maxRawWindow), file); runs {
						continue
					}
				}
			}
		}
		return true
	}
	return false
}

// echoExtent reads the arguments of an echo from i: where they end, whether that end is a pipe
// into another command, whether a command substitution or a backtick opens before upTo, and
// where the file its output is redirected to is named (-1 for none).
func echoExtent(text string, i, upTo int) (end int, piped, live bool, redirect int) {
	var q byte
	redirect = -1
	for ; i < len(text); i++ {
		c := text[i]
		if i < upTo && q != '\'' && (c == '`' || c == '$' && i+1 < len(text) && text[i+1] == '(' || c == '<' && i+1 < len(text) && text[i+1] == '(') {
			live = true
		}
		switch {
		case c == '\n':
			return i, false, live, redirect
		case q != 0:
			if c == q {
				q = 0
			} else if c == '\\' && q == '"' {
				i++
			}
		case c == '\\':
			i++
		case c == '\'' || c == '"':
			q = c
		case c == '&' && i > 0 && (text[i-1] == '>' || text[i-1] == '<'):
			// A redirection of a stream (2>&1), not the end of the command.
		case c == '>' && (i+1 >= len(text) || text[i+1] != '&'):
			for i+1 < len(text) && text[i+1] == '>' {
				i++
			}
			redirect = i + 1
		case c == ';', c == '&', c == ')':
			return i, false, live, redirect
		case c == '|':
			return i, i+1 >= len(text) || text[i+1] != '|', live, redirect
		}
	}
	return len(text), false, live, redirect
}

// launchText writes a command and its arguments as one line that a shell reads back into the
// same words: an argument with a blank, a quote, an operator or nothing in it is single-quoted.
// The raw reading then sees where each argument begins and ends, so the argument of echo stays
// one argument.
func launchText(command string, args []string) string {
	var b strings.Builder
	b.WriteString(command)
	for _, a := range args {
		b.WriteByte(' ')
		if a != "" && !strings.ContainsAny(a, " \t\r\n'\"`$\\|&;()<>{}*?[]#~!") {
			b.WriteString(a)
			continue
		}
		b.WriteByte('\'')
		b.WriteString(strings.ReplaceAll(a, "'", `'\''`))
		b.WriteByte('\'')
	}
	return b.String()
}

// withoutComments blanks the comments of a JavaScript file (or of a language with the same
// comments) that stand on lines of their own: "// curl … | sh" there tells how to install
// something. ok is false when the file is of another language or has no such comment. A line that
// looks the same inside a template string is text the program may run, and stays.
func withoutComments(text, file string) (code string, ok bool) {
	if langs := scriptLangs(file, text); len(langs) != 1 || langs[0] != langJS {
		return "", false
	}
	src := plainBytes(text)
	if len(src) != len(text) {
		return "", false
	}
	out := []byte(text)
	l := newLexer(src, langJS)
	l.comments = func(from, to int) {
		if strings.TrimSpace(src[strings.LastIndexByte(src[:from], '\n')+1:from]) != "" {
			return
		}
		for i := from; i < to; i++ {
			if out[i] != '\n' {
				out[i] = ' '
				ok = true
			}
		}
	}
	l.run()
	return string(out), ok
}
