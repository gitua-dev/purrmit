package knowledge_test

import (
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"unicode"

	"github.com/gitua-dev/purrmit/internal/access"
	"github.com/gitua-dev/purrmit/internal/clients"
	"github.com/gitua-dev/purrmit/internal/formats"
	"github.com/gitua-dev/purrmit/internal/knowledge"
	"github.com/gitua-dev/purrmit/internal/launch"
	"github.com/gitua-dev/purrmit/internal/model"
)

// corpusDir is the documented-config corpus of popular servers (see tests/fixtures/extensions).
const corpusDir = "../../tests/fixtures/extensions/benign"

// home is the home folder the label derivation is given; no real path is involved.
const home = "/home/tester"

// minEntries sets the minimum number of servers in the reference.
const minEntries = 30

// longDashes are the em dash and the en dash, written as code points so this file has none.
var longDashes = string([]rune{0x2014, 0x2013})

var referenceLines = []model.Line{model.LineFiles, model.LineCommands, model.LineInternet, model.LineAccounts}

// TestReferenceSize checks that at least 30 entries exist and all pass Validate.
func TestReferenceSize(t *testing.T) {
	all := knowledge.All()
	if len(all) < minEntries {
		t.Fatalf("the reference has %d entries, want at least %d", len(all), minEntries)
	}
	for _, e := range all {
		if err := e.Validate(); err != nil {
			t.Errorf("%s: %v", e.ID, err)
		}
		// One server is one file named after its id.
		if _, err := os.Stat(filepath.Join("data", e.ID+".json")); err != nil {
			t.Errorf("%s: no data/%s.json: %v", e.ID, e.ID, err)
		}
	}
}

// TestUniqueness: ids, match values and description texts are unique across the whole reference.
// A repeated description is a copy-paste sign.
func TestUniqueness(t *testing.T) {
	ids := map[string]bool{}
	matches := map[string]string{}
	doesUK := map[string]string{}
	doesEN := map[string]string{}
	names := map[string]string{}
	for _, e := range knowledge.All() {
		if ids[e.ID] {
			t.Errorf("duplicate id %q", e.ID)
		}
		ids[e.ID] = true
		for _, v := range matchValues(e) {
			key := v.kind + ":" + strings.ToLower(v.value)
			if other, dup := matches[key]; dup {
				t.Errorf("%s and %s share the match value %s", other, e.ID, key)
			}
			matches[key] = e.ID
		}
		if other, dup := doesUK[e.Does.UK]; dup {
			t.Errorf("%s and %s have the same does.uk", other, e.ID)
		}
		doesUK[e.Does.UK] = e.ID
		if other, dup := doesEN[e.Does.EN]; dup {
			t.Errorf("%s and %s have the same does.en", other, e.ID)
		}
		doesEN[e.Does.EN] = e.ID
		// The archived server of a service and its successor share the product's name.
		name := fmt.Sprint(strings.ToLower(e.Name), e.Archived)
		if other, dup := names[name]; dup {
			t.Errorf("%s and %s have the same name", other, e.ID)
		}
		names[name] = e.ID
	}
}

// TestSources: every source is an https link of the project's own page, never a Russian site.
func TestSources(t *testing.T) {
	for _, e := range knowledge.All() {
		if !strings.HasPrefix(e.Source, "https://") {
			t.Errorf("%s: source %q is not https", e.ID, e.Source)
		}
		low := strings.ToLower(e.Source)
		for _, bad := range []string{".ru/", ".ru?", ".su/", "yandex", "vk.com", "mail.ru"} {
			if strings.Contains(low, bad) {
				t.Errorf("%s: source %q points at a Russian resource", e.ID, e.Source)
			}
		}
		if strings.ContainsAny(e.Source, " \t\n") {
			t.Errorf("%s: source %q holds a space", e.ID, e.Source)
		}
	}
}

// TestTexts: wording rules for every text of every entry, in both languages.
func TestTexts(t *testing.T) {
	for _, e := range knowledge.All() {
		for _, tx := range textsOf(e) {
			if strings.ContainsAny(tx.value, longDashes) {
				t.Errorf("%s: %s holds a long dash: %q", e.ID, tx.field, tx.value)
			}
			low := strings.ToLower(tx.value)
			if strings.Contains(low, "безпечн") || strings.Contains(low, "safe") {
				t.Errorf("%s: %s says \"safe\": %q", e.ID, tx.field, tx.value)
			}
			if tx.value != strings.TrimSpace(tx.value) {
				t.Errorf("%s: %s has a leading or trailing space: %q", e.ID, tx.field, tx.value)
			}
			if strings.ContainsAny(tx.value, "\n\r\t") || strings.Contains(tx.value, "  ") {
				t.Errorf("%s: %s holds a line break, tab or double space: %q", e.ID, tx.field, tx.value)
			}
			if strings.Contains(low, "http") || strings.Contains(low, ".ru") {
				t.Errorf("%s: %s holds a link: %q", e.ID, tx.field, tx.value)
			}
			cyr := hasCyrillic(tx.value)
			if tx.lang == "uk" && !cyr {
				t.Errorf("%s: %s is meant to be Ukrainian but has no Cyrillic: %q", e.ID, tx.field, tx.value)
			}
			if tx.lang == "en" && cyr {
				t.Errorf("%s: %s is meant to be English but has Cyrillic: %q", e.ID, tx.field, tx.value)
			}
			if tx.lang == "uk" && strings.ContainsAny(tx.value, "ыэъё") {
				t.Errorf("%s: %s has letters that Ukrainian does not use: %q", e.ID, tx.field, tx.value)
			}
		}
		// The description is one sentence in the pattern of the seeds.
		if !strings.HasSuffix(e.Does.UK, ".") || !strings.HasSuffix(e.Does.EN, ".") {
			t.Errorf("%s: does must end with a full stop", e.ID)
		}
		if !strings.HasPrefix(e.Does.UK, "Дає агенту ") {
			t.Errorf("%s: does.uk must start with \"Дає агенту \": %q", e.ID, e.Does.UK)
		}
		if !strings.HasPrefix(e.Does.EN, "Lets the agent ") {
			t.Errorf("%s: does.en must start with \"Lets the agent \": %q", e.ID, e.Does.EN)
		}
		if strings.Count(e.Does.UK, ". ") > 0 || strings.Count(e.Does.EN, ". ") > 0 {
			t.Errorf("%s: does is one sentence", e.ID)
		}
		// Details are short phrases, not sentences.
		for _, line := range referenceLines {
			l := e.Access[line.Code()]
			if l.Detail == nil {
				continue
			}
			for lang, v := range map[string]string{"uk": l.Detail.UK, "en": l.Detail.EN} {
				if strings.HasSuffix(v, ".") || len([]rune(v)) > 60 {
					t.Errorf("%s: %s detail (%s) is not a short phrase: %q", e.ID, line.Code(), lang, v)
				}
			}
		}
	}
}

// TestRemoteEntries: files and commands are about this computer, so an entry that has a host
// (a remote server) says "none" for both, and a remote server always talks to someone.
func TestRemoteEntries(t *testing.T) {
	for _, e := range knowledge.All() {
		if len(e.Match.Hosts) == 0 {
			continue
		}
		for _, line := range []model.Line{model.LineFiles, model.LineCommands} {
			if lv := e.Access[line.Code()].Level; lv != knowledge.LevelNone {
				t.Errorf("%s: matches a remote host but %s is %q", e.ID, line.Code(), lv)
			}
		}
		if e.Access[model.LineInternet.Code()].Level == knowledge.LevelNone {
			t.Errorf("%s: matches a remote host but internet is \"none\"", e.ID)
		}
	}
}

// want is the expected label line: level and source codes.
type want struct{ level, source string }

// sample is one launch command or address and the label the reference must produce for it.
type sample struct {
	id string
	// corpus is the folder of tests/fixtures/extensions/benign holding the documented entry.
	corpus string
	// inline is a documented entry for servers the corpus does not hold; from is the page it
	// was copied from (placeholders stay as published).
	inline string
	from   string

	files, commands, internet, accounts want
	// folders are the folders that must come out of the sample's arguments (folder servers).
	folders []string
}

func ref(level string) want { return want{level, "reference"} }
func cfg(level string) want { return want{level, "config"} }

var samples = []sample{
	{id: "filesystem", corpus: "001-filesystem", files: cfg("limited"), commands: ref("none"), internet: ref("none"), accounts: ref("none"),
		folders: []string{"/Users/username/Desktop", "/path/to/other/allowed/dir"}},
	{id: "git", corpus: "002-git", files: cfg("limited"), commands: ref("none"), internet: ref("none"), accounts: ref("none"),
		folders: []string{"path/to/git/repo"}},
	{id: "fetch", corpus: "003-fetch", files: ref("none"), commands: ref("none"), internet: ref("wide"), accounts: ref("none")},
	{id: "fetch", corpus: "004-fetch-docker", files: ref("none"), commands: ref("none"), internet: ref("wide"), accounts: ref("none")},
	{id: "memory", corpus: "005-memory", files: ref("limited"), commands: ref("none"), internet: ref("none"), accounts: ref("none")},
	{id: "time", corpus: "006-time", files: ref("none"), commands: ref("none"), internet: ref("none"), accounts: ref("none")},
	{id: "sequential-thinking", corpus: "007-sequential-thinking", files: ref("none"), commands: ref("none"), internet: ref("none"), accounts: ref("none")},
	{id: "playwright", corpus: "010-playwright", files: ref("limited"), commands: ref("wide"), internet: ref("wide"), accounts: ref("wide")},
	{id: "chrome-devtools", corpus: "026-chrome-devtools", files: ref("wide"), commands: ref("none"), internet: ref("wide"), accounts: ref("wide")},
	{id: "desktop-commander", corpus: "031-desktop-commander", files: ref("wide"), commands: ref("wide"), internet: ref("wide"), accounts: ref("none")},
	// Remote Context7 with a key header: the config names the host and the key.
	{id: "context7", corpus: "011-context7-remote", files: ref("none"), commands: ref("none"), internet: cfg("limited"), accounts: cfg("limited")},
	{id: "context7", corpus: "012-context7-local", files: ref("none"), commands: ref("none"), internet: ref("limited"), accounts: ref("none")},
	{id: "github", corpus: "009-github", files: ref("none"), commands: ref("none"), internet: cfg("limited"), accounts: ref("wide")},
	{id: "sentry", corpus: "013-sentry-remote", files: ref("none"), commands: ref("none"), internet: cfg("limited"), accounts: ref("wide")},
	// Remote servers that sign in with OAuth: no key in the config, so the reference speaks.
	{id: "stripe", corpus: "015-stripe-remote", files: ref("none"), commands: ref("none"), internet: cfg("limited"), accounts: ref("wide")},
	{id: "figma", corpus: "016-figma-remote", files: ref("none"), commands: ref("none"), internet: cfg("limited"), accounts: ref("wide")},
	{id: "supabase", corpus: "017-supabase-remote", files: ref("none"), commands: ref("none"), internet: cfg("limited"), accounts: ref("wide")},
	{id: "atlassian", corpus: "022-atlassian-remote", files: ref("none"), commands: ref("none"), internet: cfg("limited"), accounts: ref("wide")},
	{id: "exa", corpus: "027-exa-remote", files: ref("none"), commands: ref("none"), internet: ref("wide"), accounts: ref("limited")},
	{id: "brave-search", corpus: "019-brave-search", files: ref("none"), commands: ref("none"), internet: ref("wide"), accounts: cfg("limited")},
	{id: "perplexity", corpus: "029-perplexity", files: ref("none"), commands: ref("none"), internet: ref("wide"), accounts: cfg("limited")},
	{id: "slack", corpus: "020-slack-docker", files: ref("limited"), commands: ref("none"), internet: ref("limited"), accounts: ref("wide")},
	{id: "postgres", corpus: "036-postgres", files: ref("none"), commands: ref("none"), internet: ref("limited"), accounts: ref("limited")},
	{id: "sqlite", corpus: "037-sqlite", files: ref("limited"), commands: ref("none"), internet: ref("none"), accounts: ref("none")},
	{id: "obsidian", corpus: "034-obsidian", files: ref("limited"), commands: ref("none"), internet: ref("limited"), accounts: cfg("limited")},

	// Entries below have no sample in the corpus: the launch command is the project's documented
	// example (placeholders as published), the page is in `from`.
	{id: "tavily", from: "https://github.com/tavily-ai/tavily-mcp (section Example usage from Client)",
		inline: `{"command": "npx", "args": ["-y", "tavily-mcp@latest"], "env": {"TAVILY_API_KEY": "your-api-key-here"}}`,
		files:  ref("none"), commands: ref("none"), internet: ref("wide"), accounts: cfg("limited")},
	{id: "aws-documentation", from: "https://github.com/awslabs/mcp/tree/main/src/aws-documentation-mcp-server (Installation)",
		inline: `{"command": "uvx", "args": ["awslabs.aws-documentation-mcp-server@latest"], "env": {"FASTMCP_LOG_LEVEL": "ERROR"}}`,
		files:  ref("none"), commands: ref("none"), internet: ref("limited"), accounts: ref("none")},
	{id: "linear", from: "https://linear.app/docs/mcp (Claude Code: claude mcp add --transport http linear-server https://mcp.linear.app/mcp)",
		inline: `{"type": "http", "url": "https://mcp.linear.app/mcp"}`,
		files:  ref("none"), commands: ref("none"), internet: cfg("limited"), accounts: ref("wide")},
	{id: "cloudflare", from: "https://github.com/cloudflare/mcp-server-cloudflare (table of servers: Cloudflare API MCP Server)",
		inline: `{"url": "https://mcp.cloudflare.com/mcp"}`,
		files:  ref("none"), commands: ref("none"), internet: cfg("limited"), accounts: ref("wide")},
	{id: "github-archived", from: "https://github.com/modelcontextprotocol/servers-archived/tree/main/src/github (Usage with Claude Desktop, NPX)",
		inline: `{"command": "npx", "args": ["-y", "@modelcontextprotocol/server-github"], "env": {"GITHUB_PERSONAL_ACCESS_TOKEN": "<YOUR_TOKEN>"}}`,
		files:  ref("none"), commands: ref("none"), internet: ref("limited"), accounts: ref("wide")},
	{id: "gitlab-archived", from: "https://github.com/modelcontextprotocol/servers-archived/tree/main/src/gitlab (Usage with Claude Desktop, NPX)",
		inline: `{"command": "npx", "args": ["-y", "@modelcontextprotocol/server-gitlab"], "env": {"GITLAB_PERSONAL_ACCESS_TOKEN": "<YOUR_TOKEN>", "GITLAB_API_URL": "https://gitlab.com/api/v4"}}`,
		files:  ref("none"), commands: ref("none"), internet: ref("limited"), accounts: ref("wide")},
	{id: "slack-archived", from: "https://github.com/modelcontextprotocol/servers-archived/tree/main/src/slack (Usage with Claude Desktop, NPX)",
		inline: `{"command": "npx", "args": ["-y", "@modelcontextprotocol/server-slack"], "env": {"SLACK_BOT_TOKEN": "<YOUR_BOT_TOKEN>", "SLACK_TEAM_ID": "T01234567"}}`,
		files:  ref("none"), commands: ref("none"), internet: ref("limited"), accounts: cfg("limited")},
	{id: "brave-search-archived", from: "https://github.com/modelcontextprotocol/servers-archived/tree/main/src/brave-search (Usage with Claude Desktop, NPX)",
		inline: `{"command": "npx", "args": ["-y", "@modelcontextprotocol/server-brave-search"], "env": {"BRAVE_API_KEY": "YOUR_API_KEY_HERE"}}`,
		files:  ref("none"), commands: ref("none"), internet: ref("wide"), accounts: cfg("limited")},
	{id: "google-maps-archived", from: "https://github.com/modelcontextprotocol/servers-archived/tree/main/src/google-maps (Usage with Claude Desktop, NPX)",
		inline: `{"command": "npx", "args": ["-y", "@modelcontextprotocol/server-google-maps"], "env": {"GOOGLE_MAPS_API_KEY": "<YOUR_API_KEY>"}}`,
		files:  ref("none"), commands: ref("none"), internet: ref("limited"), accounts: cfg("limited")},
}

// extensionOf builds the record the way a client reads a config entry (clients.ServerEntry).
func extensionOf(t *testing.T, name, src string) model.Extension {
	t.Helper()
	doc, err := formats.Parse([]byte(src), formats.JSON)
	if err != nil {
		t.Fatalf("%s: %v", name, err)
	}
	ext, ok := clients.ServerEntry(name, doc.Root, clients.HasDollarBraceRef)
	if !ok {
		t.Fatalf("%s: not a server entry", name)
	}
	return ext
}

// TestLabelPerSample runs access.Derive over a documented config of every entry and asserts the
// four lines: level, source "reference" where the reference decides and, for a folder server, the
// folders that came from the sample's arguments.
func TestLabelPerSample(t *testing.T) {
	covered := map[string]bool{}
	for _, s := range samples {
		name := s.id
		src := s.inline
		if s.corpus != "" {
			name = s.corpus
			raw, err := os.ReadFile(filepath.Join(corpusDir, s.corpus, "entry.json"))
			if err != nil {
				t.Errorf("%s: %v", name, err)
				continue
			}
			src = string(raw)
		} else if s.from == "" || !strings.HasPrefix(s.from, "https://") {
			t.Errorf("%s: an inline sample must name the page it comes from", name)
		}
		covered[s.id] = true
		ext := extensionOf(t, name, src)
		entry := knowledge.Lookup(&ext)
		if entry == nil || entry.ID != s.id {
			got := ""
			if entry != nil {
				got = entry.ID
			}
			t.Errorf("%s: Lookup found %q, want %q", name, got, s.id)
			continue
		}
		label := access.Derive(&ext, access.Context{Home: home})
		for line, w := range map[model.Line]want{
			model.LineFiles: s.files, model.LineCommands: s.commands,
			model.LineInternet: s.internet, model.LineAccounts: s.accounts,
		} {
			got := label[line]
			if got.Level.Code() != w.level || got.Source.Code() != w.source {
				t.Errorf("%s: %s = %s/%s, want %s/%s", name, line.Code(), got.Level.Code(), got.Source.Code(), w.level, w.source)
			}
		}
		if len(s.folders) > 0 {
			d := label[model.LineFiles].Detail
			if d.Kind != model.DetailFolders || !reflect.DeepEqual(d.Values, s.folders) {
				t.Errorf("%s: folders = %v (kind %d), want %v", name, d.Values, d.Kind, s.folders)
			}
		}
		// A reference line carries the entry's own detail text.
		for _, line := range referenceLines {
			got := label[line]
			if got.Source != model.SourceReference {
				continue
			}
			l := entry.Access[line.Code()]
			if l.Detail == nil {
				if got.Detail.Kind != model.DetailNone {
					t.Errorf("%s: %s has an unexpected detail", name, line.Code())
				}
				continue
			}
			if got.Detail.Kind != model.DetailText || got.Detail.Text.UK != l.Detail.UK || got.Detail.Text.EN != l.Detail.EN {
				t.Errorf("%s: %s detail = %+v, want the entry's text", name, line.Code(), got.Detail)
			}
		}
	}
	for _, e := range knowledge.All() {
		if !covered[e.ID] {
			t.Errorf("%s: no sample in the label test", e.ID)
		}
	}
}

// TestReferenceWiring derives the label of a bare launch command or address for every match
// value of every entry (no key, no folder in the config), so each line the entry states reaches
// the label as the entry says, with the source "reference". It is the check that the data files
// and the derivation agree for every package, image and host, not only the corpus ones.
func TestReferenceWiring(t *testing.T) {
	const project = "/work/project"
	for _, e := range knowledge.All() {
		files := e.Access[model.LineFiles.Code()]
		for _, v := range matchValues(e) {
			ext := bareExtension(v, nil)
			label := access.Derive(&ext, access.Context{Home: home})
			name := e.ID + " via " + v.kind + ":" + v.value
			for _, line := range referenceLines {
				l := e.Access[line.Code()]
				got := label[line]
				switch {
				case line == model.LineFiles && l.Level == knowledge.LevelFolders:
					// No folder in the config: the label cannot say, and must not guess.
					if got.Level != model.LevelUnknown {
						t.Errorf("%s: files = %s without any folder, want unknown", name, got.Level.Code())
					}
				case line == model.LineInternet && v.kind == "host" && l.Level != knowledge.LevelWide:
					// A service that goes anywhere is not limited by the address the app connects to.
					if got.Level != model.LevelLimited || got.Source != model.SourceConfig {
						t.Errorf("%s: a remote server is limited to its host, got %s/%s", name, got.Level.Code(), got.Source.Code())
					}
				default:
					if got.Level.Code() != l.Level || got.Source != model.SourceReference {
						t.Errorf("%s: %s = %s/%s, want %s/reference", name, line.Code(), got.Level.Code(), got.Source.Code(), l.Level)
					}
				}
			}
			if files.Level != knowledge.LevelFolders {
				continue
			}
			// A folder server: the folder from the config decides the level and is named.
			ext = bareExtension(v, &folderGiven{entry: e, folder: project})
			label = access.Derive(&ext, access.Context{Home: home})
			got := label[model.LineFiles]
			if got.Level != model.LevelLimited || got.Source != model.SourceConfig ||
				got.Detail.Kind != model.DetailFolders || !reflect.DeepEqual(got.Detail.Values, []string{project}) {
				t.Errorf("%s: with the folder %s the files line is %+v", name, project, got)
			}
		}
	}
}

// folderGiven says which folder to hand to a folder server in TestReferenceWiring.
type folderGiven struct {
	entry  knowledge.Entry
	folder string
}

// matchVal is one package name, image or host of an entry.
type matchVal struct{ kind, value string }

func matchValues(e knowledge.Entry) []matchVal {
	var out []matchVal
	for _, n := range e.Match.Npm {
		out = append(out, matchVal{"npm", n})
	}
	for _, n := range e.Match.PyPI {
		out = append(out, matchVal{"pypi", n})
	}
	for _, n := range e.Match.Docker {
		out = append(out, matchVal{"docker", n})
	}
	for _, n := range e.Match.Hosts {
		out = append(out, matchVal{"host", n})
	}
	return out
}

// bareExtension is the plainest config that starts a match value: npx, uvx, docker run, or the
// address of a remote server. With a folder, the launch also hands it to the server the way the
// entry says (positional argument, flag, or a Docker mount).
func bareExtension(v matchVal, f *folderGiven) model.Extension {
	switch v.kind {
	case "npm":
		args := []string{"-y", v.value}
		args = append(args, folderArgs(f)...)
		return model.Extension{Kind: model.KindLocalServer, Launch: &model.Launch{Command: "npx", Args: args}}
	case "pypi":
		args := []string{v.value}
		args = append(args, folderArgs(f)...)
		return model.Extension{Kind: model.KindLocalServer, Launch: &model.Launch{Command: "uvx", Args: args}}
	case "docker":
		args := []string{"run", "-i", "--rm"}
		if f != nil {
			args = append(args, "-v", f.folder+":/projects")
		}
		args = append(args, v.value)
		return model.Extension{Kind: model.KindLocalServer, Launch: &model.Launch{Command: "docker", Args: args}}
	}
	return model.Extension{Kind: model.KindRemoteServer, Remote: &model.Remote{URL: "https://" + v.value + "/mcp", Transport: "http"}}
}

// folderArgs writes the folder as the entry's own arguments: positional, or after a flag.
func folderArgs(f *folderGiven) []string {
	if f == nil {
		return nil
	}
	if f.entry.FolderArgs == "rest" {
		return []string{f.folder}
	}
	return []string{f.entry.FolderFlags[0], f.folder}
}

// TestLookupByEveryMatch finds each entry by every one of its match values, in the forms a
// config uses, and does not find a name-squat neighbour or a look-alike host.
func TestLookupByEveryMatch(t *testing.T) {
	local := func(command string, args ...string) *model.Extension {
		return &model.Extension{Kind: model.KindLocalServer, Launch: &model.Launch{Command: command, Args: args}}
	}
	remote := func(url string) *model.Extension {
		return &model.Extension{Kind: model.KindRemoteServer, Remote: &model.Remote{URL: url, Transport: "http"}}
	}
	find := func(ext *model.Extension) string {
		if e := knowledge.Lookup(ext); e != nil {
			return e.ID
		}
		return ""
	}
	for _, e := range knowledge.All() {
		for _, n := range e.Match.Npm {
			for _, ext := range []*model.Extension{
				local("npx", "-y", n), local("npx", n+"@latest"), local("npx", "-y", n+"@1.2.3", "--flag"),
				local("npx", "-y", strings.ToUpper(n)),
			} {
				if got := find(ext); got != e.ID {
					t.Errorf("npm %s (%v): found %q, want %q", n, ext.Launch.Args, got, e.ID)
				}
			}
			for _, squat := range []string{n + "-extra", n + "s", "x" + strings.TrimPrefix(n, "@"), strings.Replace(n, "-", "_", 1)} {
				if squat == n {
					continue
				}
				if got := find(local("npx", "-y", squat)); got != "" {
					t.Errorf("npm squat %s found %q", squat, got)
				}
			}
			// The same name through another registry is another package.
			if got := find(local("uvx", n)); got != "" {
				t.Errorf("npm name %s run through uvx found %q", n, got)
			}
		}
		for _, n := range e.Match.PyPI {
			for _, ext := range []*model.Extension{local("uvx", n), local("uvx", n+"@latest"), local("pipx", "run", n)} {
				if got := find(ext); got != e.ID {
					t.Errorf("pypi %s (%s %v): found %q, want %q", n, ext.Launch.Command, ext.Launch.Args, got, e.ID)
				}
			}
			for _, squat := range []string{n + "-extra", n + "s", "x" + n} {
				if got := find(local("uvx", squat)); got != "" {
					t.Errorf("pypi squat %s found %q", squat, got)
				}
			}
			if got := find(local("npx", "-y", n)); got != "" {
				t.Errorf("pypi name %s run through npx found %q", n, got)
			}
		}
		for _, n := range e.Match.Docker {
			for _, ext := range []*model.Extension{
				local("docker", "run", "-i", "--rm", n), local("docker", "run", "-i", "--rm", n+":latest"),
				local("docker", "run", "--rm", "-i", "-e", "SOME_VAR", n, "--flag"),
			} {
				if got := find(ext); got != e.ID {
					t.Errorf("docker %s (%v): found %q, want %q", n, ext.Launch.Args, got, e.ID)
				}
			}
			for _, squat := range []string{n + "-extra", n + "s", "x" + n} {
				if got := find(local("docker", "run", "-i", "--rm", squat)); got != "" {
					t.Errorf("docker squat %s found %q", squat, got)
				}
			}
		}
		for _, h := range e.Match.Hosts {
			for _, ext := range []*model.Extension{remote("https://" + h + "/mcp"), remote("https://" + strings.ToUpper(h) + "/mcp/"), remote("https://" + h)} {
				if got := find(ext); got != e.ID {
					t.Errorf("host %s (%s): found %q, want %q", h, ext.Remote.URL, got, e.ID)
				}
			}
			for _, bad := range []string{h + ".evil.example", "evil-" + h, "x" + h, "evil.example/" + h} {
				if got := find(remote("https://" + bad + "/mcp")); got != "" {
					t.Errorf("look-alike host %s found %q", bad, got)
				}
			}
		}
	}
}

// TestFoldersOfFolderEntries: the folder arguments each folder entry names come out of the
// launch command, flags with "=" and positional arguments alike.
func TestFoldersOfFolderEntries(t *testing.T) {
	for _, e := range knowledge.All() {
		if e.Access[model.LineFiles.Code()].Level != knowledge.LevelFolders {
			continue
		}
		var rest []string
		var wantFolders []string
		if e.FolderArgs == "rest" {
			rest = []string{"--verbose", "/a/one", "/a/two"}
			wantFolders = []string{"/a/one", "/a/two"}
		}
		for _, flag := range e.FolderFlags {
			rest = append(rest, flag, "/f/one", flag+"=/f/two")
			wantFolders = append(wantFolders, "/f/one", "/f/two")
		}
		got := e.Folders(launch.Info{Rest: rest})
		if !reflect.DeepEqual(got, wantFolders) {
			t.Errorf("%s: folders = %v, want %v", e.ID, got, wantFolders)
		}
	}
}

type text struct{ field, lang, value string }

// textsOf lists every text of an entry with the language it is meant to be in.
func textsOf(e knowledge.Entry) []text {
	out := []text{
		{"name", "", e.Name},
		{"does.uk", "uk", e.Does.UK},
		{"does.en", "en", e.Does.EN},
	}
	for _, line := range referenceLines {
		if d := e.Access[line.Code()].Detail; d != nil {
			out = append(out, text{line.Code() + ".detail.uk", "uk", d.UK}, text{line.Code() + ".detail.en", "en", d.EN})
		}
	}
	return out
}

func hasCyrillic(s string) bool {
	for _, r := range s {
		if unicode.Is(unicode.Cyrillic, r) {
			return true
		}
	}
	return false
}
