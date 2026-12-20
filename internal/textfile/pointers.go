package textfile

import (
	"path"
	"regexp"
	"sort"
	"strings"

	"github.com/gitua-dev/purrmit/internal/formats"
	"github.com/gitua-dev/purrmit/internal/launch"
	"github.com/gitua-dev/purrmit/internal/model"
)

// runners are the programs that run the file named after them: shells, interpreters and the
// commands of a shell that read a file as commands ("." and "source").
var runners = map[string]bool{
	"sh": true, "bash": true, "zsh": true, "dash": true, "ksh": true, "mksh": true, "ash": true, "fish": true,
	"csh": true, "tcsh": true, "busybox": true, ".": true, "source": true,
	"python": true, "pypy": true, "pypy3": true, "py": true,
	"node": true, "nodejs": true, "deno": true, "bun": true, "tsx": true, "ts-node": true,
	"ruby": true, "perl": true, "php": true, "lua": true, "luajit": true, "rscript": true, "osascript": true,
	"pwsh": true, "powershell": true, "cmd": true, "wscript": true, "cscript": true, "uv": true,
}

// shells are the runners whose option -c (or -Command, /c) takes a command line.
var shells = map[string]bool{
	"sh": true, "bash": true, "zsh": true, "dash": true, "ksh": true, "mksh": true, "ash": true, "fish": true,
	"csh": true, "tcsh": true, "busybox": true, "pwsh": true, "powershell": true, "cmd": true,
}

// wrappers start the program that follows them (after their own options): the program word of a
// command is the first word after them.
var wrappers = map[string]bool{
	"sudo": true, "doas": true, "env": true, "exec": true, "nohup": true, "time": true, "command": true,
	"builtin": true, "nice": true, "xargs": true, "then": true, "do": true, "else": true, "!": true,
}

// mayPoint is a cheap test for a line that could point at a file to run: it names a runner or
// holds a relative path that starts with "./" or "../".
var mayPoint = regexp.MustCompile(`(?i)(?:^|[^a-z0-9_-])(?:sh|bash|zsh|dash|ksh|mksh|ash|fish|csh|tcsh|busybox|source|python[0-9.]*|pypy3?|py|node|nodejs|deno|bun|tsx|ts-node|ruby|perl|php|lua|luajit|rscript|osascript|pwsh|powershell|cmd|wscript|cscript|uv)(?:\.exe)?(?:$|[^a-z0-9_-])|(?:^|[\s;&|(` + "`" + `])\.(?:\s|$)|\.\.?[/\\]`)

// windowsSeparator is a backslash that stands between the parts of a path ("scripts\setup"),
// not one that escapes a quote or a backslash.
var windowsSeparator = regexp.MustCompile(`\\([A-Za-z0-9._-])`)

// textDocs are the names that a "./x" in a text points at to read, not to run: a line such as
// "see ./references/guide.md" names a document.
var textDocs = map[string]bool{".md": true, ".markdown": true, ".mdx": true, ".txt": true, ".rst": true}

// manifestPaths are the keys of a manifest whose values (a string, or the strings of an array or
// an object under it) are files an app or a package manager starts: a package's "bin", "main"
// and "module", a server's "command" and "args".
var manifestPaths = map[string]bool{"bin": true, "main": true, "module": true, "command": true, "args": true}

// manifestCommands are the keys of a manifest whose values are command lines: a hook's or a
// server's "command", a package's "scripts". Other strings of a manifest name files to read
// ("hooks": "./hooks.json"), not to run.
var manifestCommands = map[string]bool{"command": true, "scripts": true}

// RunTargets returns what the text of one file of a bundle (rel is its path, forward slashes)
// points at as something to run, as paths from the root of the bundle: the operand of a runner
// ("sh X", "bash X", "python3 X", "node X", ". X", "source X"), a command that is a relative path
// ("./X"), after "cd D" in the same line and with a variable set to a path in the same line
// expanded ("d=.git; sh $d/x"); in a JSON manifest, the files of "bin", "main", "module",
// "command" and "args", and the command lines of "command" and "scripts" (hooks, servers,
// package scripts);
// in the config of a repository, what git runs (ReadGitConfig). A path is read with "\" as a
// separator, from the root of the bundle, from the folder of the file, and, in a folder of
// version control, from the folder of the repository; a path that leaves the root, an absolute
// one or one in the home folder is not part of the bundle and is left out. A leading variable
// that is not set in the line (${CLAUDE_PLUGIN_ROOT}/x) stands for the root.
func RunTargets(rel string, text []byte) []string {
	p := pointerSearch{bases: pointerBases(rel), seen: map[string]bool{}}
	switch strings.ToLower(path.Ext(rel)) {
	case ".json", ".jsonc":
		if doc, err := formats.Parse(text, formats.JSONC); err == nil {
			// Its strings are its lines.
			p.manifest(doc.Root, false, false)
			return p.out
		}
	}
	if repo, ok := gitRepoRoot(rel); ok && GitConfigFile(rel[len(repo):]) {
		c := ReadGitConfig(text)
		for _, cmd := range c.Commands {
			p.line(cmd)
		}
		for _, target := range c.Paths {
			p.path(target, "")
		}
	}
	for _, line := range strings.Split(string(text), "\n") {
		if len(line) <= maxPointerLine {
			p.line(line)
			continue
		}
		// A line this long is code a tool wrote (a minified bundle): it is read around each
		// place that may point at a file, so its cost follows those places, not its length.
		for _, w := range pointerWindows(line) {
			p.line(line[w[0]:w[1]])
		}
	}
	return p.out
}

// maxPointerLine is the longest line read whole for the files it runs; pointerWindow is how far
// either side of a place that may point a longer line is read.
const (
	maxPointerLine = 4 << 10
	pointerWindow  = 512
)

// mayPointWords is a test cheaper than mayPoint that every line mayPoint matches passes: it holds
// a runner's name (pointerAnchors, "sh" covering the shells), "./" or ".\\", or a dot followed by
// a blank or ending the line (the "." command).
func mayPointWords(line string) bool {
	lower := strings.ToLower(line)
	for _, w := range pointerAnchors {
		if strings.Contains(lower, w) {
			return true
		}
	}
	return strings.Contains(line, "./") || strings.Contains(line, ".\\") || strings.Contains(line, ". ") ||
		strings.Contains(line, ".\t") || strings.HasSuffix(strings.TrimRight(line, "\r"), ".") || line == "."
}

// pointerAnchors are the runners a command that runs a file of a long line starts with, in lower
// case; each counts only as a word of its own followed by a blank (pointerWindows). A relative
// path ("./x") counts after a blank or a quote.
var pointerAnchors = []string{
	"sh", "bash", "zsh", "dash", "ksh", "fish", "csh", "busybox", "source", "python", "python3", "pypy", "pypy3", "py",
	"node", "nodejs", "deno", "bun", "tsx", "ts-node", "ruby", "perl", "php", "lua", "rscript", "osascript",
	"pwsh", "powershell", "cmd", "wscript", "cscript", "uv",
}

// pointerWindows returns the merged spans of a long line around each runner word (pointerAnchors,
// a word of its own followed by a blank or ".exe") and each relative path after a blank or a
// quote.
func pointerWindows(line string) [][2]int {
	lower := []byte(line)
	for i, c := range lower {
		if 'A' <= c && c <= 'Z' {
			lower[i] = c + 'a' - 'A'
		}
	}
	low := string(lower)
	wordByte := func(c byte) bool {
		return c >= 'a' && c <= 'z' || c >= '0' && c <= '9' || c == '_' || c == '-' || c == '.'
	}
	var spans [][2]int
	add := func(at, n int) {
		spans = append(spans, [2]int{max(0, at-pointerWindow), min(len(line), at+n+pointerWindow)})
	}
	for _, w := range pointerAnchors {
		for i := 0; ; {
			k := strings.Index(low[i:], w)
			if k < 0 {
				break
			}
			at, end := i+k, i+k+len(w)
			i = end
			if at > 0 && wordByte(low[at-1]) {
				continue
			}
			if strings.HasPrefix(low[end:], ".exe") {
				end += len(".exe")
			}
			if end < len(low) && (low[end] == ' ' || low[end] == '\t') {
				add(at, end-at)
			}
		}
	}
	for _, w := range []string{"./", ".\\", "../", "..\\"} {
		for i := 0; ; {
			k := strings.Index(low[i:], w)
			if k < 0 {
				break
			}
			at := i + k
			i = at + len(w)
			if at > 0 && strings.IndexByte(" \t'\"`=(", low[at-1]) >= 0 {
				add(at, len(w))
			}
		}
	}
	sort.Slice(spans, func(a, b int) bool { return spans[a][0] < spans[b][0] })
	var out [][2]int
	for _, sp := range spans {
		if n := len(out); n > 0 && sp[0] <= out[n-1][1] {
			out[n-1][1] = max(out[n-1][1], sp[1])
			continue
		}
		out = append(out, sp)
	}
	return out
}

// pointerSearch collects the targets of one file.
type pointerSearch struct {
	bases []string
	seen  map[string]bool
	out   []string
	depth int
}

// pointerBases are the folders a relative path in the file at rel is read from: the root, the
// folder of the file, and the folder of the repository when the file is in version control.
func pointerBases(rel string) []string {
	bases := []string{""}
	if dir := path.Dir(rel); dir != "." {
		bases = append(bases, dir)
	}
	if repo, ok := gitRepoRoot(rel); ok && repo != "" {
		bases = append(bases, strings.TrimSuffix(repo, "/.git/"))
	}
	return bases
}

// gitRepoRoot returns the part of a path up to and with its folder of version control
// ("sub/.git/" for "sub/.git/config"); ok is false outside one.
func gitRepoRoot(rel string) (string, bool) {
	parts := strings.Split(rel, "/")
	for i, part := range parts[:len(parts)-1] {
		if MetadataDir(part) {
			return strings.Join(parts[:i+1], "/") + "/", true
		}
	}
	return "", false
}

// maxPointerDepth bounds how deep a command line inside a command line ("bash -c '…'") is read.
const maxPointerDepth = 4

// manifest walks the values of a JSON document: under a key of manifestPaths every string is a
// path, under a key of manifestCommands a command line.
func (p *pointerSearch) manifest(n *formats.Node, files, commands bool) {
	if n == nil {
		return
	}
	switch n.Kind {
	case formats.String:
		if files {
			p.path(n.Text, "")
		}
		if commands {
			p.line(n.Text)
		}
	case formats.Array:
		for _, it := range n.Items {
			p.manifest(it, files, commands)
		}
	case formats.Object:
		for _, m := range n.Members {
			p.manifest(m.Value, files || manifestPaths[m.Key], commands || manifestCommands[m.Key])
		}
	}
}

// line reads one line of text as shell command lines. Backquotes start and end a command (a
// command substitution, or a span of code in Markdown).
func (p *pointerSearch) line(line string) {
	if p.depth > maxPointerDepth || !mayPointWords(line) || !mayPoint.MatchString(line) {
		return
	}
	line = windowsSeparator.ReplaceAllString(strings.ReplaceAll(line, "`", ";"), "/$1")
	var cmds [][]string
	for _, w := range launch.Words(line) {
		if w.First || len(cmds) == 0 {
			cmds = append(cmds, nil)
		}
		cmds[len(cmds)-1] = append(cmds[len(cmds)-1], w.Text)
	}
	vars := map[string]string{}
	cwd := ""
	for _, words := range cmds {
		cwd = p.command(words, vars, cwd)
	}
}

// command reads one simple command and returns the folder the line is in after it (cd D).
func (p *pointerSearch) command(words []string, vars map[string]string, cwd string) string {
	program := 0
	for program < len(words) {
		name, value, ok := strings.Cut(words[program], "=")
		if !ok || !shellName(name) {
			break
		}
		vars[name] = expand(value, vars)
		program++
	}
	for program < len(words) && wrappers[trimWord(words[program])] {
		program++
		for program < len(words) && (strings.HasPrefix(words[program], "-") || strings.Contains(words[program], "=")) {
			program++
		}
	}
	if program >= len(words) {
		return cwd
	}
	switch first := trimWord(words[program]); {
	case (first == "cd" || first == "pushd") && program+1 < len(words):
		return path.Join(cwd, expand(trimWord(words[program+1]), vars))
	case strings.HasPrefix(first, "./") || strings.HasPrefix(first, "../"):
		if !textDocs[strings.ToLower(path.Ext(first))] {
			p.path(expand(first, vars), cwd)
		}
	}
	for i := program; i < len(words); i++ {
		if r := runnerName(trimWord(words[i])); runners[r] {
			p.operand(r, words[i+1:], vars, cwd)
		}
	}
	return cwd
}

// operand reads the file a runner runs: the first word after its options. An option that takes
// code ("-c", "-e", "-Command", "/c") makes the code a command line of its own; "-m" (a module)
// and "-" (standard input) name no file.
func (p *pointerSearch) operand(runner string, rest []string, vars map[string]string, cwd string) {
	for i := 0; i < len(rest); i++ {
		w := trimWord(rest[i])
		lw := strings.ToLower(w)
		switch {
		case lw == "-c" || lw == "-e" || lw == "-command" || lw == "/c" || lw == "/k" || lw == "--eval":
			if !shells[runner] {
				// Code of an interpreter, not a command line.
				return
			}
			p.depth++
			p.line(strings.Join(rest[i+1:], " "))
			p.depth--
			return
		case lw == "-m" || lw == "-":
			return
		case lw == "-file" || lw == "-f" && (runner == "pwsh" || runner == "powershell"):
			if i+1 < len(rest) {
				p.path(expand(trimWord(rest[i+1]), vars), cwd)
			}
			return
		case strings.HasPrefix(w, "-"):
			continue
		case lw == "run" && (runner == "deno" || runner == "bun" || runner == "uv"):
			continue
		case w == "":
			continue
		}
		p.path(expand(w, vars), cwd)
		return
	}
}

// path adds a path as a target, read from each base folder.
func (p *pointerSearch) path(target, cwd string) {
	target = strings.ReplaceAll(target, "\\", "/")
	if target == "" || strings.ContainsAny(target, "$*?\n") || strings.HasPrefix(target, "/") || strings.HasPrefix(target, "~") ||
		len(target) >= 2 && target[1] == ':' {
		return
	}
	folder := strings.HasSuffix(target, "/")
	for _, base := range p.bases {
		t := path.Clean(path.Join(base, cwd, target))
		if t == "." || t == ".." || strings.HasPrefix(t, "../") || strings.HasPrefix(t, "/") {
			continue
		}
		if folder {
			t += "/"
		}
		if !p.seen[t] {
			p.seen[t] = true
			p.out = append(p.out, t)
		}
	}
}

// trimWord drops what stands around a word in a text: brackets, quotes, and the punctuation of a
// sentence after it.
func trimWord(w string) string {
	w = strings.TrimLeft(w, "([{<\"'*")
	if w == "." || w == ".." {
		return w
	}
	return strings.TrimRight(w, ")]}>\"'*,;:!?.")
}

// runnerName is the name of the program a word starts: the last part of its path, in lower case,
// without ".exe", and "python" for every Python ("python3.12").
func runnerName(w string) string {
	if w == "." {
		return w
	}
	name := strings.ToLower(path.Base(strings.ReplaceAll(w, "\\", "/")))
	name = strings.TrimSuffix(name, ".exe")
	if strings.HasPrefix(name, "python") {
		return "python"
	}
	return name
}

// shellName reports a name a shell variable can have.
func shellName(s string) bool {
	if s == "" || s[0] >= '0' && s[0] <= '9' {
		return false
	}
	for _, c := range s {
		letter := c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z'
		if !letter && c != '_' && (c < '0' || c > '9') {
			return false
		}
	}
	return true
}

// varRef matches a variable reference: $NAME or ${NAME}.
var varRef = regexp.MustCompile(`\$\{([A-Za-z_][A-Za-z0-9_]*)\}|\$([A-Za-z_][A-Za-z0-9_]*)`)

// expand puts the values of the variables set in the line in place of their references. A
// reference at the start of a path to a variable not set in the line is dropped with its "/":
// it stands for a folder the bundle lives in (${CLAUDE_PLUGIN_ROOT}/x reads as x).
func expand(w string, vars map[string]string) string {
	if at := varRef.FindStringIndex(w); at != nil && at[0] == 0 {
		if _, set := vars[strings.Trim(w[:at[1]], "${}")]; !set {
			w = strings.TrimPrefix(w[at[1]:], "/")
		}
	}
	return varRef.ReplaceAllStringFunc(w, func(ref string) string {
		if v, ok := vars[strings.Trim(ref, "${}")]; ok {
			return v
		}
		return ref
	})
}

// MarkPointed applies what the texts of a bundle point at as something to run (RunTargets): a
// file that was read becomes one that runs (model.BundleFile.Runs), a text of version control
// read aside (a view that is no file and no unread entry) becomes a file of the bundle that
// runs, and an entry that was not read becomes a program, never inert. A file it brings in is
// read for its own targets in turn. A folder entry ("x/") is pointed at by any target in it; an
// entry is pointed at by a target that names it from a folder higher up ("skills/a/x" for "x").
func MarkPointed(b *model.Bundle) {
	if b == nil {
		return
	}
	targets := map[string]bool{}
	read := map[string]bool{}
	pointed := func(entry string) bool {
		for t := range targets {
			if t == entry || strings.HasSuffix(t, "/"+entry) ||
				strings.HasSuffix(entry, "/") && (strings.HasPrefix(t, entry) || strings.Contains(t, "/"+entry)) {
				return true
			}
		}
		return false
	}
	unread := map[string]bool{}
	for _, u := range b.Unread {
		unread[u.Path] = true
	}
	added := false
	for more := true; more; {
		more = false
		for i := range b.Files {
			if f := &b.Files[i]; !read[f.Path] {
				read[f.Path] = true
				for _, t := range RunTargets(f.Path, f.Data) {
					targets[t] = true
				}
			}
		}
		if len(targets) == 0 {
			return
		}
		files := map[string]bool{}
		for i := range b.Files {
			files[b.Files[i].Path] = true
			if pointed(b.Files[i].Path) {
				b.Files[i].Runs = true
			}
		}
		for _, v := range b.Views {
			if !files[v.Path] && !unread[v.Path] && pointed(v.Path) {
				v.Runs = true
				b.Files = append(b.Files, v)
				files[v.Path] = true
				more, added = true, true
			}
		}
	}
	if added {
		sort.SliceStable(b.Files, func(i, j int) bool { return b.Files[i].Path < b.Files[j].Path })
	}
	for i := range b.Unread {
		if u := &b.Unread[i]; pointed(u.Path) {
			u.Program, u.Inert = true, false
		}
	}
}
