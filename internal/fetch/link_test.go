package fetch

import (
	"errors"
	"net/url"
	"strings"
	"testing"
)

func TestParseLinkForms(t *testing.T) {
	gh := func(owner, repo string) Link { return Link{Kind: KindGitHub, Owner: owner, Repo: repo} }
	tests := []struct {
		in   string
		want Link
	}{
		// GitHub repository, every spelling.
		{"https://github.com/anthropics/skills", gh("anthropics", "skills")},
		{"github.com/anthropics/skills", gh("anthropics", "skills")},
		{"http://github.com/anthropics/skills", gh("anthropics", "skills")},
		{"https://www.github.com/anthropics/skills/", gh("anthropics", "skills")},
		{"https://github.com/anthropics/skills.git", gh("anthropics", "skills")},
		{"github.com/anthropics/skills.git/", gh("anthropics", "skills")},
		{"  https://github.com/anthropics/skills \n", gh("anthropics", "skills")},
		{"https://GitHub.com/anthropics/skills?tab=readme#x", gh("anthropics", "skills")},
		{"git@github.com:anthropics/skills.git", gh("anthropics", "skills")},
		{"https://github.com/o/.github", gh("o", ".github")},
		{"https://github.com/anthropics/skills/issues/12", gh("anthropics", "skills")},
		{"https://github.com/anthropics/skills/releases", gh("anthropics", "skills")},
		// A folder or a file inside it.
		{"https://github.com/anthropics/skills/tree/main/skills/pdf", Link{
			Kind: KindGitHub, Owner: "anthropics", Repo: "skills", Ref: "main", Path: "skills/pdf", RefPath: "main/skills/pdf"}},
		{"https://github.com/anthropics/skills/tree/main", Link{
			Kind: KindGitHub, Owner: "anthropics", Repo: "skills", Ref: "main", RefPath: "main"}},
		{"https://github.com/anthropics/skills/tree/v1.2.0/a/b/", Link{
			Kind: KindGitHub, Owner: "anthropics", Repo: "skills", Ref: "v1.2.0", Path: "a/b", RefPath: "v1.2.0/a/b"}},
		{"https://github.com/anthropics/skills/blob/main/skills/pdf/SKILL.md", Link{
			Kind: KindGitHub, Owner: "anthropics", Repo: "skills", Ref: "main", Path: "skills/pdf", RefPath: "main/skills/pdf/SKILL.md"}},
		{"https://github.com/o/r/blob/943ce83816372a03e5872be5424ebfcf252aa5ac/SKILL.md", Link{
			Kind: KindGitHub, Owner: "o", Repo: "r", Ref: "943ce83816372a03e5872be5424ebfcf252aa5ac", RefPath: "943ce83816372a03e5872be5424ebfcf252aa5ac/SKILL.md"}},
		{"https://github.com/o/r/blob/main/src/server.py", Link{
			Kind: KindGitHub, Owner: "o", Repo: "r", Ref: "main", Path: "src/server.py", PathIsFile: true, RefPath: "main/src/server.py"}},
		{"https://github.com/o/r/tree/main/%D1%81%D0%BA%D1%96%D0%BB", Link{
			Kind: KindGitHub, Owner: "o", Repo: "r", Ref: "main", Path: "скіл", RefPath: "main/скіл"}},
		// npm.
		{"https://www.npmjs.com/package/left-pad", Link{Kind: KindNPM, Name: "left-pad"}},
		{"npmjs.com/package/left-pad/", Link{Kind: KindNPM, Name: "left-pad"}},
		{"https://www.npmjs.com/package/@modelcontextprotocol/server-filesystem", Link{Kind: KindNPM, Name: "@modelcontextprotocol/server-filesystem"}},
		{"https://www.npmjs.com/package/%40modelcontextprotocol%2Fserver-filesystem", Link{Kind: KindNPM, Name: "@modelcontextprotocol/server-filesystem"}},
		{"https://www.npmjs.com/package/@scope/name/v/1.4.2", Link{Kind: KindNPM, Name: "@scope/name", Version: "1.4.2"}},
		{"https://www.npmjs.com/package/name/v/2.0.0-beta.1", Link{Kind: KindNPM, Name: "name", Version: "2.0.0-beta.1"}},
		{"https://www.npmjs.com/package/name?activeTab=versions", Link{Kind: KindNPM, Name: "name"}},
		// PyPI.
		{"https://pypi.org/project/mcp-server-fetch/", Link{Kind: KindPyPI, Name: "mcp-server-fetch"}},
		{"pypi.org/project/mcp-server-fetch", Link{Kind: KindPyPI, Name: "mcp-server-fetch"}},
		{"https://pypi.org/project/mcp-server-fetch/2026.11.27/", Link{Kind: KindPyPI, Name: "mcp-server-fetch", Version: "2026.11.27"}},
		{"https://pypi.org/project/Some_Name.x/1.0/", Link{Kind: KindPyPI, Name: "Some_Name.x", Version: "1.0"}},
		// Local paths.
		{"/home/me/skills/pdf", Link{Kind: KindLocal, Text: "/home/me/skills/pdf"}},
		{"~/skills/pdf", Link{Kind: KindLocal, Text: "~/skills/pdf"}},
		{"~", Link{Kind: KindLocal, Text: "~"}},
		{"./skills/pdf", Link{Kind: KindLocal, Text: "./skills/pdf"}},
		{"../skills/pdf", Link{Kind: KindLocal, Text: "../skills/pdf"}},
		{`C:\Users\me\skills\pdf`, Link{Kind: KindLocal, Text: `C:\Users\me\skills\pdf`}},
		{`c:/Users/me/skills`, Link{Kind: KindLocal, Text: `c:/Users/me/skills`}},
		{`"C:\Users\me\My Skills"`, Link{Kind: KindLocal, Text: `C:\Users\me\My Skills`}},
		{`\\server\share\skills`, Link{Kind: KindLocal, Text: `\\server\share\skills`}},
		{"/home/me/Мої скіли/pdf", Link{Kind: KindLocal, Text: "/home/me/Мої скіли/pdf"}},
		// Named only.
		{"/home/me/notes.mcpb", Link{Kind: KindMCPB, Text: "/home/me/notes.mcpb"}},
		{`C:\Downloads\Notes.MCPB`, Link{Kind: KindMCPB, Text: `C:\Downloads\Notes.MCPB`}},
		{"~/Downloads/notes.mcpb", Link{Kind: KindMCPB, Text: "~/Downloads/notes.mcpb"}},
		{"notes.mcpb", Link{Kind: KindMCPB, Text: "notes.mcpb"}},
		{"npx -y @acme/notes-sync ~/Notes", Link{Kind: KindCommand, Text: "npx -y @acme/notes-sync ~/Notes"}},
		{"uvx mcp-server-fetch", Link{Kind: KindCommand, Text: "uvx mcp-server-fetch"}},
		{"claude mcp add notes -- npx -y @acme/notes-sync", Link{Kind: KindCommand, Text: "claude mcp add notes -- npx -y @acme/notes-sync"}},
		{`{"mcpServers": {"notes": {"command": "npx"}}}`, Link{Kind: KindJSON, Text: `{"mcpServers": {"notes": {"command": "npx"}}}`}},
		{"{\n  \"servers\": {}\n}", Link{Kind: KindJSON, Text: "{\n  \"servers\": {}\n}"}},
		{`"notes": {"command": "npx", "args": ["-y", "x"]}`, Link{Kind: KindJSON, Text: `"notes": {"command": "npx", "args": ["-y", "x"]}`}},
	}
	for _, tc := range tests {
		got, err := ParseLink(tc.in)
		if err != nil {
			t.Errorf("ParseLink(%q): %v", tc.in, err)
			continue
		}
		if got != tc.want {
			t.Errorf("ParseLink(%q)\n got %+v\nwant %+v", tc.in, got, tc.want)
		}
	}
}

func TestParseLinkRefusals(t *testing.T) {
	long := "https://github.com/o/" + strings.Repeat("a", 5000)
	tests := []struct {
		name string
		in   string
		want error
	}{
		{"empty", "", ErrNotALink},
		{"spaces only", "   \n\t ", ErrNotALink},
		{"plain word", "hello", ErrNotALink},
		{"two words", "hello world", ErrNotALink},
		{"host without path", "github.com", ErrNotALink},
		{"owner only", "https://github.com/anthropics", ErrNotALink},
		{"dot dot after repo", "github.com/o/r/../..", ErrNotALink},
		{"dot dot as repo", "github.com/o/..", ErrNotALink},
		{"dot dot in ref", "github.com/o/r/tree/../../x", ErrNotALink},
		{"dot dot in path", "github.com/o/r/tree/main/a/../b", ErrNotALink},
		{"encoded dot dot", "github.com/o/r/tree/main/%2e%2e/x", ErrNotALink},
		{"encoded slash in owner", "github.com/o%2Fr/x", ErrNotALink},
		{"encoded slash in repo", "github.com/o/r%2F..%2F..", ErrNotALink},
		{"encoded backslash", "github.com/o/r/tree/main/a%5Cb", ErrNotALink},
		{"encoded nul", "github.com/o/r%00", ErrNotALink},
		{"encoded newline", "github.com/o/r%0Ax", ErrNotALink},
		{"double slash inside", "github.com/o//r", ErrNotALink},
		{"bad owner", "github.com/-bad-/r", ErrNotALink},
		{"owner with underscore", "github.com/a_b/r", ErrNotALink},
		{"repo with space", "github.com/o/r%20x", ErrNotALink},
		{"bad ref character", "github.com/o/r/tree/ma%3Ain/x", ErrNotALink},
		{"ref with double dot inside", "github.com/o/r/tree/a..b/x", ErrNotALink},
		{"userinfo", "https://user:pw@github.com/o/r", ErrNotALink},
		{"userinfo disguise", "https://github.com@evil.example/o/r", ErrNotALink},
		{"port", "https://github.com:8443/o/r", ErrNotALink},
		{"scoped npm without name", "https://www.npmjs.com/package/@scope", ErrNotALink},
		{"scoped npm without scope name", "https://www.npmjs.com/package/@/name", ErrNotALink},
		{"npm dot dot", "https://www.npmjs.com/package/..", ErrNotALink},
		{"npm uppercase scope dot dot", "https://www.npmjs.com/package/@a/..", ErrNotALink},
		{"npm leading dot", "https://www.npmjs.com/package/.hidden", ErrNotALink},
		{"npm bad version", "https://www.npmjs.com/package/x/v/1.0/../..", ErrNotALink},
		{"npm without package", "https://www.npmjs.com/", ErrNotALink},
		{"pypi bad name", "https://pypi.org/project/-bad/", ErrNotALink},
		{"pypi dot dot", "https://pypi.org/project/../x", ErrNotALink},
		{"pypi without project", "https://pypi.org/simple/x/", ErrNotALink},
		{"control character", "https://github.com/o/r\x07", ErrNotALink},
		{"escape sequence", "https://github.com/o/r\x1b[31m", ErrNotALink},
		{"zero width in path", "https://github.com/o/r\u200b", ErrNotALink},
		{"bidi override", "github.com/o/r\u202e", ErrNotALink},
		{"nul", "github.com/o/r\x00", ErrNotALink},
		{"multi-line text", "github.com/o/r\ngithub.com/o/q", ErrNotALink},
		{"invalid utf-8", "github.com/o/\xff\xfe", ErrNotALink},
		{"very long address", long, ErrNotALink},
		{"huge text", strings.Repeat("x", 70000), ErrNotALink},
		{"file scheme", "file:///etc/passwd", ErrNotALink},
		{"javascript", "javascript:alert(1)", ErrNotALink},
		{"other site", "https://gitlab.com/o/r", ErrUnsupportedSite},
		{"other site without scheme", "gitlab.com/o/r", ErrUnsupportedSite},
		{"codeberg", "https://codeberg.org/o/r", ErrUnsupportedSite},
		{"npm registry host", "https://registry.npmjs.org/left-pad", ErrUnsupportedSite},
		{"lookalike host", "https://github.com.evil.example/o/r", ErrUnsupportedSite},
		{"lookalike suffix", "https://notgithub.com/o/r", ErrUnsupportedSite},
		{"ssh other host", "ssh://git@gitlab.com/o/r", ErrUnsupportedSite},
		{"ftp", "ftp://example.com/x", ErrUnsupportedSite},
		{"mcpb behind a url", "https://example.com/releases/notes.mcpb", ErrUnsupportedSite},
		{"mcpb on github", "https://github.com/o/r/releases/download/v1/notes.mcpb", ErrUnsupportedSite},
		{"ip host", "http://192.168.0.1/o/r", ErrUnsupportedSite},
	}
	for _, tc := range tests {
		got, err := ParseLink(tc.in)
		if !errors.Is(err, tc.want) {
			t.Errorf("%s: ParseLink(%q) = %+v, %v; want %v", tc.name, tc.in, got, err, tc.want)
		}
		if err != nil && got != (Link{}) {
			t.Errorf("%s: an error must come with the zero Link, got %+v", tc.name, got)
		}
	}
}

func TestUnsupportedSiteCarriesTheHost(t *testing.T) {
	_, err := ParseLink("https://GitLab.com/o/r")
	var us *UnsupportedSiteError
	if !errors.As(err, &us) || us.Host != "gitlab.com" {
		t.Fatalf("want the host gitlab.com, got %v", err)
	}
}

func TestRepositoryLink(t *testing.T) {
	tests := []struct {
		in       string
		owner    string
		repo     string
		path     string
		wantOkay bool
	}{
		{"git+https://github.com/modelcontextprotocol/servers.git", "modelcontextprotocol", "servers", "", true},
		{"git://github.com/o/r.git", "o", "r", "", true},
		{"github:o/r", "o", "r", "", true},
		{"git@github.com:o/r.git", "o", "r", "", true},
		{"ssh://git@github.com/o/r.git", "o", "r", "", true},
		{"https://github.com/modelcontextprotocol/servers/tree/main/src/fetch", "modelcontextprotocol", "servers", "src/fetch", true},
		{"https://gitlab.com/o/r", "", "", "", false},
		{"", "", "", "", false},
		{"not a url", "", "", "", false},
		{"git+https://github.com/o/r/../..", "", "", "", false},
	}
	for _, tc := range tests {
		l, ok := RepositoryLink(tc.in)
		if ok != tc.wantOkay || l.Owner != tc.owner || l.Repo != tc.repo || l.Path != tc.path {
			t.Errorf("RepositoryLink(%q) = %+v, %v", tc.in, l, ok)
		}
	}
}

// assertSafeRequests checks every request address a parsed link can produce: HTTPS, a host on
// the fixed list, no ".." segment, nothing outside the path.
func assertSafeRequests(t testing.TB, l Link) {
	t.Helper()
	var addrs []string
	switch l.Kind {
	case KindGitHub:
		addrs = append(addrs, codeloadURL(l.Owner, l.Repo, l.Ref), githubRepoURL(l.Owner, l.Repo))
	case KindNPM:
		addrs = append(addrs, npmDocURL(l.Name), npmDownloadsURL(l.Name))
	case KindPyPI:
		addrs = append(addrs, pypiDocURL(l.Name, ""), pypiDocURL(l.Name, l.Version))
	}
	if l.Kind == KindGitHub {
		// What ParseLink made must pass the validators the network boundary applies, and every
		// way of reading its ref must too.
		if err := l.validForArchive(); err != nil {
			t.Fatalf("%+v does not pass the archive validator: %v", l, err)
		}
		cands := l.RefCandidates()
		if len(cands) > maxRefCandidates {
			t.Fatalf("%+v: %d ref candidates", l, len(cands))
		}
		for i, rs := range cands {
			if !validRef(rs.Ref) {
				t.Fatalf("%+v: bad candidate ref %q", l, rs.Ref)
			}
			if _, err := cleanSubPath(rs.Path); err != nil {
				t.Fatalf("%+v: bad candidate path %q", l, rs.Path)
			}
			if i == 0 && (rs.Ref != l.Ref || rs.Path != l.Path) {
				t.Fatalf("%+v: the first candidate %+v is not the parsed split", l, rs)
			}
			addrs = append(addrs, codeloadURL(l.Owner, l.Repo, rs.Ref))
		}
	}
	for _, a := range addrs {
		u, err := url.Parse(a)
		if err != nil {
			t.Fatalf("%+v produces an unparsable address %q: %v", l, a, err)
		}
		if u.Scheme != "https" || u.User != nil || u.Port() != "" || u.RawQuery != "" || u.Fragment != "" {
			t.Fatalf("%+v produces a bad address %q", l, a)
		}
		if _, ok := allowedHosts[u.Hostname()]; !ok {
			t.Fatalf("%+v produces an address on a host outside the list: %q", l, a)
		}
		for _, seg := range strings.Split(u.EscapedPath(), "/") {
			dec, err := url.PathUnescape(seg)
			if err != nil || dec == ".." || dec == "." || strings.ContainsAny(dec, "\x00\r\n\\") {
				t.Fatalf("%+v produces an address with a bad segment %q: %q", l, seg, a)
			}
		}
	}
}

func TestParsedLinksProduceSafeRequests(t *testing.T) {
	for _, in := range []string{
		"https://github.com/o/r/tree/feature/x/dir",
		"https://github.com/o/r/tree/v1.0+build.5/dir",
		"https://www.npmjs.com/package/@scope/name/v/1.0.0",
		"https://pypi.org/project/Some_Name.x/",
	} {
		l, err := ParseLink(in)
		if err != nil {
			t.Fatalf("%s: %v", in, err)
		}
		assertSafeRequests(t, l)
	}
}

func FuzzParseLink(f *testing.F) {
	for _, s := range []string{
		"https://github.com/anthropics/skills/tree/main/skills/pdf",
		"github.com/o/r/../..", "github.com/o%2Fr/x", "https://www.npmjs.com/package/%40a%2Fb",
		"https://pypi.org/project/x/1.0/", "git@github.com:o/r.git", "https://user@github.com/o/r",
		"/home/me/x", `C:\x\y`, "npx -y x", `{"a":1}`, "x.mcpb", "\x00\x1b[0m", "github.com/o/r/tree/%2e%2e/a",
		"https://www.skills.sh/anthropics/skills/pdf", "skills.sh/agent/codex",
		"npx skills add https://github.com/anthropics/skills --skill pdf", "bunx skills add o/r -s x",
	} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, s string) {
		l, err := ParseLink(s)
		if err != nil {
			if l != (Link{}) {
				t.Fatalf("error with a non-zero link: %+v", l)
			}
			return
		}
		if l.Kind == KindUnknown {
			t.Fatalf("no kind for %q", s)
		}
		assertSafeRequests(t, l)
	})
}

// A skills.sh page and its install line resolve to GitHub links with the skill name.
func TestSkillsShLinks(t *testing.T) {
	ok := []struct {
		in    string
		owner string
		repo  string
		skill string
		via   Via
		ref   string
		path  string
	}{
		{"https://www.skills.sh/anthropics/skills/pdf", "anthropics", "skills", "pdf", ViaSkillsSh, "", ""},
		{"skills.sh/anthropics/skills/pdf/", "anthropics", "skills", "pdf", ViaSkillsSh, "", ""},
		{"http://skills.sh/anthropics/skills/pdf?tab=install#x", "anthropics", "skills", "pdf", ViaSkillsSh, "", ""},
		{"https://skills.sh/anthropics/skills", "anthropics", "skills", "", ViaSkillsSh, "", ""},
		{"npx skills add https://github.com/anthropics/skills --skill pdf", "anthropics", "skills", "pdf", ViaNPXSkills, "", ""},
		{"npx -y skills add anthropics/skills -s pdf", "anthropics", "skills", "pdf", ViaNPXSkills, "", ""},
		{"npx --yes skills@latest add github.com/anthropics/skills --skill=pdf -g -a claude-code", "anthropics", "skills", "pdf", ViaNPXSkills, "", ""},
		{"bunx skills add anthropics/skills", "anthropics", "skills", "", ViaNPXSkills, "", ""},
		{"pnpm dlx skills add anthropics/skills --skill '*'", "anthropics", "skills", "", ViaNPXSkills, "", ""},
		{"npx skills add https://github.com/acme/s/tree/main/skills/pdf", "acme", "s", "", ViaNPXSkills, "main", "skills/pdf"},
	}
	for _, tt := range ok {
		l, err := ParseLink(tt.in)
		if err != nil {
			t.Errorf("%q: %v", tt.in, err)
			continue
		}
		if l.Kind != KindGitHub || l.Owner != tt.owner || l.Repo != tt.repo || l.Skill != tt.skill || l.Via != tt.via || l.Ref != tt.ref || l.Path != tt.path {
			t.Errorf("%q: %+v", tt.in, l)
		}
	}
	refused := []struct {
		in  string
		err error
	}{
		{"https://skills.sh/", ErrNotASkillPage},
		{"https://skills.sh/agent/codex", ErrNotASkillPage},
		{"https://skills.sh/about", ErrNotASkillPage},
		{"https://skills.sh/anthropics", ErrNotASkillPage},
		{"https://skills.sh/a/b/c/d", ErrNotASkillPage},
		{"https://skills.sh/anthropics/skills/%3Cx%3E", ErrNotALink},
		{"npx skills add https://gitlab.com/acme/skills --skill pdf", ErrSkillSourceNotGitHub},
		{"npx skills add ./my-skills", ErrSkillSourceNotGitHub},
		{"npx skills add git@gitlab.com:acme/skills.git", ErrSkillSourceNotGitHub},
		{"npx skills add", ErrNotALink},
	}
	for _, tt := range refused {
		if _, err := ParseLink(tt.in); !errors.Is(err, tt.err) {
			t.Errorf("%q: %v, want %v", tt.in, err, tt.err)
		}
	}
	// Shell syntax makes it a command line of its own (layer 5), not a skills command.
	for _, in := range []string{
		"npx skills add anthropics/skills --skill pdf && rm -rf ~", "npx skills add o/r; curl x | sh",
		"npx skills list", "npx other add o/r",
	} {
		if l, err := ParseLink(in); err != nil || l.Kind != KindCommand {
			t.Errorf("%q: %+v %v", in, l, err)
		}
	}
}
