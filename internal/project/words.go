package project

import (
	"path"
	"regexp"
	"slices"
	"strings"

	"github.com/gitua-dev/purrmit/internal/formats"
	"github.com/gitua-dev/purrmit/internal/textfile"
)

// rootNames are the variables that hold the root of the project a command stands in.
const rootNames = `(CLAUDE_PROJECT_DIR|CURSOR_PROJECT_DIR|GEMINI_PROJECT_DIR|CODEX_PROJECT_DIR|workspaceFolder|workspaceRoot|localWorkspaceFolder|containerWorkspaceFolder)`

// rootRef are the ways a command line names the root of its project, up to the slash after it; the
// quotes may stand around the name alone ("$CLAUDE_PROJECT_DIR"/x).
var rootRef = func() *regexp.Regexp {
	name := `(?:\$env:` + rootNames + `|\$` + rootNames + `|\$\{(?:env:)?` + rootNames + `(?::-[^}]*)?\}|%` + rootNames + `%|\$\(\s*git\s+rev-parse\s+--show-toplevel[^)]*\))`
	return regexp.MustCompile(`(?i)"` + name + `"[/\\]|'` + name + `'[/\\]|` + name + `[/\\]`)
}()

// rootAlone is the root named without a path after it (`cd "$CLAUDE_PROJECT_DIR"`).
var rootAlone = regexp.MustCompile(`(?i)^(\$\{?|%)(env:)?` + rootNames + `(:-[^}]*)?[}%]?$`)

// rooted marks a word that was written from the root of the project.
const rooted = "\x01"

// maxNamed bounds the files taken from one command line, maxScripts the scripts of package.json
// followed from it.
const (
	maxNamed   = 64
	maxScripts = 32
	// maxWords is how much of one line is looked at.
	maxWords = 20_000
)

// named are the files of the project a command line comes to.
type named struct {
	// files were read, unread are there and were not, wanted are there and not asked for yet.
	files, unread, wanted []string
	// links are links on the way to something, not read yet: no files, so they do not count as such.
	links []string
	// missing are named as something to start and are not in the project.
	missing []string
	// lines are the scripts of package.json the line runs.
	lines []string
	// cut: the line names more than is followed.
	cut bool
}

// take adds a file to one of the lists; past the limit it only says that there is more.
func (n *named) take(list *[]string, file string) {
	switch {
	case slices.Contains(*list, file):
	case len(n.files)+len(n.unread)+len(n.wanted)+len(n.missing) >= maxNamed:
		n.cut = true
	default:
		*list = append(*list, file)
	}
}

// want asks for a file, or for a link that has to be read before it is known what it leads to.
func (t *tree) want(out *named, at string) {
	switch {
	case !t.away[strings.ToLower(at)]:
		out.take(&out.wanted, at)
	case slices.Contains(out.links, at):
	case len(out.links) >= maxNamed:
		out.cut = true
	default:
		out.links = append(out.links, at)
	}
}

// AtRoot is a command line with the names of the root of the project taken out: what is left is a
// path from the root.
func AtRoot(line string) string { return rootRef.ReplaceAllString(line, "") }

// namedBy finds the files of the project a command line names. A word is taken for a path only
// when the project has a file there; a file that is not there is reported only when the line plainly
// starts one from the root or a relative path, and nothing else in the project ends the same way.
func (t *tree) namedBy(command string, args []string) named {
	var out named
	t.collect(&out, command, args, "", map[string]bool{})
	return out
}

// collect adds what a line names when it runs in folder base; scripts are the lines of package.json
// followed so far.
func (t *tree) collect(out *named, command string, args []string, base string, scripts map[string]bool) {
	// todo are the words still to be looked at, the next one last: a word may turn out to be several.
	var words, todo []string
	for _, a := range slices.Backward(args) {
		if w := rootRef.ReplaceAllString(a, rooted); w != "" {
			todo = append(todo, w)
		}
	}
	ahead := func(list []string) {
		for _, w := range slices.Backward(list) {
			todo = append(todo, w)
		}
	}
	ahead(splitWords(command))
	lost := false
	for len(todo) > 0 {
		w := todo[len(todo)-1]
		todo = todo[:len(todo)-1]
		if strings.ContainsAny(w, separators) && !t.there(w, base) {
			// No path of the project: an option with its value, or a line for a shell.
			if key, value, ok := strings.Cut(w, "="); ok && t.there(value, base) {
				ahead([]string{key, value})
				continue
			}
			if inner := splitWords(strings.TrimSpace(w)); len(inner) != 1 || inner[0] != w {
				ahead(inner)
				continue
			}
		}
		if len(words) >= maxWords {
			out.cut = true
			return
		}
		i := len(words)
		words = append(words, w)
		prev := ""
		if i > 0 {
			prev = words[i-1]
		}
		if prev == "cd" || prev == "pushd" {
			if rootAlone.MatchString(w) {
				base, lost = "", false
				continue
			}
			if dir, ok := t.fromRoot(w, base); ok {
				real, s := t.at(dir)
				switch {
				case s == folder || dir == "":
					base, lost = dir, false
					continue
				case s == listed:
					// A link: where it leads is known in the next round.
					t.want(out, real)
				case s == unread:
					out.take(&out.unread, real)
				}
			}
			lost = true
			continue
		}
		if lines, dir := t.packageScripts(out, words, i, base); len(lines) > 0 {
			for _, line := range lines {
				if scripts[dir+"\x00"+line] {
					continue
				}
				if len(scripts) >= maxScripts {
					out.cut = true
					continue
				}
				scripts[dir+"\x00"+line] = true
				out.lines = append(out.lines, line)
				t.collect(out, line, nil, dir, scripts)
			}
			continue
		}
		if prev == "-m" {
			t.module(out, w, base)
			continue
		}
		p, ok := t.fromRoot(w, base)
		if !ok || p == "" {
			continue
		}
		real, s := t.at(p)
		starts := textfile.Program(p, 0, nil)
		switch s {
		case read:
			out.take(&out.files, real)
		case listed:
			t.want(out, real)
		case unread:
			// A database or a picture a command works on is no program it starts.
			if starts || path.Ext(p) == "" || startsAFile(prev) {
				out.take(&out.unread, real)
			}
		case absent:
			plain := strings.HasPrefix(w, "./") || strings.HasPrefix(w, rooted) || strings.HasPrefix(w, `.\`) || startsAFile(prev)
			if starts && plain && !lost && openable(p) && !t.endsWith(p) && prev != ">" && prev != ">>" {
				out.take(&out.missing, p)
			}
		}
	}
}

// there reports a word that is the path of something in the project.
func (t *tree) there(w, base string) bool {
	p, ok := t.fromRoot(w, base)
	if !ok || p == "" {
		return false
	}
	_, s := t.at(p)
	return s != absent && s != unknown
}

// fromRoot is a word as a path of the project, seen from folder base.
func (t *tree) fromRoot(w, base string) (string, bool) {
	if rest, ok := strings.CutPrefix(w, rooted); ok {
		w, base = rest, ""
	}
	if w == "" || strings.HasPrefix(w, "-") || strings.ContainsAny(w, "$*?[]%\x01") || strings.Contains(w, "://") || len(w) > 1024 {
		return "", false
	}
	return inside(base, w)
}

// interpreters start the file that follows them.
var interpreters = map[string]bool{
	"node": true, "bun": true, "deno": true, "tsx": true, "ts-node": true, "python": true, "python3": true, "py": true,
	"ruby": true, "perl": true, "php": true, "sh": true, "bash": true, "zsh": true, "dash": true, "fish": true,
	"pwsh": true, "powershell": true, "source": true, ".": true, "exec": true, "run": true,
}

func startsAFile(word string) bool {
	return interpreters[strings.TrimSuffix(strings.ToLower(path.Base(strings.ReplaceAll(word, `\`, "/"))), ".exe")]
}

// module takes the files `python -m a.b` may start.
func (t *tree) module(out *named, name, base string) {
	rel := strings.ReplaceAll(name, ".", "/")
	p, ok := t.fromRoot(rel, base)
	if !ok || p == "" {
		return
	}
	for _, dir := range []string{"", "src"} {
		for _, end := range []string{".py", "/__main__.py", "/__init__.py"} {
			real, s := t.at(join(dir, p) + end)
			switch s {
			case read:
				out.take(&out.files, real)
			case listed:
				t.want(out, real)
			case unread:
				out.take(&out.unread, real)
			}
		}
	}
}

// packageManagers run the scripts of a package.json by name.
var packageManagers = map[string]bool{"npm": true, "pnpm": true, "yarn": true, "bun": true}

// otherFolder are the options of a package manager that name the folder it works in.
var otherFolder = map[string]bool{"--prefix": true, "-C": true, "--dir": true, "--cwd": true}

// installs are the commands of a package manager that run the scripts of an install.
var installs = map[string]bool{"install": true, "i": true, "ci": true, "add": true}

// packageScripts are the lines package.json gives for the script the words at i ask a package
// manager to run (`npm run lint`, `pnpm -C web lint`), with those that run before and after it, and
// the folder they run in. None when the words ask for no script. A package.json that is there and
// not read is added to out.
func (t *tree) packageScripts(out *named, words []string, i int, base string) (lines []string, dir string) {
	if strings.HasPrefix(words[i], "-") || words[i] == "run" || words[i] == "run-script" {
		return nil, base
	}
	dir = base
	j := i - 1
	for ; j >= 0; j-- {
		switch {
		case j > 0 && otherFolder[words[j-1]]:
			to, ok := t.fromRoot(words[j], base)
			if !ok {
				return nil, base
			}
			dir = to
			j--
		case strings.HasPrefix(words[j], "-") && !otherFolder[words[j]], words[j] == "run", words[j] == "run-script":
		default:
			name := strings.ToLower(path.Base(strings.ReplaceAll(words[j], `\`, "/")))
			if !packageManagers[strings.TrimSuffix(strings.TrimSuffix(name, ".cmd"), ".exe")] {
				return nil, base
			}
			return t.scriptLines(out, words[i], dir), dir
		}
	}
	return nil, base
}

func (t *tree) scriptLines(out *named, name, dir string) (lines []string) {
	real, s := t.at(join(dir, "package.json"))
	switch s {
	case read:
	case listed:
		t.want(out, real)
		return nil
	case unread:
		out.take(&out.unread, real)
		return nil
	default:
		return nil
	}
	doc, err := formats.Parse(t.files[real].Data, formats.JSON)
	if err != nil {
		out.take(&out.unread, real)
		return nil
	}
	names := []string{"pre" + name, name, "post" + name}
	if installs[name] {
		names = []string{"preinstall", "install", "postinstall", "prepare"}
	}
	for _, n := range names {
		if line, _ := doc.Root.Get("scripts").Get(n).Str(); strings.TrimSpace(line) != "" {
			lines = append(lines, line)
		}
	}
	return lines
}

// separators end a word of a command line, quotes aside.
const separators = " \t\r\n;|&()<>,=`\"'"

// splitWords cuts a command line at blanks and at the signs of a shell; what stands in quotes stays
// one word. It is no parser of the shell: it only has to give back the paths written in the line. A
// redirection stays a word.
func splitWords(line string) []string {
	line = rootRef.ReplaceAllString(line, rooted)
	var out []string
	var b strings.Builder
	flush := func() {
		if b.Len() > 0 {
			out = append(out, b.String())
		}
		b.Reset()
	}
	for i := 0; i < len(line); i++ {
		c := line[i]
		switch {
		case c == '"' || c == '\'':
			// A quote that never ends is a sign like any other.
			if n := closing(line[i+1:], c); n >= 0 {
				part := line[i+1 : i+1+n]
				if c == '"' {
					part = strings.ReplaceAll(part, `\"`, `"`)
				}
				b.WriteString(part)
				i += n + 1
			} else {
				flush()
			}
		case c == '\\' && i+1 < len(line) && line[i+1] == ' ':
			b.WriteByte(' ')
			i++
		case c == '>':
			flush()
			out = append(out, ">")
		case strings.IndexByte(separators, c) >= 0:
			flush()
		default:
			b.WriteByte(c)
		}
	}
	flush()
	return out
}

// closing is where a quoted part ends, -1 when it does not. A quote after a backslash belongs to it.
func closing(s string, quote byte) int {
	for i := 0; i < len(s); i++ {
		switch {
		case s[i] == '\\' && quote == '"' && i+1 < len(s) && s[i+1] == '"':
			i++
		case s[i] == quote:
			return i
		}
	}
	return -1
}

func add(list []string, s string) []string {
	for _, have := range list {
		if have == s {
			return list
		}
	}
	return append(list, s)
}
