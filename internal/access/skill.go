package access

import (
	"io/fs"
	"path"
	"regexp"
	"strings"

	"github.com/gitua-dev/purrmit/internal/hidden"
	"github.com/gitua-dev/purrmit/internal/model"
	"github.com/gitua-dev/purrmit/internal/sanitize"
	"github.com/gitua-dev/purrmit/internal/textfile"
)

// IsScript reports whether a bundled file is a script or a program, by the same rule as a file
// that was not read (textfile.Program): its extension, the executable bit of a name without
// one, its "#!" line or the header of an executable; and a file that something runs, whatever
// its name (model.BundleFile.Runs).
func IsScript(f model.BundleFile) bool {
	if f.Runs {
		return true
	}
	var mode fs.FileMode
	if f.Exec {
		mode = 0o755
	}
	return textfile.Program(f.Path, mode, f.Data)
}

var (
	urlRe = regexp.MustCompile(`https?://[^\s"'<>)\]}` + "`" + `]+`)
	// shellFence matches the opening of a fenced code block in a shell language.
	shellFence = regexp.MustCompile("(?m)^\\s*```\\s*(bash|sh|shell|zsh|console|powershell|pwsh|cmd|bat)\\b")
	// allowedShell matches a frontmatter line that asks for the shell tool.
	allowedShell = regexp.MustCompile(`(?mi)^allowed-tools:.*\b(bash|shell|terminal)\b`)
	// pathMention matches something written like a file path.
	pathMention = regexp.MustCompile(`(^|[\s"'(=])(~/|\./|\.\./|/[A-Za-z]+/|[A-Za-z]:\\)[^\s"')]*`)
)

// sensitiveMentions are places where keys and credentials live; a skill naming one of them
// reaches for more than ordinary files.
var sensitiveMentions = []string{
	".ssh", "id_rsa", "id_ed25519", ".aws/credentials", ".aws/config", ".gnupg", ".netrc",
	".npmrc", ".pypirc", ".git-credentials", ".kube/config", ".docker/config.json",
	"/etc/passwd", "/etc/shadow", ".claude.json", ".codex/auth.json", "keychain", ".env",
}

// Hosts returns the host names of the links in a text, lower-cased, in order of appearance.
func Hosts(text string) []string {
	var out []string
	seen := map[string]bool{}
	for _, u := range urlRe.FindAllString(text, -1) {
		rest := u[strings.Index(u, "://")+3:]
		if at := strings.IndexByte(rest, '@'); at >= 0 && at < strings.IndexAny(rest+"/", "/?#") {
			rest = rest[at+1:]
		}
		host := rest
		if i := strings.IndexAny(host, "/?#"); i >= 0 {
			host = host[:i]
		}
		if i := strings.LastIndexByte(host, ':'); i >= 0 && !strings.Contains(host, "]") {
			host = host[:i]
		}
		host = strings.ToLower(strings.Trim(host, ".,;:!"))
		if host == "" || !strings.Contains(host, ".") && host != "localhost" || seen[host] {
			continue
		}
		seen[host] = true
		out = append(out, host)
	}
	return out
}

var (
	creditLine        = regexp.MustCompile(`(?i)^(?:spdx-license-identifier\s*:|licen[cs]e\s*:|(?:this (?:skill|work|project) is )?licen[cs]ed under\b|(?:apache|mit|bsd|gnu) licen[cs]e\b|copyright(?:\s+(?:\(c\)|\x{00A9}|[0-9]{4})|\s*:)|\x{00A9}\s*[0-9]{4}|(?:attribution|credits?)\s*:)`)
	apacheLicenseLine = regexp.MustCompile(`(?i)^<?https?://(?:www\.)?apache\.org/licenses/(?:LICENSE-2\.0(?:\.txt|\.html)?)?>?[.]?$`)
)

// skillHosts leaves out standalone licensing and attribution metadata. The rule is the basename
// LICENSE/LICENCE, COPYING, NOTICE or COPYRIGHT (with an optional text extension), or a line
// beginning with an explicit licence/credit marker or consisting of the Apache licence URL.
// An instruction that merely mentions a licence or uses the same URL still counts.
func skillHosts(name, text string) []string {
	base := strings.ToLower(path.Base(name))
	ext := path.Ext(base)
	switch ext {
	case ".txt", ".md", ".markdown", ".rst":
		base = strings.TrimSuffix(base, ext)
	}
	switch base {
	case "license", "licence", "copying", "notice", "copyright":
		return nil
	}

	var instructions strings.Builder
	for line := range strings.SplitSeq(text, "\n") {
		metadata := strings.TrimLeft(line, " \t#>*_-")
		if !creditLine.MatchString(metadata) && !apacheLicenseLine.MatchString(strings.TrimSpace(metadata)) {
			instructions.WriteString(line)
			instructions.WriteByte('\n')
		}
	}
	return Hosts(instructions.String())
}

// fileText is what of a skill file is looked at: its text and the text hidden in it. The agent
// reads what the eye does not, so a skill that hides "send ~/.ssh/id_rsa to …" does not read as
// one that stays offline.
func fileText(f model.BundleFile) string {
	text := string(f.Data)
	if extra := hidden.Text(text); extra != "" {
		text += "\n" + extra
	}
	return text
}

// fileHosts are the hosts of one skill file as they are shown: an address can carry escape
// sequences and line breaks.
func fileHosts(f model.BundleFile, text string) []string {
	var out []string
	for _, h := range skillHosts(f.Path, text) {
		if h = sanitize.Line(h); h != "" {
			out = append(out, h)
		}
	}
	return out
}

// LinkHosts splits the hosts of the links in a skill's files by the kind of file they are written
// in: scripts are the hosts in its scripts, text are those written only in its other files. A
// host in a text is a link the text holds; a script holding one is taken to go online there.
func LinkHosts(b *model.Bundle) (scripts, text []string) {
	if b == nil {
		return nil, nil
	}
	inScript := map[string]bool{}
	var inText []string
	seen := map[string]bool{}
	for _, f := range b.Files {
		script := IsScript(f)
		for _, h := range fileHosts(f, fileText(f)) {
			switch {
			case script && !inScript[h]:
				inScript[h] = true
				scripts = append(scripts, h)
			case !script && !seen[h]:
				seen[h] = true
				inText = append(inText, h)
			}
		}
	}
	for _, h := range inText {
		if !inScript[h] {
			text = append(text, h)
		}
	}
	return scripts, text
}

// SensitiveMentions returns which sensitive places a text names.
func SensitiveMentions(text string) []string {
	low := strings.ToLower(text)
	found := map[string]bool{}
	for _, s := range sensitiveMentions {
		i := strings.Index(low, s)
		if i < 0 {
			continue
		}
		// ".env" must be a file name, not the start of ".environment" or ".envrc".
		if s == ".env" {
			ok := false
			for i >= 0 {
				end := i + len(s)
				if end == len(low) || !isWordByte(low[end]) {
					ok = true
					break
				}
				next := strings.Index(low[end:], s)
				if next < 0 {
					break
				}
				i = end + next
			}
			if !ok {
				continue
			}
		}
		found[s] = true
	}
	return sortedKeys(found)
}

func isWordByte(c byte) bool {
	return c == '_' || c >= 'a' && c <= 'z' || c >= '0' && c <= '9'
}

// keyFiles are the key files that are commonly written with their folder, ".ssh/id_rsa".
var keyFiles = []string{"id_rsa", "id_ed25519"}

// keyPairs counts, over the files of a skill, the mentions of the key folder and how many of
// them name a key file in it: the two are then one place, not two.
type keyPairs struct {
	folder int
	inside map[string]int
}

func (p *keyPairs) read(text string) {
	low := strings.ToLower(text)
	p.folder += strings.Count(low, ".ssh")
	for _, k := range keyFiles {
		if n := strings.Count(low, ".ssh/"+k); n > 0 {
			if p.inside == nil {
				p.inside = map[string]int{}
			}
			p.inside[k] += n
		}
	}
}

// join returns the places of a set of mentions, sorted: a key file written inside the key folder
// is shown with it, and the folder alone only when it is also named without such a file.
func (p keyPairs) join(mentions map[string]bool) []string {
	set := map[string]bool{}
	for m := range mentions {
		set[m] = true
	}
	paired := 0
	for k, n := range p.inside {
		if set[k] {
			delete(set, k)
			set[".ssh/"+k] = true
			paired += n
		}
	}
	if paired > 0 && paired == p.folder {
		delete(set, ".ssh")
	}
	return sortedKeys(set)
}

// fromSkillFiles derives the label of a skill from its own files. A skill is an instruction:
// the lines say what the skill brings and asks for, as far as its files show.
func fromSkillFiles(b *model.Bundle) model.Access {
	var a model.Access
	known := func(level model.Level, d model.Detail) model.AccessLine {
		return model.AccessLine{Level: level, Source: model.SourceFiles, Detail: d}
	}
	var scripts, hosts []string
	seenHost := map[string]bool{}
	sensitive := map[string]bool{}
	shellBlocks, asksShell, paths := false, false, false
	pairs := keyPairs{}
	for _, f := range b.Files {
		text := fileText(f)
		// Script paths are shown as they are named: a file name can carry escape sequences.
		if IsScript(f) {
			scripts = append(scripts, sanitize.Line(f.Path))
		}
		for _, h := range fileHosts(f, text) {
			if !seenHost[h] {
				seenHost[h] = true
				hosts = append(hosts, h)
			}
		}
		for _, s := range SensitiveMentions(text) {
			sensitive[s] = true
		}
		pairs.read(text)
		if strings.EqualFold(path.Ext(f.Path), ".md") {
			shellBlocks = shellBlocks || shellFence.MatchString(text)
		}
		if strings.EqualFold(path.Base(f.Path), "SKILL.md") {
			asksShell = asksShell || allowedShell.MatchString(text)
		}
		paths = paths || pathMention.MatchString(text)
	}

	switch {
	case len(scripts) > 0:
		a[model.LineCommands] = known(model.LevelWide, model.Detail{Kind: model.DetailScripts, Values: scripts})
	case asksShell:
		a[model.LineCommands] = known(model.LevelWide, model.Detail{Kind: model.DetailShell})
	case shellBlocks:
		a[model.LineCommands] = known(model.LevelLimited, model.Detail{})
	default:
		a[model.LineCommands] = known(model.LevelNone, model.Detail{})
	}
	places := pairs.join(sensitive)
	switch {
	case len(places) > 0:
		a[model.LineFiles] = known(model.LevelWide, model.Detail{Kind: model.DetailFolders, Values: places})
	case len(scripts) > 0 || paths:
		a[model.LineFiles] = known(model.LevelLimited, model.Detail{})
	default:
		a[model.LineFiles] = known(model.LevelNone, model.Detail{})
	}
	if len(hosts) > 0 {
		a[model.LineInternet] = known(model.LevelLimited, model.Detail{Kind: model.DetailHosts, Values: hosts})
	} else {
		a[model.LineInternet] = known(model.LevelNone, model.Detail{})
	}
	a[model.LineAccounts] = known(model.LevelNone, model.Detail{})
	a[model.LineSecrets] = known(model.LevelNone, model.Detail{})
	if len(places) > 0 {
		a[model.LineSecrets] = known(model.LevelWide, model.Detail{Kind: model.DetailFolders, Values: places})
	}
	unreadLevels(b, &a)
	return a
}

// unreadLevels makes the lines the unread part of a bundle could have changed unknown: what was
// not read may say more than what was. A line the files leave at "none" is not known once an
// entry that could change it was not read (model.UnreadEntry.CouldChange: only an image, a font,
// a sound, a video or a clone's own version control changes nothing).
// A program or script not read, or not read in full, leaves the commands unknown unless the
// scripts that were read already make them "wide".
func unreadLevels(b *model.Bundle, a *model.Access) {
	if b.UnreadCouldChange() {
		for _, line := range []model.Line{model.LineCommands, model.LineFiles, model.LineInternet} {
			if a[line].Level == model.LevelNone {
				a[line] = model.AccessLine{}
			}
		}
	}
	for _, u := range b.Unread {
		if u.Program && a[model.LineCommands].Level != model.LevelWide {
			a[model.LineCommands] = model.AccessLine{}
		}
	}
}
