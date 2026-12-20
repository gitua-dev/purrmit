package fetch

import (
	"errors"
	"net/url"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/gitua-dev/purrmit/internal/sanitize"
)

// Kind identifies the pasted input. The check determines what a GitHub link contains
// (a skill, server or plugin) later, from its files.
type Kind int

const (
	// KindUnknown is the zero value; ParseLink never returns it without an error.
	KindUnknown Kind = iota
	// KindGitHub: a repository, or a folder or file inside one (Ref and Path may be set).
	KindGitHub
	// KindNPM: an npm package page (Name, optional Version).
	KindNPM
	// KindPyPI: a PyPI project page (Name, optional Version).
	KindPyPI
	// KindLocal: a folder or file on this computer (Text is the path as typed).
	KindLocal
	// KindMCPB: a path ending in .mcpb (Text is the path as typed).
	KindMCPB
	// KindCommand: a command line such as `npx -y @acme/notes-sync ~/Notes` (Text).
	KindCommand
	// KindJSON: a JSON fragment of a client's settings (Text).
	KindJSON
)

// Link is a classified text. Only the fields of its Kind are set.
type Link struct {
	Kind Kind

	// Owner and Repo name a GitHub repository (no ".git").
	Owner, Repo string
	// Ref is the branch, tag or commit of a /tree/ or /blob/ link: the first segment after it.
	// A branch name with slashes cannot be told from the folder that follows, so RefPath keeps
	// everything after /tree/ or /blob/ unsplit for a caller that can ask GitHub.
	Ref string
	// Path is the folder inside the repository (forward slashes, no leading or trailing slash).
	// A /blob/ link to a SKILL.md names its folder here; a blob link to any other file names the
	// file and sets PathIsFile.
	Path       string
	PathIsFile bool
	RefPath    string

	// Name and Version of an npm or PyPI package (Name of a scoped npm package is "@scope/name").
	Name    string
	Version string

	// Text is the trimmed text the user pasted, for the kinds that are not addresses.
	Text string

	// Via says that a GitHub link came from a skills.sh page or an `npx skills add` command
	// and is ViaNone for a direct GitHub link.
	Via Via
	// Skill is the name of the skill a skills.sh page or a `--skill` option names: the skill is
	// looked for by name in the repository, as the skills CLI does. "" for the whole repository.
	Skill string
}

// Via is where a GitHub link was read from.
type Via uint8

// Sources of a GitHub link.
const (
	ViaNone Via = iota
	// ViaSkillsSh: skills.sh/<owner>/<repo>[/<skill>].
	ViaSkillsSh
	// ViaNPXSkills: `npx skills add <source> [--skill <name>]`.
	ViaNPXSkills
)

// Repository returns "owner/repo" of a GitHub link.
func (l Link) Repository() string { return l.Owner + "/" + l.Repo }

// validForArchive checks the parts of a GitHub link that become a request path or a folder
// filter with the validators ParseLink uses, so a Link built by hand cannot carry "." or ".."
// segments or control characters to the network.
func (l Link) validForArchive() error {
	if !reGitHubOwner.MatchString(l.Owner) || !reGitHubRepo.MatchString(l.Repo) || l.Repo == "." || l.Repo == ".." {
		return ErrNotALink
	}
	if l.Ref != "" && !validRef(l.Ref) {
		return ErrNotALink
	}
	if _, err := cleanSubPath(l.Path); err != nil {
		return err
	}
	return nil
}

// RefSplit is one way to read the text after /tree/ or /blob/ of a GitHub link: where the ref
// ends and the folder begins.
type RefSplit struct {
	Ref  string
	Path string
}

// maxRefCandidates bounds how many splits RefCandidates offers.
const maxRefCandidates = 4

// RefCandidates lists the possible (Ref, Path) splits of RefPath, the shortest ref first, at
// most four. A branch name may hold slashes ("feature/x") and then cannot be told from the
// folder that follows it without asking GitHub: the caller tries the splits in order and goes on
// to the next one on ErrNotFound. The first split is the one ParseLink made. No network is used.
// A link without a ref gives none (the default branch is meant).
func (l Link) RefCandidates() []RefSplit {
	if l.Kind != KindGitHub || l.RefPath == "" {
		return nil
	}
	segs := strings.Split(l.RefPath, "/")
	// A blob link to a SKILL.md names the folder that holds it: the file name is not part of Path.
	dropLast := len(segs) > 1 && l.Path != strings.Join(segs[1:], "/")
	limit := len(segs)
	if dropLast {
		limit--
	}
	var out []RefSplit
	for i := 1; i <= limit && len(out) < maxRefCandidates; i++ {
		ref := strings.Join(segs[:i], "/")
		if !validRef(ref) {
			continue
		}
		rest := segs[i:]
		if dropLast {
			rest = rest[:len(rest)-1]
		}
		out = append(out, RefSplit{Ref: ref, Path: strings.Join(rest, "/")})
	}
	return out
}

const (
	// maxLinkText bounds anything ParseLink looks at; a JSON fragment may be long, an address
	// may not.
	maxLinkText    = 64 << 10
	maxAddressText = 2048
)

// commandLaunchers are the first words that make a text with spaces a command line.
var commandLaunchers = map[string]bool{
	"npx": true, "npm": true, "pnpm": true, "yarn": true, "bunx": true, "bun": true,
	"uvx": true, "uv": true, "pipx": true, "pip": true, "python": true, "python3": true,
	"py": true, "node": true, "deno": true, "docker": true, "podman": true, "dotnet": true,
	"java": true, "go": true, "cargo": true, "claude": true, "codex": true, "gemini": true,
	"code": true, "cursor": true, "env": true, "sh": true, "bash": true, "zsh": true,
	"cmd": true, "powershell": true, "pwsh": true,
}

var (
	reGitHubOwner = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9-]{0,38}$`)
	reGitHubRepo  = regexp.MustCompile(`^[A-Za-z0-9._-]{1,100}$`)
	reGitRef      = regexp.MustCompile(`^[A-Za-z0-9._+@/-]{1,200}$`)
	reNPMPart     = regexp.MustCompile(`^[A-Za-z0-9~-][A-Za-z0-9._~-]*$`)
	rePyPIName    = regexp.MustCompile(`^[A-Za-z0-9]([A-Za-z0-9._-]*[A-Za-z0-9])?$`)
	reVersion     = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._+!-]{0,63}$`)
	reHostChars   = regexp.MustCompile(`^[A-Za-z0-9.-]+$`)
	reSCPLike     = regexp.MustCompile(`^git@github\.com:([^/\s]+)/([^/\s]+?)(?:\.git)?/?$`)
	reDrivePath   = regexp.MustCompile(`^[A-Za-z]:[\\/]`)
)

// ParseLink classifies what the user pasted. It makes no network request and touches no file.
//
// A GitHub repository (github.com/o/r with or without scheme, "www.", ".git" or a trailing
// slash; git@github.com:o/r.git), a folder or file inside one (/tree/<ref>/<path>,
// /blob/<ref>/<path>), an npm package page, a PyPI project page, a local path (absolute,
// "~/...", "./...", a Windows drive or UNC path), a path ending in .mcpb, a command line and a
// JSON fragment are told apart. A web address on any other site gives ErrUnsupportedSite;
// empty, hostile or unparsable text gives ErrNotALink.
//
// Names are validated against the registries' own rules before they can reach a request path.
// Any "." or ".." segment, percent-encoded slash, control character or userinfo makes the
// whole text a non-link.
func ParseLink(text string) (Link, error) {
	t := strings.TrimSpace(text)
	if t == "" || len(t) > maxLinkText || !utf8.ValidString(t) || strings.ContainsRune(t, 0) {
		return Link{}, ErrNotALink
	}
	t = stripQuotes(t)

	if strings.HasPrefix(t, "{") || (strings.HasPrefix(t, `"`) && strings.Contains(t, "{")) {
		return Link{Kind: KindJSON, Text: t}, nil
	}
	if strings.ContainsAny(t, "\r\n") {
		return Link{}, ErrNotALink
	}
	if hasUnsafeRune(t) {
		return Link{}, ErrNotALink
	}
	if isLocalPath(t) {
		if hasMCPBSuffix(t) {
			return Link{Kind: KindMCPB, Text: t}, nil
		}
		return Link{Kind: KindLocal, Text: t}, nil
	}
	if l, ok, err := parseSkillsCommand(t); ok {
		return l, err
	}
	if first, _, hasSpace := strings.Cut(t, " "); hasSpace && commandLaunchers[strings.ToLower(first)] {
		return Link{Kind: KindCommand, Text: t}, nil
	}
	if strings.ContainsAny(t, " \t") {
		return Link{}, ErrNotALink
	}
	if len(t) > maxAddressText {
		return Link{}, ErrNotALink
	}
	if m := reSCPLike.FindStringSubmatch(t); m != nil {
		return githubRepoLink(m[1], m[2])
	}
	if !strings.Contains(t, "/") && hasMCPBSuffix(t) {
		return Link{Kind: KindMCPB, Text: t}, nil
	}
	return parseAddress(t)
}

func hasMCPBSuffix(t string) bool { return strings.HasSuffix(strings.ToLower(t), ".mcpb") }

// stripQuotes removes one pair of matching quotes around the whole text (Windows "Copy as path"
// puts them there).
func stripQuotes(t string) string {
	if len(t) >= 2 && (t[0] == '"' || t[0] == '\'') && t[len(t)-1] == t[0] && !strings.ContainsRune(t[1:len(t)-1], rune(t[0])) {
		return strings.TrimSpace(t[1 : len(t)-1])
	}
	return t
}

// hasUnsafeRune reports a control character or a hidden or direction-changing character.
func hasUnsafeRune(t string) bool {
	for _, r := range t {
		if r == '\t' {
			continue
		}
		if unicode.IsControl(r) || sanitize.Hidden(r) {
			return true
		}
	}
	return false
}

// isLocalPath recognises the path forms of the three systems.
func isLocalPath(t string) bool {
	switch {
	case strings.HasPrefix(t, "/"), strings.HasPrefix(t, `\\`):
		return true
	case t == "~", strings.HasPrefix(t, "~/"), strings.HasPrefix(t, `~\`):
		return true
	case t == ".", t == "..", strings.HasPrefix(t, "./"), strings.HasPrefix(t, "../"),
		strings.HasPrefix(t, `.\`), strings.HasPrefix(t, `..\`):
		return true
	case reDrivePath.MatchString(t):
		return true
	}
	return false
}

// parseAddress handles http(s) URLs and the same without a scheme ("github.com/o/r").
func parseAddress(t string) (Link, error) {
	raw := t
	if i := strings.Index(t, "://"); i >= 0 {
		switch strings.ToLower(t[:i]) {
		case "http", "https":
		default:
			// Some other scheme: a site we do not look at, if it has a host at all.
			u, err := url.Parse(t)
			if err != nil || u.Host == "" {
				return Link{}, ErrNotALink
			}
			return Link{}, &UnsupportedSiteError{Host: safeHost(u.Hostname())}
		}
	} else {
		// No scheme: only "host.tld/path" counts as an address.
		host, _, hasPath := strings.Cut(t, "/")
		if !hasPath || !strings.Contains(host, ".") || !reHostChars.MatchString(host) {
			return Link{}, ErrNotALink
		}
		raw = "https://" + t
	}
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" {
		return Link{}, ErrNotALink
	}
	if u.User != nil || u.Port() != "" || strings.ContainsAny(u.Host, `\ `) {
		return Link{}, ErrNotALink
	}
	host := strings.ToLower(strings.TrimSuffix(u.Hostname(), "."))
	host = strings.TrimPrefix(host, "www.")
	if host == "" || !reHostChars.MatchString(host) {
		return Link{}, &UnsupportedSiteError{Host: safeHost(host)}
	}
	segs, err := splitPath(u.EscapedPath(), host == "npmjs.com")
	if err != nil {
		return Link{}, ErrNotALink
	}
	if n := len(segs); n > 0 && hasMCPBSuffix(segs[n-1]) {
		return Link{}, &UnsupportedSiteError{Host: host}
	}
	switch host {
	case "github.com":
		return parseGitHubPath(segs)
	case "npmjs.com":
		return parseNPMPath(segs)
	case "pypi.org":
		return parsePyPIPath(segs)
	case "skills.sh":
		return parseSkillsShPath(segs)
	}
	return Link{}, &UnsupportedSiteError{Host: host}
}

// skillsShPages are the first path segments of skills.sh that are pages of the site itself, not
// an owner of a repository (seen on the site 2026-12-06; an unknown one reaches GitHub and is
// "not found" there).
var skillsShPages = map[string]bool{
	"agent": true, "agents": true, "about": true, "api": true, "docs": true, "search": true,
	"trending": true, "hot": true, "new": true, "audits": true, "leaderboard": true,
	"login": true, "logout": true, "settings": true, "privacy": true, "terms": true, "_next": true,
	"blog": true, "changelog": true, "faq": true,
}

// reSkillName bounds the name of a skill taken from a page address or a --skill option.
var reSkillName = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._:-]{0,127}$`)

// parseSkillsShPath reads skills.sh/<owner>/<repo>[/<skill>] as the GitHub repository and the
// name of the skill in it.
func parseSkillsShPath(segs []string) (Link, error) {
	if len(segs) < 2 || len(segs) > 3 || skillsShPages[strings.ToLower(segs[0])] {
		return Link{}, ErrNotASkillPage
	}
	l, err := githubRepoLink(segs[0], segs[1])
	if err != nil {
		return Link{}, ErrNotASkillPage
	}
	l.Via = ViaSkillsSh
	if len(segs) == 3 {
		if !reSkillName.MatchString(segs[2]) {
			return Link{}, ErrNotALink
		}
		l.Skill = segs[2]
	}
	return l, nil
}

// skillsLaunchers are the ways to start the skills CLI: npx, bunx and pnpm dlx, with or without
// the yes flag.
var skillsLaunchers = [][]string{{"npx"}, {"npx", "-y"}, {"npx", "--yes"}, {"bunx"}, {"pnpm", "dlx"}, {"pnpx"}}

// reShellSyntax marks a line that is more than one command: then it is not read as one.
var reShellSyntax = regexp.MustCompile("[;|&<>$`()]")

// parseSkillsCommand reads `npx skills add <source> [--skill <name>]`.
// ok is false when the text is not such a command; a command whose source is not on GitHub is
// ErrSkillSourceNotGitHub.
func parseSkillsCommand(t string) (l Link, ok bool, err error) {
	if reShellSyntax.MatchString(t) {
		return Link{}, false, nil
	}
	words := strings.Fields(t)
	rest := []string(nil)
	for _, launcher := range skillsLaunchers {
		n := len(launcher)
		if len(words) < n+2 {
			continue
		}
		match := true
		for i, w := range launcher {
			match = match && strings.EqualFold(words[i], w)
		}
		pkg := strings.ToLower(words[n])
		if match && (pkg == "skills" || strings.HasPrefix(pkg, "skills@")) && strings.EqualFold(words[n+1], "add") {
			rest = words[n+2:]
			break
		}
	}
	if rest == nil {
		return Link{}, false, nil
	}
	source, skill := "", ""
	for i := 0; i < len(rest); i++ {
		w := rest[i]
		switch {
		case w == "--skill" || w == "-s":
			if i+1 < len(rest) && skill == "" {
				skill = rest[i+1]
			}
			i++
		case strings.HasPrefix(w, "--skill="):
			if skill == "" {
				skill = strings.TrimPrefix(w, "--skill=")
			}
		case strings.HasPrefix(w, "-"):
			// Other options (-g, -y, --agent ...) choose where to install: nothing to check.
			if (w == "-a" || w == "--agent") && i+1 < len(rest) {
				i++
			}
		case source == "":
			source = w
		}
	}
	if source == "" {
		return Link{}, true, ErrNotALink
	}
	if strings.ContainsAny(skill, "*?[") {
		// A pattern names several skills: the repository is checked.
		skill = ""
	}
	if skill != "" && !reSkillName.MatchString(skill) {
		return Link{}, true, ErrNotALink
	}
	switch {
	case reShortRepo.MatchString(source):
		owner, repo, _ := strings.Cut(source, "/")
		l, err = githubRepoLink(owner, repo)
	case isLocalPath(source) || strings.HasPrefix(source, "git@") || !strings.Contains(source, "/"):
		return Link{}, true, ErrSkillSourceNotGitHub
	default:
		l, err = parseAddress(source)
		if errors.Is(err, ErrUnsupportedSite) || err == nil && l.Kind != KindGitHub {
			return Link{}, true, ErrSkillSourceNotGitHub
		}
	}
	if err != nil {
		return Link{}, true, err
	}
	if skill != "" {
		l.Skill = skill
	}
	l.Via = ViaNPXSkills
	return l, true, nil
}

// reShortRepo is the short source of the skills CLI: "owner/repo".
var reShortRepo = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9-]{0,38}/[A-Za-z0-9._-]{1,100}$`)

// safeHost keeps only host characters, so a hostile host cannot carry anything else into a
// message.
func safeHost(h string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(h) {
		if r < 0x80 && (r == '.' || r == '-' || r >= 'a' && r <= 'z' || r >= '0' && r <= '9') {
			b.WriteRune(r)
		}
	}
	return b.String()
}

// splitPath cuts an escaped URL path into decoded segments. A segment that decodes to something
// holding a slash, a backslash or a control character, an empty segment inside the path and the
// segments "." and ".." refuse the whole path. With allowSlash a percent-encoded slash splits
// the segment instead (npm page addresses may spell a scoped name as %40scope%2Fname).
func splitPath(escaped string, allowSlash bool) ([]string, error) {
	escaped = strings.Trim(escaped, "/")
	if escaped == "" {
		return nil, nil
	}
	var out []string
	for _, raw := range strings.Split(escaped, "/") {
		seg, err := url.PathUnescape(raw)
		if err != nil || seg == "" {
			return nil, ErrNotALink
		}
		parts := []string{seg}
		if strings.Contains(seg, "/") {
			if !allowSlash {
				return nil, ErrNotALink
			}
			parts = strings.Split(seg, "/")
		}
		for _, p := range parts {
			if p == "" || p == "." || p == ".." || strings.ContainsAny(p, `\`) || hasUnsafeRune(p) {
				return nil, ErrNotALink
			}
			out = append(out, p)
		}
	}
	return out, nil
}

func parseGitHubPath(segs []string) (Link, error) {
	if len(segs) < 2 {
		return Link{}, ErrNotALink
	}
	l, err := githubRepoLink(segs[0], segs[1])
	if err != nil {
		return Link{}, err
	}
	rest := segs[2:]
	if len(rest) >= 2 && (rest[0] == "tree" || rest[0] == "blob") {
		isBlob := rest[0] == "blob"
		after := rest[1:]
		ref := after[0]
		if !validRef(ref) {
			return Link{}, ErrNotALink
		}
		l.Ref = ref
		l.RefPath = strings.Join(after, "/")
		dir := after[1:]
		if isBlob && len(dir) > 0 {
			if strings.EqualFold(dir[len(dir)-1], "SKILL.md") {
				dir = dir[:len(dir)-1]
			} else {
				l.PathIsFile = true
			}
		}
		l.Path = strings.Join(dir, "/")
	}
	// Any other page of the repository (issues, releases, ...) is the repository itself.
	return l, nil
}

func githubRepoLink(owner, repo string) (Link, error) {
	repo = strings.TrimSuffix(repo, ".git")
	if !reGitHubOwner.MatchString(owner) || !reGitHubRepo.MatchString(repo) || repo == "." || repo == ".." {
		return Link{}, ErrNotALink
	}
	return Link{Kind: KindGitHub, Owner: owner, Repo: repo}, nil
}

// validRef accepts the characters git refs are made of in practice; it refuses ".." and the
// forms that could change the meaning of a request path.
func validRef(ref string) bool {
	if !reGitRef.MatchString(ref) || strings.Contains(ref, "..") || strings.Contains(ref, "//") ||
		strings.HasPrefix(ref, "/") || strings.HasSuffix(ref, "/") || strings.HasPrefix(ref, "-") ||
		strings.HasSuffix(ref, ".lock") {
		return false
	}
	for _, p := range strings.Split(ref, "/") {
		if p == "." || p == ".." {
			return false
		}
	}
	return true
}

func parseNPMPath(segs []string) (Link, error) {
	if len(segs) < 2 || segs[0] != "package" {
		return Link{}, ErrNotALink
	}
	rest := segs[1:]
	var name string
	if strings.HasPrefix(rest[0], "@") {
		if len(rest) < 2 {
			return Link{}, ErrNotALink
		}
		name = rest[0] + "/" + rest[1]
		rest = rest[2:]
	} else {
		name = rest[0]
		rest = rest[1:]
	}
	if !validNPMName(name) {
		return Link{}, ErrNotALink
	}
	l := Link{Kind: KindNPM, Name: name}
	switch {
	case len(rest) == 0:
	case len(rest) == 2 && rest[0] == "v":
		if !reVersion.MatchString(rest[1]) || strings.Contains(rest[1], "..") {
			return Link{}, ErrNotALink
		}
		l.Version = rest[1]
	default:
		// /package/<name>/access, /dependencies and other tabs: the package itself.
	}
	return l, nil
}

func validNPMName(name string) bool {
	if len(name) == 0 || len(name) > 214 {
		return false
	}
	if strings.HasPrefix(name, "@") {
		scope, pkg, ok := strings.Cut(name[1:], "/")
		return ok && validNPMPart(scope) && validNPMPart(pkg)
	}
	return validNPMPart(name)
}

func validNPMPart(p string) bool {
	return reNPMPart.MatchString(p) && !strings.Contains(p, "..") && !strings.HasPrefix(p, ".") && !strings.HasPrefix(p, "_")
}

func parsePyPIPath(segs []string) (Link, error) {
	if len(segs) < 2 || segs[0] != "project" {
		return Link{}, ErrNotALink
	}
	name := segs[1]
	if len(name) > 100 || !rePyPIName.MatchString(name) {
		return Link{}, ErrNotALink
	}
	l := Link{Kind: KindPyPI, Name: name}
	if len(segs) >= 3 {
		if !reVersion.MatchString(segs[2]) || strings.Contains(segs[2], "..") {
			return Link{}, ErrNotALink
		}
		l.Version = segs[2]
	}
	return l, nil
}

// RepositoryLink reads the repository address an npm or PyPI document names ("repository.url",
// "project_urls") into a GitHub link: git+https://github.com/o/r.git, git://github.com/o/r,
// github:o/r, git@github.com:o/r.git and a /tree/<ref>/<folder> address of a monorepo. ok is
// false for anything that is not GitHub.
func RepositoryLink(addr string) (Link, bool) {
	a := strings.TrimSpace(addr)
	switch {
	case strings.HasPrefix(a, "github:"):
		a = "https://github.com/" + strings.TrimPrefix(a, "github:")
	case strings.HasPrefix(a, "git+"):
		a = strings.TrimPrefix(a, "git+")
	}
	a = strings.Replace(a, "git://", "https://", 1)
	a = strings.Replace(a, "ssh://git@", "https://", 1)
	if m := reSCPLike.FindStringSubmatch(a); m != nil {
		l, err := githubRepoLink(m[1], m[2])
		return l, err == nil
	}
	l, err := ParseLink(a)
	if err != nil || l.Kind != KindGitHub {
		return Link{}, false
	}
	return l, true
}
