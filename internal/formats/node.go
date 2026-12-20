// Package formats reads the file formats AI apps keep their settings in (JSON, JSON with
// comments, TOML) into one tree that remembers file order and byte positions, so that readers
// are format-agnostic, errors can name a line, and the writer can later edit a file in place
// without reformatting it.
//
// Every input is attacker-influenced: parsers never panic, nesting is limited, and the caller
// limits the size (internal/env reads at most env.MaxFileSize).
package formats

import "fmt"

// Format is a file format.
type Format uint8

// Supported formats.
const (
	JSON Format = iota + 1
	// JSONC is JSON with // and /* */ comments and trailing commas, as VS Code writes it.
	JSONC
	TOML
)

// MaxDepth is the deepest nesting of arrays and objects a parser accepts.
const MaxDepth = 128

// Kind is the type of a node.
type Kind uint8

// Node kinds.
const (
	Null Kind = iota + 1
	Bool
	Number
	String
	Array
	Object
)

// Node is one value of a document.
type Node struct {
	Kind Kind
	// Text is the decoded value of a String, or the literal of a Number (and of a TOML date).
	Text string
	// Bool is the value of a Bool node.
	Bool    bool
	Items   []*Node  // Array
	Members []Member // Object, in file order; duplicate keys are kept
	// Start and End are byte offsets of the value in Doc.Source, End exclusive.
	// Both are zero when the format does not give a position (TOML tables and arrays).
	Start, End int
	// Form tells how a TOML table (an Object) or an array of tables (an Array) was written; zero
	// for JSON and for TOML scalars and inline arrays.
	Form Form
	// HeaderAt is the byte offset in Doc.Source of the first key of the table's header line
	// ([a.b], or one [[a.b]] of an array of tables) when Form is FormHeader on an Object.
	HeaderAt int
}

// Form is how a TOML table was written.
type Form uint8

// TOML table forms.
const (
	// FormHeader: an Object with its own [header] or [[header]] line; on an Array, an array of
	// tables written by [[header]] lines.
	FormHeader Form = iota + 1
	// FormImplicit: an Object that exists only because a header names something below it
	// ([a.b] without [a]).
	FormImplicit
	// FormDotted: an Object made by dotted keys (a.b = 1).
	FormDotted
	// FormInline: an inline table ({ ... }) or a table made by dotted keys inside one.
	FormInline
)

// Member is one key of an object.
type Member struct {
	Key              string
	KeyStart, KeyEnd int
	Value            *Node
}

// Doc is a parsed file.
type Doc struct {
	Format Format
	Root   *Node
	// Source is the file as read, including a byte order mark if there was one.
	Source []byte
	// BOM is true when the file starts with a UTF-8 byte order mark.
	BOM bool
}

// SyntaxError is a parse error with its place in the file.
type SyntaxError struct {
	Line, Column int // 1-based; 0 when unknown
	Offset       int
	Msg          string
}

func (e *SyntaxError) Error() string {
	if e.Line == 0 {
		return e.Msg
	}
	return fmt.Sprintf("line %d, column %d: %s", e.Line, e.Column, e.Msg)
}

// Parse reads data in the given format.
func Parse(data []byte, format Format) (*Doc, error) {
	switch format {
	case JSON, JSONC:
		return parseJSON(data, format)
	case TOML:
		return parseTOML(data)
	}
	return nil, &SyntaxError{Msg: "unknown format"}
}

// Get returns the value of a key of an object, or nil. With duplicate keys the last one wins,
// as it does in the apps' own parsers. Get is safe on a nil node and on non-objects.
func (n *Node) Get(key string) *Node {
	if n == nil || n.Kind != Object {
		return nil
	}
	for i := len(n.Members) - 1; i >= 0; i-- {
		if n.Members[i].Key == key {
			return n.Members[i].Value
		}
	}
	return nil
}

// Path follows a chain of object keys; nil if any step is missing.
func (n *Node) Path(keys ...string) *Node {
	for _, k := range keys {
		n = n.Get(k)
	}
	return n
}

// Str returns the value of a String node.
func (n *Node) Str() (string, bool) {
	if n == nil || n.Kind != String {
		return "", false
	}
	return n.Text, true
}

// Strings returns the String items of an Array; ok is false when the node is not an array or
// holds anything else.
func (n *Node) Strings() (out []string, ok bool) {
	if n == nil || n.Kind != Array {
		return nil, false
	}
	out = make([]string, 0, len(n.Items))
	for _, it := range n.Items {
		s, isString := it.Str()
		if !isString {
			return nil, false
		}
		out = append(out, s)
	}
	return out, true
}

// Each calls fn for every member of an object in file order, skipping keys that a later
// duplicate overrides. It does nothing on a nil node or a non-object.
func (n *Node) Each(fn func(key string, value *Node)) {
	if n == nil || n.Kind != Object {
		return
	}
	last := make(map[string]int, len(n.Members))
	for i, m := range n.Members {
		last[m.Key] = i
	}
	for i, m := range n.Members {
		if last[m.Key] == i {
			fn(m.Key, m.Value)
		}
	}
}

// position turns a byte offset into a 1-based line and column (in bytes).
func position(data []byte, offset int) (line, col int) {
	if offset > len(data) {
		offset = len(data)
	}
	line, col = 1, 1
	for _, c := range data[:offset] {
		if c == '\n' {
			line++
			col = 1
		} else {
			col++
		}
	}
	return line, col
}

var bom = []byte{0xef, 0xbb, 0xbf}
