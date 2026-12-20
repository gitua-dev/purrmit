package textfile

import (
	"regexp"
	"strings"
)

// GitKind says what a file inside a folder of version control is, by its path from that folder.
// A folder of version control is read, not skipped: what git keeps there is told by its layout,
// and anything else is a file purrmit does not read.
type GitKind uint8

const (
	// GitOther is anything git does not keep there itself: not read, a file not read.
	GitOther GitKind = iota
	// GitText is one of git's own text files (HEAD, config, description, refs, logs, the files
	// git writes in info/, hooks and their samples, packed-refs, shallow and the like): read
	// when its text has the shape git writes there (GitTextValid), and checked as any text.
	GitText
	// GitData is one of git's own data files (the index, loose and packed objects and their
	// indexes, commit graphs): accepted only when a parse of its whole layout does
	// (GitDataValid), not read as text.
	GitData
)

// gitTextNames are the text files git keeps at the top of its folder (or of a worktree's).
var gitTextNames = map[string]bool{
	"HEAD": true, "config": true, "description": true, "packed-refs": true, "shallow": true,
	"FETCH_HEAD": true, "ORIG_HEAD": true, "MERGE_HEAD": true, "MERGE_MSG": true, "MERGE_MODE": true,
	"CHERRY_PICK_HEAD": true, "REVERT_HEAD": true, "REBASE_HEAD": true, "AUTO_MERGE": true,
	"BISECT_LOG": true, "BISECT_START": true, "BISECT_TERMS": true, "BISECT_NAMES": true, "BISECT_EXPECTED_REV": true,
	"COMMIT_EDITMSG": true, "SQUASH_MSG": true, "TAG_EDITMSG": true, "gitk.cache": true,
	"commondir": true, "gitdir": true, "locked": true,
	"objects/info/packs": true, "objects/info/alternates": true, "objects/info/http-alternates": true,
	"objects/info/commit-graphs/commit-graph-chain": true,
	"info/exclude": true, "info/attributes": true, "info/sparse-checkout": true, "info/refs": true, "info/grafts": true,
}

// gitTextFolders hold only text files of git's own. A file in hooks/ is a hook git runs, or one
// of the samples git writes there (gitSamples).
var gitTextFolders = []string{"hooks/", "refs/", "logs/", "branches/", "remotes/", "rebase-merge/", "rebase-apply/"}

// gitSamples are the sample hooks git writes into a new repository; git never runs them.
var gitSamples = map[string]bool{
	"applypatch-msg": true, "commit-msg": true, "fsmonitor-watchman": true, "post-update": true, "pre-applypatch": true,
	"pre-commit": true, "pre-merge-commit": true, "pre-push": true, "pre-rebase": true, "pre-receive": true,
	"prepare-commit-msg": true, "push-to-checkout": true, "sendemail-validate": true, "update": true,
}

// gitData are the data files of git: the layout of the path, and the parse that accepts such a
// file (nil: no parse, so the file is not read).
var gitData = []struct {
	path  *regexp.Regexp
	valid func([]byte) bool
}{
	{regexp.MustCompile(`^(index|sharedindex\.[0-9a-f]{40,64})$`), validIndex},
	{regexp.MustCompile(`^objects/pack/pack-[0-9a-f]{40,64}\.pack$`), validPack},
	{regexp.MustCompile(`^objects/pack/pack-[0-9a-f]{40,64}\.idx$`), validIdx},
	{regexp.MustCompile(`^objects/pack/pack-[0-9a-f]{40,64}\.rev$`), func(d []byte) bool { return validTable(d, "RIDX") }},
	{regexp.MustCompile(`^objects/pack/pack-[0-9a-f]{40,64}\.mtimes$`), func(d []byte) bool { return validTable(d, "MTME") }},
	// Bitmaps (written for a bare repository or on request) are not parsed.
	{regexp.MustCompile(`^objects/pack/pack-[0-9a-f]{40,64}\.bitmap$`), nil},
	{regexp.MustCompile(`^objects/pack/multi-pack-index$`), func(d []byte) bool { return validChunked(d, "MIDX") }},
	{regexp.MustCompile(`^objects/info/commit-graph$`), func(d []byte) bool { return validChunked(d, "CGPH") }},
	{regexp.MustCompile(`^objects/info/commit-graphs/graph-[0-9a-f]{40,64}\.graph$`), func(d []byte) bool { return validChunked(d, "CGPH") }},
	{regexp.MustCompile(`^objects/[0-9a-f]{2}/[0-9a-f]{38}([0-9a-f]{24})?$`), validLoose},
}

// packMarks are the empty or text files git puts next to a pack.
var packMarks = regexp.MustCompile(`^objects/pack/pack-[0-9a-f]{40,64}\.(keep|promisor)$`)

// gitOwnPath strips the folders under which git keeps the folder of a submodule or of a
// worktree ("modules/<name>/", "worktrees/<name>/"), so their files are told by the same layout.
func gitOwnPath(rel string) string {
	for {
		rest, ok := strings.CutPrefix(rel, "modules/")
		if !ok {
			rest, ok = strings.CutPrefix(rel, "worktrees/")
		}
		i := strings.IndexByte(rest, '/')
		if !ok || i <= 0 {
			return rel
		}
		rel = rest[i+1:]
	}
}

// GitFile says what a file inside a folder of version control is (rel is its path from that
// folder, forward slashes).
func GitFile(rel string) GitKind {
	rel = gitOwnPath(rel)
	switch {
	case gitTextNames[rel], packMarks.MatchString(rel):
		return GitText
	}
	if hook, ok := strings.CutPrefix(rel, "hooks/"); ok {
		if sample, ok := strings.CutSuffix(hook, ".sample"); ok && !gitSamples[sample] {
			return GitOther
		}
	}
	for _, f := range gitTextFolders {
		if strings.HasPrefix(rel, f) {
			return GitText
		}
	}
	for _, d := range gitData {
		if d.path.MatchString(rel) {
			return GitData
		}
	}
	return GitOther
}

// GitDataValid reports a data file of git (kind GitData) that a parse of its whole layout accepts
// (data is all of the file): the index, a pack, its index, reverse index and modification
// times, a commit graph, a multi-pack index, a loose object. Anything else under such a name is
// not git's, and is not read.
func GitDataValid(rel string, data []byte) bool {
	rel = gitOwnPath(rel)
	for _, d := range gitData {
		if d.path.MatchString(rel) {
			return d.valid != nil && d.valid(data)
		}
	}
	return false
}

// gitLineShapes give, for git's text files that hold only lines of a fixed shape, the shape of
// every line: names and hashes of commits, never free text. A file whose path is not here holds
// free text (a description, a message, patterns, a sample hook).
var gitLineShapes = []struct {
	path *regexp.Regexp
	line *regexp.Regexp
}{
	{regexp.MustCompile(`^(HEAD|ORIG_HEAD|MERGE_HEAD|CHERRY_PICK_HEAD|REVERT_HEAD|REBASE_HEAD|AUTO_MERGE|BISECT_EXPECTED_REV|refs/.+)$`),
		regexp.MustCompile(`^(?:ref: refs/[A-Za-z0-9._/-]+|[0-9a-f]{40}|[0-9a-f]{64})$`)},
	{regexp.MustCompile(`^(shallow|objects/info/commit-graphs/commit-graph-chain)$`), regexp.MustCompile(`^(?:[0-9a-f]{40}|[0-9a-f]{64})$`)},
	{regexp.MustCompile(`^packed-refs$`), regexp.MustCompile(`^(?:# pack-refs with:[ A-Za-z-]*|[0-9a-f]{40,64} refs/[A-Za-z0-9._/-]+|\^[0-9a-f]{40,64})$`)},
	{regexp.MustCompile(`^objects/info/packs$`), regexp.MustCompile(`^(?:P pack-[0-9a-f]{40,64}\.pack)?$`)},
	// A line of a reflog: old and new hash, who, when, and a message with no shell operator.
	{regexp.MustCompile(`^logs/.+$`), regexp.MustCompile("^[0-9a-f]{40,64} [0-9a-f]{40,64} [^\t;&|`$]* [0-9]+ [+-][0-9]{4}\t[^;&|`$]*$")},
}

// GitTextValid reports a text file of git (kind GitText) whose text has the shape git writes
// there: for a file of names and hashes (a ref, the reflog, packed-refs, shallow), every line of
// that shape. Anything else under such a name is not git's.
func GitTextValid(rel string, text []byte) bool {
	rel = gitOwnPath(rel)
	for _, s := range gitLineShapes {
		if !s.path.MatchString(rel) {
			continue
		}
		for _, line := range strings.Split(strings.TrimSuffix(string(text), "\n"), "\n") {
			if line != "" && !s.line.MatchString(line) {
				return false
			}
		}
		return true
	}
	return true
}

// GitHook reports a hook git runs on its own (rel is the path from the folder of version
// control): a file directly in hooks/, whatever its mode (git on Windows has no executable bit
// to go by), except git's own samples, which git never runs.
func GitHook(rel string) bool {
	hook, ok := strings.CutPrefix(gitOwnPath(rel), "hooks/")
	return ok && hook != "" && !strings.Contains(hook, "/") && !strings.HasSuffix(hook, ".sample")
}

// GitConfigFile reports the config of a repository (rel is the path from the folder of version
// control).
func GitConfigFile(rel string) bool { return gitOwnPath(rel) == "config" }

// GitConfig is what the config of a repository makes git run.
type GitConfig struct {
	// CloneOnly is true when the file holds only settings a clone writes (cloneSetting), each
	// with a value of the shape git writes: such a config is data. Any other setting, an
	// include, a line that is no setting, or a remote with another kind of address makes git
	// do more than fetch, and the file is a script that runs.
	CloneOnly bool
	// Values are the values of all its settings, as git reads them.
	Values []string
	// Commands are the command lines git runs by its own settings: core.fsmonitor, core.sshCommand,
	// an alias that starts with "!", a filter, a diff or a merge driver, an editor or a pager,
	// and the like.
	Commands []string
	// Paths are the paths it takes more settings or programs from: core.hooksPath (a folder of
	// hooks, given with a trailing "/") and include.path.
	Paths []string
}

// GitConfigCommands returns the command lines git runs by the settings of the file at rel (a
// path inside a bundle), or nil when the file is not the config of a repository there.
func GitConfigCommands(rel string, text []byte) []string {
	repo, ok := gitRepoRoot(rel)
	if !ok || !GitConfigFile(rel[len(repo):]) {
		return nil
	}
	return ReadGitConfig(text).Commands
}

// Runs reports a config that makes git run something beyond itself.
func (c GitConfig) Runs() bool { return len(c.Commands) > 0 || len(c.Paths) > 0 }

// gitCommandKeys are the settings (section, then key; "*" for any subsection) whose value git
// runs as a command line. So is every setting of the pager section (pager.<command>), an alias
// that starts with "!", and a credential helper given as a command or a path.
var gitCommandKeys = map[string]bool{
	"core.fsmonitor": true, "core.sshcommand": true, "core.pager": true, "core.editor": true,
	"core.askpass": true, "core.gitproxy": true, "sequence.editor": true, "gpg.program": true,
	"gpg.*.program": true, "diff.external": true, "diff.*.textconv": true, "diff.*.command": true,
	"merge.*.driver": true, "filter.*.clean": true, "filter.*.smudge": true, "filter.*.process": true,
	"remote.*.uploadpack": true, "remote.*.receivepack": true, "uploadpack.packobjectshook": true,
	"interactive.difffilter": true, "difftool.*.cmd": true, "mergetool.*.cmd": true,
	"browser.*.cmd": true, "man.*.cmd": true,
}

// gitBoolean are the values of a setting that turn a feature on or off rather than name a
// command (core.fsmonitor = true is git's own daemon; pager.log = false).
var gitBoolean = map[string]bool{"": true, "true": true, "false": true, "yes": true, "no": true, "on": true, "off": true, "1": true, "0": true}

// ReadGitConfig reads the settings of a repository's config file that make git run something.
func ReadGitConfig(text []byte) GitConfig {
	c := GitConfig{CloneOnly: true}
	section := ""
	lines := strings.Split(strings.ReplaceAll(string(text), "\\\n", ""), "\n")
	for _, line := range lines {
		line = strings.TrimSpace(strings.TrimSuffix(line, "\r"))
		if strings.HasPrefix(line, "[") {
			end := strings.IndexByte(line, ']')
			if end < 0 {
				section = ""
				c.CloneOnly = false
				continue
			}
			section = gitSection(line[1:end])
			line = strings.TrimSpace(line[end+1:])
		}
		if line == "" || line[0] == '#' || line[0] == ';' {
			continue
		}
		key, value, _ := strings.Cut(line, "=")
		key = strings.ToLower(strings.TrimSpace(key))
		value = gitValue(value)
		c.Values = append(c.Values, value)
		if c.CloneOnly && !cloneSetting(section, key, value) {
			c.CloneOnly = false
		}
		sub, name := section, key
		generic := sub
		if i := strings.IndexByte(sub, '.'); i >= 0 {
			generic = sub[:i] + ".*"
		}
		switch {
		case sub == "core" && name == "hookspath", sub == "include" && name == "path", strings.HasPrefix(sub, "includeif.") && name == "path":
			if value != "" {
				if name == "hookspath" {
					value = strings.TrimSuffix(value, "/") + "/"
				}
				c.Paths = append(c.Paths, value)
			}
		case sub == "alias" || strings.HasPrefix(sub, "alias."):
			if cmd, ok := strings.CutPrefix(value, "!"); ok {
				c.Commands = append(c.Commands, cmd)
			}
		case strings.HasPrefix(generic, "credential") && name == "helper":
			// A bare name is a helper git ships or installs (git-credential-<name>).
			if cmd, ok := strings.CutPrefix(value, "!"); ok {
				c.Commands = append(c.Commands, cmd)
			} else if strings.ContainsAny(value, "/\\ ") {
				c.Commands = append(c.Commands, value)
			}
		case gitCommandKeys[sub+"."+name] || gitCommandKeys[generic+"."+name] || sub == "pager" && name != "":
			if !gitBoolean[strings.ToLower(value)] {
				c.Commands = append(c.Commands, value)
			}
		}
	}
	return c
}

// cloneValues are the settings a clone writes (section, then key; "*" for any subsection), each
// with the shape of the value git writes there.
var cloneValues = map[string]*regexp.Regexp{
	"core.repositoryformatversion": gitNumber, "core.filemode": gitFlag, "core.bare": gitFlag,
	"core.logallrefupdates": gitFlag, "core.ignorecase": gitFlag, "core.precomposeunicode": gitFlag,
	"core.symlinks":   gitFlag,
	"remote.*.url":    regexp.MustCompile(`^(?:(?:https|ssh|git)://(?:[^\s/@-][^\s/@]*@)?[A-Za-z0-9\[][^\s]*|(?:[A-Za-z0-9._-]+@)?[A-Za-z0-9][A-Za-z0-9.-]+:(?:/?[A-Za-z0-9._~+@-][A-Za-z0-9._~/+@-]*)?)$`),
	"remote.*.fetch":  regexp.MustCompile(`^\+?[A-Za-z0-9._/*-]+:[A-Za-z0-9._/*-]+$`),
	"branch.*.remote": regexp.MustCompile(`^[A-Za-z0-9._-]+$`), "branch.*.merge": regexp.MustCompile(`^refs/[A-Za-z0-9._/-]+$`),
	"user.name": gitLine, "user.email": gitLine,
}

var (
	gitNumber = regexp.MustCompile(`^[0-9]{1,3}$`)
	gitFlag   = regexp.MustCompile(`(?i)^(?:|true|false|yes|no|on|off|0|1)$`)
	gitLine   = regexp.MustCompile(`^[^\n]*$`)
)

// cloneSetting reports a setting (section as gitSection gives it, key in lower case) that a
// clone writes, with a value of the shape git writes there.
func cloneSetting(section, key, value string) bool {
	if !gitKey.MatchString(key) {
		return false
	}
	generic := section
	if i := strings.IndexByte(section, '.'); i >= 0 {
		generic = section[:i] + ".*"
	} else if section == "remote" || section == "branch" {
		return false
	}
	shape := cloneValues[generic+"."+key]
	return shape != nil && shape.MatchString(value)
}

// gitKey is the name of a setting.
var gitKey = regexp.MustCompile(`^[a-z][a-z0-9-]*$`)

// gitSection turns the header of a section ("core", `filter "lfs"`, "branch.main") into
// "section" or "section.subsection", the section in lower case.
func gitSection(h string) string {
	h = strings.TrimSpace(h)
	if name, sub, ok := strings.Cut(h, "\""); ok {
		return strings.ToLower(strings.TrimSpace(name)) + "." + strings.TrimSuffix(strings.TrimSpace(sub), "\"")
	}
	name, sub, ok := strings.Cut(h, ".")
	if ok {
		return strings.ToLower(name) + "." + sub
	}
	return strings.ToLower(h)
}

// gitValue is the value of a setting: comments after it cut off, double quotes removed (with
// their backslash escapes), the spaces around it trimmed.
func gitValue(v string) string {
	var sb strings.Builder
	quoted := false
	for i := 0; i < len(v); i++ {
		c := v[i]
		switch {
		case c == '\\' && i+1 < len(v):
			i++
			switch v[i] {
			case 'n':
				sb.WriteByte('\n')
			case 't':
				sb.WriteByte('\t')
			default:
				sb.WriteByte(v[i])
			}
		case c == '"':
			quoted = !quoted
		case !quoted && (c == '#' || c == ';'):
			return strings.TrimSpace(sb.String())
		default:
			sb.WriteByte(c)
		}
	}
	return strings.TrimSpace(sb.String())
}
