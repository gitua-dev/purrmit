package writer

import (
	"bytes"
	"encoding/json"
	"fmt"
	"regexp"
	"strings"

	"github.com/gitua-dev/purrmit/internal/formats"
)

// Value is what OpSet and OpAppend write: a tree built here, or raw JSON text kept exactly as it
// was (a copy of a taken-out entry goes back with its own formatting).
type Value struct {
	node *formats.Node
	raw  string // JSON text of node, written as it is; empty for a built value
	toml bool   // raw text of a TOML array
}

// Bool, String and Strings build scalar and array values.
func Bool(b bool) *Value { return &Value{node: &formats.Node{Kind: formats.Bool, Bool: b}} }

// String builds a string value.
func String(s string) *Value { return &Value{node: &formats.Node{Kind: formats.String, Text: s}} }

// Strings builds an array of strings.
func Strings(items ...string) *Value {
	n := &formats.Node{Kind: formats.Array}
	for _, s := range items {
		n.Items = append(n.Items, String(s).node)
	}
	return &Value{node: n}
}

// Member is one key of an Object value.
type Member struct {
	Key   string
	Value *Value
}

// Object builds an object value with members in the given order.
func Object(members ...Member) *Value {
	n := &formats.Node{Kind: formats.Object}
	for _, m := range members {
		n.Members = append(n.Members, formats.Member{Key: m.Key, Value: m.Value.node})
	}
	return &Value{node: n}
}

// Array builds an array value of the given values, written in the style of the file (raw values
// lose their own formatting inside it).
func Array(items ...*Value) *Value {
	n := &formats.Node{Kind: formats.Array}
	for _, v := range items {
		n.Items = append(n.Items, v.node)
	}
	return &Value{node: n}
}

// RawJSON is a value given as JSON (or JSONC) text, written byte for byte.
func RawJSON(text string) (*Value, error) {
	doc, err := formats.Parse([]byte(text), formats.JSONC)
	if err != nil {
		return nil, fmt.Errorf("writer: raw value: %w", err)
	}
	if doc.BOM {
		return nil, fmt.Errorf("writer: raw value starts with a byte order mark")
	}
	return &Value{node: doc.Root, raw: strings.TrimSpace(text)}, nil
}

// StringArrayText returns the exact source of a string array that can be spliced by the writer.
func StringArrayText(doc *formats.Doc, p Path) (string, error) {
	chain, found, err := resolve(doc.Root, p)
	if err != nil {
		return "", err
	}
	if !found || len(chain) == 0 {
		return "", ErrNotFound
	}
	a := chain[len(chain)-1]
	if _, ok := a.node.Strings(); !ok {
		return "", unsafef("the value is not an array of strings")
	}
	if doc.Format != formats.TOML {
		return string(doc.Source[a.node.Start:a.node.End]), nil
	}
	t := tomlText{src: doc.Source}
	start, end, err := t.arraySpan(a)
	if err != nil {
		return "", err
	}
	for _, item := range a.node.Items {
		if item.Start <= start || item.End >= end || !t.quotedString(item) {
			return "", unsafef("the array has an item without a whole string span")
		}
	}
	return string(doc.Source[start:end]), nil
}

// RawTOMLStringArray validates an isolated array and keeps its original spelling for undo.
func RawTOMLStringArray(text string) (*Value, error) {
	doc, err := formats.Parse([]byte("args = "+text), formats.TOML)
	if err != nil {
		return nil, ErrUnsafe
	}
	raw, err := StringArrayText(doc, Keys("args"))
	if err != nil || raw != text {
		return nil, ErrUnsafe
	}
	return &Value{node: doc.Root.Get("args"), raw: raw, toml: true}, nil
}

// style is how a file writes its text: line ending and one level of indentation.
type style struct {
	nl, unit string
}

func detectStyle(src []byte) style {
	st := style{nl: "\n", unit: "  "}
	if i := bytes.IndexByte(src, '\n'); i > 0 && src[i-1] == '\r' {
		st.nl = "\r\n"
	}
	best := -1
	for _, line := range bytes.Split(src, []byte{'\n'}) {
		n := 0
		for n < len(line) && (line[n] == ' ' || line[n] == '\t') {
			n++
		}
		if n == 0 || n == len(line) || line[n] == '\r' {
			continue
		}
		if line[0] == '\t' {
			st.unit = "\t"
			return st
		}
		if best < 0 || n < best {
			best = n
		}
	}
	if best > 0 && best <= 8 {
		st.unit = strings.Repeat(" ", best)
	}
	return st
}

// jsonString quotes s as JSON (also a valid TOML basic string), without HTML escaping.
func jsonString(s string) string {
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	_ = enc.Encode(s)
	return strings.TrimRight(b.String(), "\n")
}

// renderJSON writes v at the indentation indent: non-empty objects and arrays take one line per
// member, as the apps themselves write their files.
func renderJSON(v *Value, indent string, st style) string {
	if v.raw != "" {
		return v.raw
	}
	var b strings.Builder
	writeJSONNode(&b, v.node, indent, st)
	return b.String()
}

func writeJSONNode(b *strings.Builder, n *formats.Node, indent string, st style) {
	switch n.Kind {
	case formats.Null:
		b.WriteString("null")
	case formats.Bool:
		if n.Bool {
			b.WriteString("true")
		} else {
			b.WriteString("false")
		}
	case formats.Number:
		b.WriteString(n.Text)
	case formats.String:
		b.WriteString(jsonString(n.Text))
	case formats.Array:
		if len(n.Items) == 0 {
			b.WriteString("[]")
			return
		}
		b.WriteString("[")
		for i, it := range n.Items {
			if i > 0 {
				b.WriteString(",")
			}
			b.WriteString(st.nl + indent + st.unit)
			writeJSONNode(b, it, indent+st.unit, st)
		}
		b.WriteString(st.nl + indent + "]")
	case formats.Object:
		if len(n.Members) == 0 {
			b.WriteString("{}")
			return
		}
		b.WriteString("{")
		for i, m := range n.Members {
			if i > 0 {
				b.WriteString(",")
			}
			b.WriteString(st.nl + indent + st.unit + jsonString(m.Key) + ": ")
			writeJSONNode(b, m.Value, indent+st.unit, st)
		}
		b.WriteString(st.nl + indent + "}")
	}
}

var bareKey = regexp.MustCompile(`^[A-Za-z0-9_-]+$`)

// tomlKey writes one key of a TOML path, bare when it can be.
func tomlKey(k string) string {
	if bareKey.MatchString(k) {
		return k
	}
	return tomlString(k)
}

// tomlString is a TOML basic string: JSON quoting, plus DEL, which TOML wants escaped.
func tomlString(s string) string {
	return strings.ReplaceAll(jsonString(s), "\x7f", `\u007f`)
}

func tomlKeys(keys []string) string {
	parts := make([]string, len(keys))
	for i, k := range keys {
		parts[i] = tomlKey(k)
	}
	return strings.Join(parts, ".")
}

// tomlScalar writes a scalar; TOML values here are only booleans, strings and numbers.
func tomlScalar(v *Value) (string, error) {
	if v.raw != "" {
		return "", unsafef("a raw JSON value cannot go into TOML")
	}
	switch n := v.node; n.Kind {
	case formats.Bool:
		if n.Bool {
			return "true", nil
		}
		return "false", nil
	case formats.String:
		return tomlString(n.Text), nil
	case formats.Number:
		return n.Text, nil
	}
	return "", unsafef("only scalars are set in TOML")
}

// tomlStrings writes an array of strings on one line, the only array a TOML edit sets (a server's
// arguments).
func tomlStrings(v *Value) (string, error) {
	if v.toml {
		return v.raw, nil
	}
	if v.raw != "" || v.node.Kind != formats.Array {
		return "", unsafef("only scalars and arrays of strings are set in TOML")
	}
	items := make([]string, len(v.node.Items))
	for i, it := range v.node.Items {
		if it.Kind != formats.String {
			return "", unsafef("only scalars and arrays of strings are set in TOML")
		}
		items[i] = tomlString(it.Text)
	}
	return "[" + strings.Join(items, ", ") + "]", nil
}
