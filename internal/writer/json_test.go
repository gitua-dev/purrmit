package writer

import (
	"bytes"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/gitua-dev/purrmit/internal/formats"
)

type editCase struct {
	name    string
	format  formats.Format
	in      string
	edits   []Edit
	want    string
	removed string // text the first edit took out, when it deletes
	err     error
}

func runEditCases(t *testing.T, cases []editCase) {
	t.Helper()
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			var before []byte
			if c.in != "<none>" {
				before = []byte(c.in)
			}
			p, err := Make("/x", c.format, before, c.edits...)
			if c.err != nil {
				if !errors.Is(err, c.err) {
					t.Fatalf("err = %v, want %v", err, c.err)
				}
				if errors.Is(err, errVerify) {
					t.Fatalf("refused by verification, not by the splicer: %v", err)
				}
				return
			}
			if err != nil {
				t.Fatalf("Make: %v", err)
			}
			if got := string(p.After); got != c.want {
				t.Errorf("result:\n%s\nwant:\n%s", show(got), show(c.want))
			}
			if c.removed != "" && p.Removed[0] != c.removed {
				t.Errorf("removed %q, want %q", p.Removed[0], c.removed)
			}
		})
	}
}

func show(s string) string {
	return strings.NewReplacer("\r", `\r`, "\t", `\t`).Replace(s)
}

func TestJSONDelete(t *testing.T) {
	runEditCases(t, []editCase{
		{
			name: "middle member", format: formats.JSON,
			in:      "{\n  \"a\": 1,\n  \"b\": {\n    \"x\": [1, 2]\n  },\n  \"c\": 3\n}\n",
			edits:   []Edit{Delete(Keys("b"))},
			want:    "{\n  \"a\": 1,\n  \"c\": 3\n}\n",
			removed: "{\n    \"x\": [1, 2]\n  }",
		},
		{
			name: "last member takes the comma before", format: formats.JSON,
			in:    "{\n  \"a\": 1,\n  \"b\": 2\n}\n",
			edits: []Edit{Delete(Keys("b"))},
			want:  "{\n  \"a\": 1\n}\n",
		},
		{
			name: "only member", format: formats.JSON,
			in:    "{\n  \"mcpServers\": {\n    \"x\": {\"command\": \"a\"}\n  }\n}\n",
			edits: []Edit{Delete(Keys("mcpServers", "x"))},
			want:  "{\n  \"mcpServers\": {}\n}\n",
		},
		{
			name: "first of two", format: formats.JSON,
			in:    "{\n  \"a\": 1,\n  \"b\": 2\n}\n",
			edits: []Edit{Delete(Keys("a"))},
			want:  "{\n  \"b\": 2\n}\n",
		},
		{
			name: "CRLF and BOM", format: formats.JSON,
			in:    "\ufeff{\r\n  \"a\": 1,\r\n  \"b\": 2,\r\n  \"c\": 3\r\n}\r\n",
			edits: []Edit{Delete(Keys("b"))},
			want:  "\ufeff{\r\n  \"a\": 1,\r\n  \"c\": 3\r\n}\r\n",
		},
		{
			name: "one line object", format: formats.JSON,
			in:    `{"a": 1, "b": 2, "c": 3}`,
			edits: []Edit{Delete(Keys("b"))},
			want:  `{"a": 1, "c": 3}`,
		},
		{
			name: "one line, last", format: formats.JSON,
			in:    `{"a": 1, "b": 2}`,
			edits: []Edit{Delete(Keys("b"))},
			want:  `{"a": 1}`,
		},
		{
			name: "array item", format: formats.JSON,
			in:    "{\"x\": [\"a\", \"b\", \"c\"]}",
			edits: []Edit{Delete(Path{K("x"), I(1)})},
			want:  "{\"x\": [\"a\", \"c\"]}",
		},
		{
			name: "JSONC comment on the line goes with it, others stay", format: formats.JSONC,
			in:    "{\n  // servers\n  \"a\": 1, // first\n  \"b\": 2, // second\n  \"c\": 3 /* last */\n}\n",
			edits: []Edit{Delete(Keys("b"))},
			want:  "{\n  // servers\n  \"a\": 1, // first\n  \"c\": 3 /* last */\n}\n",
		},
		{
			name: "JSONC last member keeps the previous line's comment", format: formats.JSONC,
			in:    "{\n  \"a\": 1, // first\n  \"b\": 2\n}\n",
			edits: []Edit{Delete(Keys("b"))},
			want:  "{\n  \"a\": 1 // first\n}\n",
		},
		{
			name: "JSONC trailing comma kept", format: formats.JSONC,
			in:    "{\n  \"a\": 1,\n  \"b\": 2,\n  \"c\": 3,\n}\n",
			edits: []Edit{Delete(Keys("c"))},
			want:  "{\n  \"a\": 1,\n  \"b\": 2,\n}\n",
		},
		{
			name: "several items of one array", format: formats.JSON,
			in: "{\n  \"hooks\": [\n    {\"a\": 1},\n    {\"b\": 2},\n    {\"c\": 3},\n    {\"d\": 4}\n  ]\n}\n",
			edits: []Edit{
				Delete(Path{K("hooks"), I(0)}), Delete(Path{K("hooks"), I(2)}), Delete(Path{K("hooks"), I(3)}),
			},
			want: "{\n  \"hooks\": [\n    {\"b\": 2}\n  ]\n}\n",
		},
		{
			name: "every item", format: formats.JSON,
			in:    "{\"x\": [\n  1,\n  2\n]}",
			edits: []Edit{Delete(Path{K("x"), I(0)}), Delete(Path{K("x"), I(1)})},
			want:  "{\"x\": []}",
		},
		{
			name: "Cyrillic key", format: formats.JSON,
			in:    "{\n  \"сервер\": {\"command\": \"а\"},\n  \"b\": 2\n}\n",
			edits: []Edit{Delete(Keys("сервер"))},
			want:  "{\n  \"b\": 2\n}\n",
		},
		{
			name: "duplicate target refused", format: formats.JSON,
			in:    `{"a": 1, "a": 2}`,
			edits: []Edit{Delete(Keys("a"))},
			err:   ErrUnsafe,
		},
		{
			name: "duplicate on the way refused", format: formats.JSON,
			in:    `{"m": {"a": 1}, "m": {"a": 2}}`,
			edits: []Edit{Delete(Keys("m", "a"))},
			err:   ErrUnsafe,
		},
		{
			name: "missing", format: formats.JSON,
			in:    `{"a": 1}`,
			edits: []Edit{Delete(Keys("b"))},
			err:   ErrNotFound,
		},
		{
			name: "deleted twice", format: formats.JSON,
			in:    `{"a": 1, "b": 2}`,
			edits: []Edit{Delete(Keys("a")), Delete(Keys("a"))},
			err:   ErrUnsafe,
		},
	})
}

func TestJSONSetAndAppend(t *testing.T) {
	runEditCases(t, []editCase{
		{
			name: "set scalar", format: formats.JSON,
			in:    "{\n  \"enabledPlugins\": {\n    \"a@m\": true\n  }\n}\n",
			edits: []Edit{Set(Keys("enabledPlugins", "a@m"), Bool(false))},
			want:  "{\n  \"enabledPlugins\": {\n    \"a@m\": false\n  }\n}\n",
		},
		{
			name: "insert at the end", format: formats.JSON,
			in:    "{\n  \"enabledPlugins\": {\n    \"a@m\": true\n  }\n}\n",
			edits: []Edit{Set(Keys("enabledPlugins", "b@m"), Bool(false))},
			want:  "{\n  \"enabledPlugins\": {\n    \"a@m\": true,\n    \"b@m\": false\n  }\n}\n",
		},
		{
			name: "insert with missing parents", format: formats.JSON,
			in:    "{\n\t\"model\": \"x\"\n}\n",
			edits: []Edit{Set(Keys("enabledPlugins", "b@m"), Bool(false))},
			want:  "{\n\t\"model\": \"x\",\n\t\"enabledPlugins\": {\n\t\t\"b@m\": false\n\t}\n}\n",
		},
		{
			name: "insert into an empty root", format: formats.JSON,
			in:    "{}",
			edits: []Edit{Set(Keys("a"), String("б"))},
			want:  "{\n  \"a\": \"б\"\n}",
		},
		{
			name: "new file", format: formats.JSON,
			in:    "<none>",
			edits: []Edit{Append(Keys("disabledMcpjsonServers"), String("x"))},
			want:  "{\n  \"disabledMcpjsonServers\": [\n    \"x\"\n  ]\n}\n",
		},
		{
			name: "append to an existing array", format: formats.JSON,
			in:    "{\n  \"disabledMcpjsonServers\": [\n    \"a\"\n  ]\n}\n",
			edits: []Edit{Append(Keys("disabledMcpjsonServers"), String("x"))},
			want:  "{\n  \"disabledMcpjsonServers\": [\n    \"a\",\n    \"x\"\n  ]\n}\n",
		},
		{
			name: "append to an empty array", format: formats.JSON,
			in:    "{\n  \"d\": []\n}\n",
			edits: []Edit{Append(Keys("d"), String("x"))},
			want:  "{\n  \"d\": [\n    \"x\"\n  ]\n}\n",
		},
		{
			name: "append to a one line array", format: formats.JSON,
			in:    `{"d": ["a"]}`,
			edits: []Edit{Append(Keys("d"), String("x"))},
			want:  `{"d": ["a", "x"]}`,
		},
		{
			name: "insert after a commented last member", format: formats.JSONC,
			in:    "{\n  \"a\": 1 // keep\n}\n",
			edits: []Edit{Set(Keys("b"), Bool(true))},
			want:  "{\n  \"a\": 1, // keep\n  \"b\": true\n}\n",
		},
		{
			name: "insert keeps a trailing comma style", format: formats.JSONC,
			in:    "{\n  \"a\": 1,\n}\n",
			edits: []Edit{Set(Keys("b"), Bool(true))},
			want:  "{\n  \"a\": 1,\n  \"b\": true,\n}\n",
		},
		{
			name: "CRLF insert", format: formats.JSON,
			in:    "{\r\n  \"a\": 1\r\n}\r\n",
			edits: []Edit{Set(Keys("b"), Bool(true))},
			want:  "{\r\n  \"a\": 1,\r\n  \"b\": true\r\n}\r\n",
		},
		{
			name: "restore a raw copy", format: formats.JSON,
			in:    "{\n  \"mcpServers\": {\n    \"a\": {}\n  }\n}\n",
			edits: []Edit{Set(Keys("mcpServers", "x"), mustRaw(t, "{\n      \"command\": \"npx\",\n      \"env\": {\"K\": \"v\"}\n    }"))},
			want:  "{\n  \"mcpServers\": {\n    \"a\": {},\n    \"x\": {\n      \"command\": \"npx\",\n      \"env\": {\"K\": \"v\"}\n    }\n  }\n}\n",
		},
		{
			name: "two additions to one object", format: formats.JSON,
			in:    "{\n  \"a\": 1\n}\n",
			edits: []Edit{Set(Keys("b"), Bool(true)), Set(Keys("c"), Bool(false))},
			want:  "{\n  \"a\": 1,\n  \"b\": true,\n  \"c\": false\n}\n",
		},
		{
			name: "two additions to one line object", format: formats.JSON,
			in:    `{"a": 1}`,
			edits: []Edit{Set(Keys("b"), Bool(true)), Set(Keys("c"), Bool(true))},
			want:  `{"a": 1, "b": true, "c": true}`,
		},
		{
			name: "two additions to an empty object, one nested", format: formats.JSON,
			in:    "{\n  \"h\": {}\n}\n",
			edits: []Edit{Append(Keys("h", "A"), String("x")), Set(Keys("h", "B", "c"), Bool(true))},
			want:  "{\n  \"h\": {\n    \"A\": [\n      \"x\"\n    ],\n    \"B\": {\n      \"c\": true\n    }\n  }\n}\n",
		},
		{
			name: "three appends to one array with a trailing comma", format: formats.JSONC,
			in:    "{\n  \"d\": [\n    \"a\", // first\n  ]\n}\n",
			edits: []Edit{Append(Keys("d"), String("x")), Append(Keys("d"), mustRaw(t, `{"k": 1}`)), Append(Keys("d"), String("y"))},
			want:  "{\n  \"d\": [\n    \"a\", // first\n    \"x\",\n    {\"k\": 1},\n    \"y\",\n  ]\n}\n",
		},
		{
			name: "the same missing key added twice refused", format: formats.JSON,
			in:    `{"a": 1}`,
			edits: []Edit{Set(Keys("h", "x"), Bool(true)), Set(Keys("h", "y"), Bool(true))},
			err:   ErrUnsafe,
		},
		{
			name: "an addition and a deletion in one array refused", format: formats.JSON,
			in:    `{"d": ["a", "b"]}`,
			edits: []Edit{Delete(Path{K("d"), I(0)}), Append(Keys("d"), String("x"))},
			err:   ErrUnsafe,
		},
		{
			name: "set through a non-object refused", format: formats.JSON,
			in:    `{"a": [1]}`,
			edits: []Edit{Set(Keys("a", "b"), Bool(true))},
			err:   ErrUnsafe,
		},
		{
			name: "TOML edit on JSON refused", format: formats.JSON,
			in:    `{"a": 1}`,
			edits: []Edit{AppendText("[x]\n")},
			err:   ErrUnsafe,
		},
		{
			name: "file that does not parse refused", format: formats.JSON,
			in:    `{"a": 1,,}`,
			edits: []Edit{Delete(Keys("a"))},
			err:   ErrUnsafe,
		},
	})
}

func mustRaw(t *testing.T, text string) *Value {
	t.Helper()
	v, err := RawJSON(text)
	if err != nil {
		t.Fatal(err)
	}
	return v
}

// The copy a delete keeps puts the entry back as it was: delete, then set from the copy, gives
// the original bytes when the entry was the last member.
func TestJSONDeleteRestoreRoundTrip(t *testing.T) {
	in := "{\n  \"mcpServers\": {\n    \"a\": {\"command\": \"x\"},\n    \"b\": {\n      \"command\": \"npx\",\n      \"args\": [\"-y\", \"pkg\"]\n    }\n  }\n}\n"
	p, err := Make("/x", formats.JSON, []byte(in), Delete(Keys("mcpServers", "b")))
	if err != nil {
		t.Fatal(err)
	}
	back, err := Make("/x", formats.JSON, p.After, Set(Keys("mcpServers", "b"), mustRaw(t, p.Removed[0])))
	if err != nil {
		t.Fatal(err)
	}
	if string(back.After) != in {
		t.Errorf("round trip:\n%s\nwant:\n%s", back.After, in)
	}
}

func TestJSONCDeletePreservesObjectComments(t *testing.T) {
	for _, nl := range []string{"\n", "\r\n"} {
		for _, tc := range []struct {
			name, before, after string
		}{
			{"only", "", ""},
			{"middle", "  \"left\": 1,\n", "  \"right\": 2\n"},
			{"last", "  \"left\": 1\n", ""},
		} {
			for _, trailing := range []bool{false, true} {
				t.Run(fmt.Sprintf("%s/%q/trailing=%t", tc.name, nl, trailing), func(t *testing.T) {
					withNL := func(s string) []byte { return []byte(strings.ReplaceAll(s, "\n", nl)) }
					const first = "  // before the target\n"
					const last = "  // after the target\n"
					const value = `{"command": "notes"}`
					member := `  "target": ` + value
					if tc.after != "" || trailing {
						member += ", // member note"
					}
					before := tc.before
					if tc.name == "last" {
						before = strings.TrimSuffix(before, "\n") + ",\n"
					}
					in := withNL("{\n" + before + first + member + "\n" + last + tc.after + "}\n")
					left := tc.before
					if tc.name == "last" && trailing {
						left = before
					}
					want := withNL("{\n" + left + first + last + tc.after + "}\n")
					p, err := Make("", formats.JSONC, in, Delete(Keys("target")))
					if err != nil {
						t.Fatal(err)
					}
					if !bytes.Equal(p.After, want) || p.Removed[0] != value {
						t.Fatalf("delete yielded %q, want %q", p.After, want)
					}
					raw, err := RawJSON(p.Removed[0])
					if err != nil {
						t.Fatal(err)
					}
					undo, err := Make("", formats.JSONC, p.After, Set(Keys("target"), raw))
					if err != nil {
						t.Fatal(err)
					}
					doc, err := formats.Parse(undo.After, formats.JSONC)
					if err != nil || doc.Root.Get("target").Get("command").Text != "notes" ||
						doc.Root.Members[len(doc.Root.Members)-1].Key != "target" {
						t.Fatal("undo did not restore the member at the end")
					}
				})
			}
		}
	}
}

// An install adds into a container that is there and empty, its undo
// deletes what it added; the file must come back byte for byte (`"inputs": []` came back as
// `[` newline `]`). Every empty spelling, arrays and objects, JSON and JSONC.
func TestJSONAddToEmptyThenDeleteRoundTrip(t *testing.T) {
	for _, empty := range []string{"[]", "[ ]", "[\n  ]", "{}", "{ }", "{\n  }"} {
		for _, format := range []formats.Format{formats.JSON, formats.JSONC} {
			in := "{\n  \"servers\": {\"a\": {\"command\": \"x\"}},\n  \"inputs\": " + empty + "\n}\n"
			var add, del Edit
			if empty[0] == '[' {
				add = Append(Keys("inputs"), mustRaw(t, `{"id": "k", "type": "promptString", "password": true}`))
				del = Delete(Path{K("inputs"), I(0)})
			} else {
				add = Set(Keys("inputs", "k"), mustRaw(t, `{"type": "promptString"}`))
				del = Delete(Keys("inputs", "k"))
			}
			p, err := Make("/x", format, []byte(in), add)
			if err != nil {
				t.Fatalf("%q add: %v", empty, err)
			}
			back, err := Make("/x", format, p.After, del)
			if err != nil {
				t.Fatalf("%q delete: %v", empty, err)
			}
			want := in
			if empty != "[]" && empty != "{}" {
				// A hand-spaced empty container comes back as [] or {}: the same JSON tree. Apps
				// and JSON libraries write [] and {}.
				want = strings.Replace(in, empty, empty[:1]+empty[len(empty)-1:], 1)
			}
			if string(back.After) != want {
				t.Errorf("%q (%v):\nafter add:\n%s\nafter delete:\n%s\nwant:\n%s", empty, format, p.After, back.After, want)
			}
		}
	}
}
