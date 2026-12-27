package clients

import (
	"regexp"
	"strings"

	"go.yaml.in/yaml/v3"

	"github.com/gitua-dev/purrmit/internal/formats"
	"github.com/gitua-dev/purrmit/internal/model"
)

// What the settings files inside somebody's project share with the settings of an installed app.

// ProjectHookRecords reads a hook map of a settings file: one record per program, a handler that
// cannot be read included. unread is true when some of the map is no handler at all or the file
// holds more of them than are read: the app may run what is not among the records.
func ProjectHookRecords(events *formats.Node, base model.Extension) (recs []model.Extension, unread bool) {
	recs, capped := ownHookRecordsCapped(events, base)
	told := false
	for i := range recs {
		told = told || recs[i].Handler == model.HandlerUnread
	}
	return recs, capped || !told && hookMapUnread(events, false, nil)
}

// Frontmatter is the header of a text file of an app (a skill, a command, an agent) as a tree; nil
// when the file has none or it is not a mapping that can be read.
func Frontmatter(data []byte) *formats.Node {
	front, ok := frontmatterOf(data)
	if !ok {
		return nil
	}
	var doc yaml.Node
	if !decodeYAML([]byte(front), &doc) {
		// A description with a colon in it is no YAML and is common; the rest of the header counts.
		doc = yaml.Node{}
		if !decodeYAML([]byte(plainLine.ReplaceAllStringFunc(front, quotedLine)), &doc) {
			return nil
		}
	}
	budget := maxYAMLKeys * 8
	n := yamlNode(&doc, 0, &budget)
	if n == nil || n.Kind != formats.Object {
		return nil
	}
	return n
}

// plainLine is a line at the top of a header with a value that is written without quotes.
var plainLine = regexp.MustCompile(`(?m)^[A-Za-z_][\w-]*:[ \t]+[^\s"'\[{|>&*!#][^\r\n]*`)

func quotedLine(line string) string {
	key, value, _ := strings.Cut(line, ":")
	return key + ": '" + strings.ReplaceAll(strings.TrimSpace(value), "'", "''") + "'"
}

// startsKey is a key of a header that makes an app start something.
var startsKey = regexp.MustCompile(`(?m)^[ \t]*["']?(hooks|mcpServers|mcp-servers)["']?[ \t]*:`)

// FrontmatterUnread reports a header that Frontmatter gives nothing of and that may start
// something: it is over the limit, or it names hooks or servers and is no YAML that can be read.
func FrontmatterUnread(data []byte) bool {
	first, rest, found := strings.Cut(strings.TrimPrefix(string(data), "\ufeff"), "\n")
	if !found || strings.TrimRight(first, " \t\r") != "---" {
		return false
	}
	end := headerEnd.FindStringIndex(rest)
	if end == nil {
		return false
	}
	return end[0] > maxFrontmatterLen || Frontmatter(data) == nil && startsKey.MatchString(rest[:end[0]])
}

// headerEnd is the line that ends a header.
var headerEnd = regexp.MustCompile(`(?m)^(---|\.\.\.)[ \t\r]*$`)

// yamlNode turns a composed YAML value into a node of the shape JSON gives. An alias is followed
// within the same bounds, so a document that repeats itself stays small; past them it is nothing.
func yamlNode(n *yaml.Node, depth int, budget *int) *formats.Node {
	if n == nil || depth > formats.MaxDepth || *budget <= 0 {
		return nil
	}
	*budget--
	switch n.Kind {
	case yaml.DocumentNode:
		if len(n.Content) == 1 {
			return yamlNode(n.Content[0], depth+1, budget)
		}
	case yaml.AliasNode:
		return yamlNode(n.Alias, depth+1, budget)
	case yaml.MappingNode:
		out := &formats.Node{Kind: formats.Object}
		for i := 0; i+1 < len(n.Content); i += 2 {
			if v := yamlNode(n.Content[i+1], depth+1, budget); v != nil {
				out.Members = append(out.Members, formats.Member{Key: n.Content[i].Value, Value: v})
			}
		}
		return out
	case yaml.SequenceNode:
		out := &formats.Node{Kind: formats.Array}
		for _, c := range n.Content {
			if v := yamlNode(c, depth+1, budget); v != nil {
				out.Items = append(out.Items, v)
			}
		}
		return out
	case yaml.ScalarNode:
		switch n.ShortTag() {
		case "!!null":
			return &formats.Node{Kind: formats.Null}
		case "!!bool":
			return &formats.Node{Kind: formats.Bool, Bool: strings.EqualFold(n.Value, "true")}
		case "!!int", "!!float":
			return &formats.Node{Kind: formats.Number, Text: n.Value}
		}
		return &formats.Node{Kind: formats.String, Text: n.Value}
	}
	return nil
}

// frontmatterOf is the text between the "---" lines at the start of a file.
func frontmatterOf(data []byte) (string, bool) {
	text := strings.TrimPrefix(string(data), "\ufeff")
	first, rest, found := strings.Cut(text, "\n")
	if !found || strings.TrimRight(first, " \t\r") != "---" {
		return "", false
	}
	for off := 0; ; {
		line, _, more := strings.Cut(rest[off:], "\n")
		if t := strings.TrimRight(line, " \t\r"); t == "---" || t == "..." {
			return rest[:off], true
		}
		if !more || off+len(line)+1 > maxFrontmatterLen {
			return "", false
		}
		off += len(line) + 1
	}
}

// The readers of one entry of each app, for the files of the same app inside somebody's project.

// CodexServer reads one [mcp_servers.<name>] table of a Codex config.toml.
func CodexServer(name string, entry *formats.Node) (model.Extension, bool) {
	return codexServer(name, entry)
}

// CodexSkips names the handler types Codex does not run.
func CodexSkips(typ string) bool { return codexSkips(typ) }

// CursorRef reports a value of a Cursor file that points at a variable of the environment.
func CursorRef(value string) bool { return cursorRef.MatchString(value) }

// GeminiServer reads one entry of "mcpServers" of a Gemini CLI settings file.
func GeminiServer(name string, entry *formats.Node) (model.Extension, bool) {
	return geminiEntry(name, entry, geminiDollarRef.MatchString)
}

// AntigravityServer reads one entry of an Antigravity mcp_config.json.
func AntigravityServer(name string, entry *formats.Node) (model.Extension, bool) {
	return antigravityEntry(name, entry)
}

// AntigravityHookEvents is the hooks of an Antigravity hooks.json that are switched on, as one map
// of events.
func AntigravityHookEvents(root *formats.Node) *formats.Node {
	_, live := antigravityEventViews(antigravityDefaultTypes(root))
	return live
}

// OpenCodeServers walks the entries of the "mcp" object of an OpenCode config, in both of its
// shapes.
func OpenCodeServers(mcp *formats.Node, visit func(name string, entry *formats.Node)) {
	forEachOpenCodeServer(mcp, visit)
}

// OpenCodeServer reads one of them; ok is false for an entry OpenCode does not connect to (no
// known type).
func OpenCodeServer(name string, entry *formats.Node) (model.Extension, bool) {
	return openCodeEntry(name, entry)
}
