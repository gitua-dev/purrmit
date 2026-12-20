package formats

import (
	"bytes"
	"encoding/json"
	"errors"
	"reflect"
	"strings"
	"testing"
	"unicode/utf8"
)

func mustParse(t *testing.T, src string, f Format) *Doc {
	t.Helper()
	doc, err := Parse([]byte(src), f)
	if err != nil {
		t.Fatalf("Parse(%q): %v", src, err)
	}
	return doc
}

func TestJSONValuesAndPositions(t *testing.T) {
	src := "{\r\n  \"mcpServers\": {\r\n    \"fs\": {\"command\": \"npx\", \"args\": [\"-y\", \"pkg\", \"C:\\\\Users\\\\oleh\"], \"n\": -1.5e3, \"on\": true, \"x\": null}\r\n  }\r\n}\r\n"
	doc := mustParse(t, src, JSON)
	fs := doc.Root.Path("mcpServers", "fs")
	if cmd, _ := fs.Get("command").Str(); cmd != "npx" {
		t.Errorf("command = %q", cmd)
	}
	args, ok := fs.Get("args").Strings()
	if !ok || !reflect.DeepEqual(args, []string{"-y", "pkg", `C:\Users\oleh`}) {
		t.Errorf("args = %q, %v", args, ok)
	}
	if n := fs.Get("n"); n.Kind != Number || n.Text != "-1.5e3" {
		t.Errorf("number = %+v", n)
	}
	if !fs.Get("on").Bool || fs.Get("x").Kind != Null {
		t.Error("bool or null not read")
	}
	// Offsets point at the literal in the source, CRLF and all.
	for key, want := range map[string]string{"command": `"npx"`, "args": `["-y", "pkg", "C:\\Users\\oleh"]`, "n": "-1.5e3"} {
		n := fs.Get(key)
		if got := src[n.Start:n.End]; got != want {
			t.Errorf("source of %s = %q, want %q", key, got, want)
		}
	}
	m := doc.Root.Members[0]
	if got := src[m.KeyStart:m.KeyEnd]; got != `"mcpServers"` {
		t.Errorf("key source = %q", got)
	}
	if fs.Get("missing") != nil || fs.Path("command", "deeper") != nil {
		t.Error("missing keys must give nil")
	}
}

func TestJSONDuplicatesOrderAndBOM(t *testing.T) {
	doc := mustParse(t, "\xef\xbb\xbf{\"b\": 1, \"a\": 2, \"b\": 3}", JSON)
	if !doc.BOM {
		t.Error("BOM not noticed")
	}
	if got := doc.Root.Get("b").Text; got != "3" {
		t.Errorf("last duplicate must win, got %q", got)
	}
	var order []string
	doc.Root.Each(func(k string, v *Node) { order = append(order, k+"="+v.Text) })
	if !reflect.DeepEqual(order, []string{"a=2", "b=3"}) {
		t.Errorf("Each order = %v", order)
	}
	if got := string(doc.Source[doc.Root.Start:doc.Root.End]); !strings.HasPrefix(got, "{") {
		t.Errorf("root offsets must count the BOM: %q", got)
	}
}

func TestJSONStrings(t *testing.T) {
	tests := map[string]string{
		`"plain"`:                "plain",
		`"\u043a\u0456\u0442"`:   "кіт",
		`"\ud83d\udc08"`:         "🐈",
		`"a\"b\\c\/d\b\f\n\r\t"`: "a\"b\\c/d\b\f\n\r\t",
		`"\ud83d"`:               "\ufffd",
		`"\ud83dx"`:              "\ufffdx",
		`"\ud83d\u0041"`:         "\ufffdA",
		`"\udc08"`:               "\ufffd",
		"\"bad \xff utf8\"":      "bad \ufffd utf8",
		`"\u001b[31m"`:           "\x1b[31m",
		`""`:                     "",
	}
	for src, want := range tests {
		doc, err := Parse([]byte(src), JSON)
		if err != nil {
			t.Errorf("Parse(%s): %v", src, err)
			continue
		}
		if doc.Root.Text != want {
			t.Errorf("Parse(%s) = %q, want %q", src, doc.Root.Text, want)
		}
	}
}

func TestJSONErrorsCarryTheLine(t *testing.T) {
	tests := []struct {
		src  string
		line int
	}{
		{"", 1},
		{"   \n\n", 3},
		{"{\n  \"a\": 1,\n  \"b\": \n}", 4},
		{"{\n  \"a\": 1,\n}", 3},
		{"{\"a\": 1} x", 1},
		{"{\"a\": 01}", 1},
		{"{\"a\": \"line\nbreak\"}", 1},
		{"[1, 2", 1},
		{"{\"a\" 1}", 1},
		{"{a: 1}", 1},
		{"{\"a\": tru}", 1},
		{"{\"a\": \"\\x\"}", 1},
		{"{\"a\": \"\\u12\"}", 1},
		{"{\"a\": 1 // comment\n}", 1},
		{"{\"a\": -}", 1},
		{"{\"a\": 1.}", 1},
		{"{\"a\": 1e}", 1},
		{"\"open", 1},
	}
	for _, tt := range tests {
		_, err := Parse([]byte(tt.src), JSON)
		var se *SyntaxError
		if !errors.As(err, &se) {
			t.Errorf("Parse(%q): err = %v, want a SyntaxError", tt.src, err)
			continue
		}
		if se.Line != tt.line {
			t.Errorf("Parse(%q): line %d, want %d (%v)", tt.src, se.Line, tt.line, se)
		}
	}
}

func TestJSONC(t *testing.T) {
	src := `// user servers
{
  /* block
     comment */
  "servers": {
    "fs": { "command": "npx", "args": ["-y", "pkg",], }, // trailing commas
  },
  "inputs": [],
}
`
	doc := mustParse(t, src, JSONC)
	if cmd, _ := doc.Root.Path("servers", "fs", "command").Str(); cmd != "npx" {
		t.Errorf("command = %q", cmd)
	}
	if args, _ := doc.Root.Path("servers", "fs", "args").Strings(); len(args) != 2 {
		t.Errorf("args = %q", args)
	}
	if _, err := Parse([]byte(src), JSON); err == nil {
		t.Error("strict JSON must reject comments")
	}
	for _, bad := range []string{"{,}", "[,]", "{\"a\":1,,}", "/* open", "{\"a\": 1} /"} {
		if _, err := Parse([]byte(bad), JSONC); err == nil {
			t.Errorf("JSONC accepted %q", bad)
		}
	}
	if doc := mustParse(t, "{} // tail", JSONC); doc.Root.Kind != Object {
		t.Error("trailing line comment without a newline")
	}
}

func TestDepthLimit(t *testing.T) {
	deep := strings.Repeat("[", MaxDepth+1) + strings.Repeat("]", MaxDepth+1)
	if _, err := Parse([]byte(deep), JSON); err == nil {
		t.Error("JSON nesting above the limit must fail")
	}
	ok := strings.Repeat("[", MaxDepth) + strings.Repeat("]", MaxDepth)
	if _, err := Parse([]byte(ok), JSON); err != nil {
		t.Errorf("JSON nesting at the limit: %v", err)
	}
	tomlDeep := "a = " + strings.Repeat("[", MaxDepth+2) + strings.Repeat("]", MaxDepth+2)
	if _, err := Parse([]byte(tomlDeep), TOML); err == nil {
		t.Error("TOML nesting above the limit must fail")
	}
}

const codexSample = `# Codex configuration
model = "gpt-5"

[mcp_servers.context7]
command = "npx"
args = ["-y", "@upstash/context7-mcp"] # pinned later
enabled = false
startup_timeout_sec = 20

[mcp_servers.context7.env]
MY_ENV_VAR = "MY_ENV_VALUE"

[mcp_servers.figma]
url = "https://mcp.figma.com/mcp"
bearer_token_env_var = "FIGMA_OAUTH_TOKEN"
http_headers = { "X-Figma-Region" = "us-east-1" }

[mcp_servers."dotted.name"]
command = 'C:\tools\server.exe'

[[hooks]]
event = "stop"
[[hooks]]
event = "start"
`

func TestTOML(t *testing.T) {
	doc := mustParse(t, codexSample, TOML)
	servers := doc.Root.Get("mcp_servers")
	var names []string
	servers.Each(func(k string, _ *Node) { names = append(names, k) })
	if !reflect.DeepEqual(names, []string{"context7", "figma", "dotted.name"}) {
		t.Errorf("tables in file order = %v", names)
	}
	c7 := servers.Get("context7")
	if args, _ := c7.Get("args").Strings(); !reflect.DeepEqual(args, []string{"-y", "@upstash/context7-mcp"}) {
		t.Errorf("args = %q", args)
	}
	if en := c7.Get("enabled"); en.Kind != Bool || en.Bool {
		t.Errorf("enabled = %+v", en)
	}
	if got := codexSample[c7.Get("enabled").Start:c7.Get("enabled").End]; got != "false" {
		t.Errorf("source of enabled = %q", got)
	}
	if n := c7.Get("startup_timeout_sec"); n.Kind != Number || n.Text != "20" {
		t.Errorf("number = %+v", n)
	}
	if v, _ := c7.Path("env", "MY_ENV_VAR").Str(); v != "MY_ENV_VALUE" {
		t.Errorf("sub-table value = %q", v)
	}
	if v, _ := servers.Path("figma", "http_headers", "X-Figma-Region").Str(); v != "us-east-1" {
		t.Errorf("inline table value = %q", v)
	}
	if v, _ := servers.Path("dotted.name", "command").Str(); v != `C:\tools\server.exe` {
		t.Errorf("literal string = %q", v)
	}
	hooks := doc.Root.Get("hooks")
	if hooks.Kind != Array || len(hooks.Items) != 2 {
		t.Fatalf("array of tables = %+v", hooks)
	}
	if v, _ := hooks.Items[1].Get("event").Str(); v != "start" {
		t.Errorf("second array table = %q", v)
	}
}

func TestTOMLErrors(t *testing.T) {
	tests := []struct {
		src  string
		line int
	}{
		{"a = 1\nb = \n", 2},
		{"[t]\na = 1\na = 2\n", 3},
		{"a = 1\n[a]\nb = 2\n", 2},
		{"x = \"open\n", 1},
	}
	for _, tt := range tests {
		_, err := Parse([]byte(tt.src), TOML)
		var se *SyntaxError
		if !errors.As(err, &se) {
			t.Errorf("Parse(%q): err = %v, want a SyntaxError", tt.src, err)
			continue
		}
		if se.Line != tt.line {
			t.Errorf("Parse(%q): line %d, want %d (%v)", tt.src, se.Line, tt.line, se)
		}
	}
	doc := mustParse(t, "\xef\xbb\xbfa = \"b\"\r\n", TOML)
	a := doc.Root.Get("a")
	if !doc.BOM || string(doc.Source[a.Start:a.End]) != `"b"` {
		t.Errorf("BOM handling: %+v", a)
	}
	if doc := mustParse(t, "", TOML); len(doc.Root.Members) != 0 {
		t.Error("an empty TOML file is an empty table")
	}
}

// toAny converts a tree to the shape encoding/json produces with UseNumber.
func toAny(n *Node) any {
	switch n.Kind {
	case Null:
		return nil
	case Bool:
		return n.Bool
	case Number:
		return json.Number(n.Text)
	case String:
		return n.Text
	case Array:
		out := make([]any, 0, len(n.Items))
		for _, it := range n.Items {
			out = append(out, toAny(it))
		}
		return out
	default:
		out := map[string]any{}
		for _, m := range n.Members {
			out[m.Key] = toAny(m.Value)
		}
		return out
	}
}

func checkPositions(t *testing.T, doc *Doc, n *Node) {
	t.Helper()
	if n.Start < 0 || n.End < n.Start || n.End > len(doc.Source) {
		t.Fatalf("node offsets out of range: %d..%d of %d", n.Start, n.End, len(doc.Source))
	}
	for _, it := range n.Items {
		checkPositions(t, doc, it)
	}
	for _, m := range n.Members {
		if m.KeyStart < 0 || m.KeyEnd < m.KeyStart || m.KeyEnd > len(doc.Source) {
			t.Fatalf("key offsets out of range: %d..%d", m.KeyStart, m.KeyEnd)
		}
		checkPositions(t, doc, m.Value)
	}
}

// FuzzJSON compares the strict JSON reader with encoding/json: both must accept or reject the
// same inputs and agree on the value.
func FuzzJSON(f *testing.F) {
	for _, seed := range []string{
		`{"mcpServers":{"fs":{"command":"npx","args":["-y","pkg"],"env":{"K":"v"}}}}`,
		`[1, -0, 1.5e+3, true, false, null, "\ud83d\udc08", "\u0000"]`, `{"a":{"a":{"a":[]}}}`,
		"\xef\xbb\xbf{}", `{"a":1,"a":2}`, `"\ud83d"`, "{\"a\":\"\xff\"}", `[`, `{"a"}`, ``, `01`,
		`// c` + "\n{}", `{"a":1,}`, `"\`, `[1e999]`, ` `, `nul`, `"\u00e9\ud83d\u0041"`,
	} {
		f.Add([]byte(seed))
	}
	f.Fuzz(func(t *testing.T, data []byte) {
		doc, err := Parse(data, JSON)
		if _, jerr := Parse(data, JSONC); err == nil && jerr != nil {
			t.Fatalf("JSONC rejects what JSON accepts: %q: %v", data, jerr)
		}
		body := bytes.TrimPrefix(data, bom)
		dec := json.NewDecoder(bytes.NewReader(body))
		dec.UseNumber()
		var want any
		stdErr := dec.Decode(&want)
		if stdErr == nil && dec.More() {
			stdErr = errors.New("trailing data")
		}
		if stdErr == nil {
			// Decode stops after the first value; anything but white space after it is an error.
			rest, _ := readAll(dec)
			if strings.TrimSpace(rest) != "" {
				stdErr = errors.New("trailing data")
			}
		}
		if err != nil {
			var se *SyntaxError
			if !errors.As(err, &se) {
				t.Fatalf("error is not a SyntaxError: %v", err)
			}
			if stdErr == nil && se.Msg != "nesting is too deep" {
				t.Fatalf("rejected valid JSON %q: %v", data, err)
			}
			return
		}
		if stdErr != nil {
			t.Fatalf("accepted %q, encoding/json says: %v", data, stdErr)
		}
		checkPositions(t, doc, doc.Root)
		if utf8.Valid(data) {
			if got := toAny(doc.Root); !reflect.DeepEqual(got, want) {
				t.Fatalf("value differs for %q:\n got %#v\nwant %#v", data, got, want)
			}
		}
	})
}

func readAll(dec *json.Decoder) (string, error) {
	var b strings.Builder
	buf := make([]byte, 512)
	r := dec.Buffered()
	for {
		n, err := r.Read(buf)
		b.Write(buf[:n])
		if err != nil {
			return b.String(), nil
		}
	}
}

func FuzzJSONC(f *testing.F) {
	for _, seed := range []string{
		"// c\n{\"servers\": {\"a\": {\"command\": \"x\",},},}", "/* a */ [1, /* b */ 2,]", "/*", "//",
		"{\"a\": \"// not a comment\"}", "[1,,2]", "{/**/}", "/", "/*/", "[//\n]",
	} {
		f.Add([]byte(seed))
	}
	f.Fuzz(func(t *testing.T, data []byte) {
		doc, err := Parse(data, JSONC)
		if err != nil {
			var se *SyntaxError
			if !errors.As(err, &se) || se.Line < 1 {
				t.Fatalf("bad error for %q: %v", data, err)
			}
			return
		}
		checkPositions(t, doc, doc.Root)
	})
}

func FuzzTOML(f *testing.F) {
	for _, seed := range []string{
		codexSample, "a.b.c = 1\n[a.d]\ne = [1, [2, {f = 3}]]", "[[a]]\n[[a.b]]\nc = 1\n[[a]]",
		"a = 1\n[a]", "[a]\n[a]", "a = {b = 1}\n[a.c]", "\xef\xbb\xbfa = 1", "a = 1979-05-27T07:32:00Z",
		"a = '''\nmulti\n'''", "\"\" = 1", "a = [", "[", "a = \"\\u00e9\"", "[[a]]\n[a]", "a.b = 1\na = 2",
	} {
		f.Add([]byte(seed))
	}
	f.Fuzz(func(t *testing.T, data []byte) {
		doc, err := Parse(data, TOML)
		if err != nil {
			var se *SyntaxError
			if !errors.As(err, &se) {
				t.Fatalf("error is not a SyntaxError: %v", err)
			}
			return
		}
		if doc.Root == nil || doc.Root.Kind != Object {
			t.Fatalf("no root table for %q", data)
		}
		checkPositions(t, doc, doc.Root)
	})
}

// The writer finds tables by their headers: every TOML table says how it was written, and a
// table with a header knows where the header is.
func TestTOMLTableForms(t *testing.T) {
	src := "\ufeffx.y = 1\n[a.b]\nc = { d = 1 }\n[[e]]\nf = 1\n  [ \"g h\" ]\n[a]\n"
	doc, err := Parse([]byte(src), TOML)
	if err != nil {
		t.Fatal(err)
	}
	header := func(n *Node, line string) {
		t.Helper()
		if n.Form != FormHeader {
			t.Fatalf("form %d, want header", n.Form)
		}
		if got := src[n.HeaderAt:]; !strings.HasPrefix(got, line) {
			t.Errorf("header at %q, want %q", got[:min(len(got), 10)], line)
		}
	}
	if f := doc.Root.Get("x").Form; f != FormDotted {
		t.Errorf("x: form %d, want dotted", f)
	}
	header(doc.Root.Get("a"), "a]")
	header(doc.Root.Path("a", "b"), "a.b]")
	if f := doc.Root.Path("a", "b", "c").Form; f != FormInline {
		t.Errorf("c: form %d, want inline", f)
	}
	e := doc.Root.Get("e")
	if e.Form != FormHeader || len(e.Items) != 1 {
		t.Fatalf("e: %+v", e)
	}
	header(e.Items[0], "e]]")
	header(doc.Root.Get("g h"), "\"g h\"")
	implicit, err := Parse([]byte("[p.q]\n"), TOML)
	if err != nil {
		t.Fatal(err)
	}
	if f := implicit.Root.Get("p").Form; f != FormImplicit {
		t.Errorf("p: form %d, want implicit", f)
	}
}
