package writer

import (
	"testing"

	"github.com/gitua-dev/purrmit/internal/formats"
)

const codexConfig = `model = "o3"

# servers
[mcp_servers.a]
command = "npx"
args = ["-y", "a"]

[mcp_servers.a.env]
TOKEN = "t"

# the second one
[mcp_servers.b]
command = "b"

[plugins."p@m"]
enabled = true
`

func TestTOMLSetArray(t *testing.T) {
	runEditCases(t, []editCase{
		{
			name: "one line", format: formats.TOML,
			in:    "[mcp_servers.a]\ncommand = \"npx\"\nargs = [\"-y\", \"fs\", \"/home/u\"] # wide\n",
			edits: []Edit{Set(Keys("mcp_servers", "a", "args"), Strings("-y", "fs", "/home/u/Notes"))},
			want:  "[mcp_servers.a]\ncommand = \"npx\"\nargs = [\"-y\", \"fs\", \"/home/u/Notes\"] # wide\n",
		},
		{
			name: "several lines with comments, brackets in strings, CRLF", format: formats.TOML,
			in:    "[s.a]\r\nargs = [\r\n  \"-y\", # first\r\n  'C:\\x]', \"a#b\",\r\n  \"\"\"q]\"\"\",\r\n]\r\nenv = { K = \"v\" }\r\n",
			edits: []Edit{Set(Keys("s", "a", "args"), Strings("-y", "D:\\n"))},
			want:  "[s.a]\r\nargs = [\"-y\", \"D:\\\\n\"]\r\nenv = { K = \"v\" }\r\n",
		},
		{
			name: "quoted key", format: formats.TOML,
			in:    "[s]\n\"args\" = [\"x\"]\n",
			edits: []Edit{Set(Keys("s", "args"), Strings("y"))},
			want:  "[s]\n\"args\" = [\"y\"]\n",
		},
		{
			name: "an array of tables is not set", format: formats.TOML,
			in:    "[[s]]\nx = 1\n",
			edits: []Edit{Set(Keys("s"), Strings("y"))},
			err:   ErrUnsafe,
		},
		{
			name: "an array of numbers is not written", format: formats.TOML,
			in:    "a = [\"x\"]\n",
			edits: []Edit{Set(Keys("a"), &Value{node: &formats.Node{Kind: formats.Array, Items: []*formats.Node{{Kind: formats.Number, Text: "1"}}}})},
			err:   ErrUnsafe,
		},
	})
}

func TestTOMLDelete(t *testing.T) {
	runEditCases(t, []editCase{
		{
			name: "table with its sub-table", format: formats.TOML,
			in:      codexConfig,
			edits:   []Edit{Delete(Keys("mcp_servers", "a"))},
			want:    "model = \"o3\"\n\n# servers\n# the second one\n[mcp_servers.b]\ncommand = \"b\"\n\n[plugins.\"p@m\"]\nenabled = true\n",
			removed: "[mcp_servers.a]\ncommand = \"npx\"\nargs = [\"-y\", \"a\"]\n\n[mcp_servers.a.env]\nTOKEN = \"t\"\n\n",
		},
		{
			name: "last table takes the blank lines above it", format: formats.TOML,
			in:    codexConfig,
			edits: []Edit{Delete(Keys("plugins", "p@m"))},
			want:  "model = \"o3\"\n\n# servers\n[mcp_servers.a]\ncommand = \"npx\"\nargs = [\"-y\", \"a\"]\n\n[mcp_servers.a.env]\nTOKEN = \"t\"\n\n# the second one\n[mcp_servers.b]\ncommand = \"b\"\n",
		},
		{
			name: "sub-tables written apart", format: formats.TOML,
			in:    "[s.a]\nx = 1\n\n[s.b]\nx = 2\n\n[s.a.env]\nK = \"v\"\n",
			edits: []Edit{Delete(Keys("s", "a"))},
			want:  "[s.b]\nx = 2\n",
		},
		{
			name: "only table under an implicit parent", format: formats.TOML,
			in:    "model = \"x\"\n\n[mcp_servers.a]\ncommand = \"a\"\n",
			edits: []Edit{Delete(Keys("mcp_servers", "a"))},
			want:  "model = \"x\"\n",
		},
		{
			name: "one line key", format: formats.TOML,
			in:      "[mcp_servers.a]\nenabled = false # off\ncommand = \"a\"\n",
			edits:   []Edit{Delete(Keys("mcp_servers", "a", "enabled"))},
			want:    "[mcp_servers.a]\ncommand = \"a\"\n",
			removed: "enabled = false # off\n",
		},
		{
			name: "array of tables item", format: formats.TOML,
			in:    "[[skills.config]]\npath = \"/a\"\nenabled = false\n\n[[skills.config]]\npath = \"/b\"\nenabled = false\n",
			edits: []Edit{Delete(Path{K("skills"), K("config"), I(0)})},
			want:  "[[skills.config]]\npath = \"/b\"\nenabled = false\n",
		},
		{
			name: "last array item", format: formats.TOML,
			in:    "x = 1\n\n[[skills.config]]\npath = \"/a\"\nenabled = false\n",
			edits: []Edit{Delete(Path{K("skills"), K("config"), I(0)})},
			want:  "x = 1\n",
		},
		{
			name: "CRLF and BOM", format: formats.TOML,
			in:    "\ufeff[a]\r\nx = 1\r\n\r\n[b]\r\ny = 2\r\n",
			edits: []Edit{Delete(Keys("a"))},
			want:  "\ufeff[b]\r\ny = 2\r\n",
		},
		{
			name: "inline entry refused", format: formats.TOML,
			in:    "[mcp_servers]\na = { command = \"a\" }\n",
			edits: []Edit{Delete(Keys("mcp_servers", "a"))},
			err:   ErrUnsafe,
		},
		{
			name: "dotted entry refused", format: formats.TOML,
			in:    "[mcp_servers]\na.command = \"a\"\n",
			edits: []Edit{Delete(Keys("mcp_servers", "a"))},
			err:   ErrUnsafe,
		},
		{
			name: "dotted key line refused", format: formats.TOML,
			in:    "[mcp_servers]\na.enabled = true\n",
			edits: []Edit{Delete(Keys("mcp_servers", "a", "enabled"))},
			err:   ErrUnsafe,
		},
		{
			name: "missing", format: formats.TOML,
			in:    codexConfig,
			edits: []Edit{Delete(Keys("mcp_servers", "zzz"))},
			err:   ErrNotFound,
		},
	})
}

func TestTOMLSetAndAppend(t *testing.T) {
	runEditCases(t, []editCase{
		{
			name: "flip a switch", format: formats.TOML,
			in:    codexConfig,
			edits: []Edit{Set(Keys("plugins", "p@m", "enabled"), Bool(false))},
			want:  codexConfig[:len(codexConfig)-len("true\n")] + "false\n",
		},
		{
			name: "insert under the header", format: formats.TOML,
			in:    "[mcp_servers.b] # mine\ncommand = \"b\"\n",
			edits: []Edit{Set(Keys("mcp_servers", "b", "enabled"), Bool(false))},
			want:  "[mcp_servers.b] # mine\nenabled = false\ncommand = \"b\"\n",
		},
		{
			name: "insert in an array item", format: formats.TOML,
			in:    "[[skills.config]]\npath = \"/a\"\n",
			edits: []Edit{Set(Path{K("skills"), K("config"), I(0), K("enabled")}, Bool(false))},
			want:  "[[skills.config]]\nenabled = false\npath = \"/a\"\n",
		},
		{
			name: "new table for a missing one", format: formats.TOML,
			in:    "model = \"x\"\n",
			edits: []Edit{Set(Keys("hooks", "state", `C:\Users\a\.codex\hooks.json:pre_tool_use:0:0`, "enabled"), Bool(false))},
			want:  "model = \"x\"\n\n[hooks.state.\"C:\\\\Users\\\\a\\\\.codex\\\\hooks.json:pre_tool_use:0:0\"]\nenabled = false\n",
		},
		{
			name: "new table for an implicit one", format: formats.TOML,
			in:    "[mcp_servers.a.env]\nK = \"v\"",
			edits: []Edit{Set(Keys("mcp_servers", "a", "enabled"), Bool(false))},
			want:  "[mcp_servers.a.env]\nK = \"v\"\n\n[mcp_servers.a]\nenabled = false\n",
		},
		{
			name: "root key", format: formats.TOML,
			in:    "\ufeff[a]\nx = 1\n",
			edits: []Edit{Set(Keys("model"), String("o3"))},
			want:  "\ufeffmodel = \"o3\"\n[a]\nx = 1\n",
		},
		{
			name: "new empty file", format: formats.TOML,
			in:    "<none>",
			edits: []Edit{Set(Keys("plugins", "p@m", "enabled"), Bool(false))},
			want:  "[plugins.\"p@m\"]\nenabled = false\n",
		},
		{
			name: "append an array item block", format: formats.TOML,
			in:    "model = \"x\"\r\n",
			edits: []Edit{AppendText("[[skills.config]]\npath = \"/s/a\"\nenabled = false\n")},
			want:  "model = \"x\"\r\n\r\n[[skills.config]]\r\npath = \"/s/a\"\r\nenabled = false\r\n",
		},
		{
			name: "append to an existing array of tables", format: formats.TOML,
			in:    "[[skills.config]]\npath = \"/a\"\nenabled = false\n",
			edits: []Edit{AppendText("[[skills.config]]\npath = \"/b\"\nenabled = false\n")},
			want:  "[[skills.config]]\npath = \"/a\"\nenabled = false\n\n[[skills.config]]\npath = \"/b\"\nenabled = false\n",
		},
		{
			name: "append redefining a table refused", format: formats.TOML,
			in:    "[mcp_servers.a]\ncommand = \"a\"\n",
			edits: []Edit{AppendText("[mcp_servers.a]\ncommand = \"b\"\n")},
			err:   ErrUnsafe,
		},
		{
			name: "set inside an inline table refused", format: formats.TOML,
			in:    "[mcp_servers]\na = { command = \"a\" }\n",
			edits: []Edit{Set(Keys("mcp_servers", "a", "enabled"), Bool(false))},
			err:   ErrUnsafe,
		},
		{
			name: "string with DEL", format: formats.TOML,
			in:    "[a]\n",
			edits: []Edit{Set(Keys("a", "s"), String("x\x7fy"))},
			want:  "[a]\ns = \"x\\u007fy\"\n",
		},
	})
}

// A table taken out comes back from its copy: delete then append the removed text gives the
// same tree (the table moves to the end of the file).
func TestTOMLDeleteRestoreRoundTrip(t *testing.T) {
	p, err := Make("/x", formats.TOML, []byte(codexConfig), Delete(Keys("mcp_servers", "a")))
	if err != nil {
		t.Fatal(err)
	}
	back, err := Make("/x", formats.TOML, p.After, AppendText(p.Removed[0]))
	if err != nil {
		t.Fatal(err)
	}
	orig, _ := formats.Parse([]byte(codexConfig), formats.TOML)
	got, err := formats.Parse(back.After, formats.TOML)
	if err != nil {
		t.Fatal(err)
	}
	if at, ok := equal(orig.Root, got.Root, ""); !ok {
		t.Errorf("round trip differs at %s:\n%s", at, back.After)
	}
}
