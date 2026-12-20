// Package writer changes the settings files of AI apps: the one path every action of purrmit
// (turn off, turn on, remove, narrow, undo) goes through. It edits a file in place by splicing
// bytes into its original source, so the byte order mark, line endings, comments, key order and
// indentation outside the edit stay as the user had them, and it refuses any change it cannot
// prove: every plan is parsed again and compared with the original tree, which must differ
// exactly at the target.
//
// The package knows formats, not apps: which key of which file an action changes is decided by
// the caller (one function per app and kind of thing).
package writer

import (
	"bytes"
	"errors"
	"fmt"

	"github.com/gitua-dev/purrmit/internal/env"
	"github.com/gitua-dev/purrmit/internal/formats"
)

// Errors of planning. ErrUnsafe covers every change the writer refuses because it cannot make it
// without touching the rest of the file; the wrapped text says why (for logs and tests only).
var (
	ErrUnsafe   = errors.New("writer: cannot change the file without touching the rest of it")
	ErrNotFound = errors.New("writer: the entry is not in the file")
	// errVerify is the reason when a plan was made but did not survive verification: a bug of
	// the splicer, never of the input. Fuzz tests look for it.
	errVerify = errors.New("the edited file does not match the intended change")
)

func unsafef(format string, args ...any) error {
	return fmt.Errorf("%w: %s", ErrUnsafe, fmt.Sprintf(format, args...))
}

// Step is one step of a path into a document: a key of an object (or of a TOML table), or an
// index of an array (also of an array of tables).
type Step struct {
	Key   string
	Index int // < 0: the step is Key
}

// K is a key step, I an index step.
func K(key string) Step { return Step{Key: key, Index: -1} }

// I is an index step.
func I(index int) Step { return Step{Index: index} }

func (s Step) isKey() bool { return s.Index < 0 }

func (s Step) String() string {
	if s.isKey() {
		return fmt.Sprintf("%q", s.Key)
	}
	return fmt.Sprintf("[%d]", s.Index)
}

// Path is a chain of steps from the root of a document.
type Path []Step

// Keys is a path of key steps only.
func Keys(keys ...string) Path {
	p := make(Path, len(keys))
	for i, k := range keys {
		p[i] = K(k)
	}
	return p
}

func (p Path) String() string {
	s := ""
	for _, st := range p {
		s += st.String()
	}
	return s
}

// Op is what an edit does.
type Op uint8

// Edit operations.
const (
	// OpDelete removes the member or array item at Path (in TOML: a table with its sub-tables,
	// one [[item]] of an array of tables, or a one-line key = scalar).
	OpDelete Op = iota + 1
	// OpSet sets the value at Path: it replaces an existing value, or adds the key at the end
	// of its object, creating missing parent objects. In TOML only scalars are set.
	OpSet
	// OpAppend appends Value to the array at Path, creating the array when it is missing (JSON).
	OpAppend
	// OpAppendText appends Text, whole TOML tables with their headers (a copy of what OpDelete
	// took out, or a new [[array]] item), at the end of a TOML file. Path is not used.
	OpAppendText
)

// Edit is one change of a plan.
type Edit struct {
	Op    Op
	Path  Path
	Value *Value
	Text  string
}

// Delete, Set, Append and AppendText build edits.
func Delete(p Path) Edit { return Edit{Op: OpDelete, Path: p} }

// Set builds an OpSet edit.
func Set(p Path, v *Value) Edit { return Edit{Op: OpSet, Path: p, Value: v} }

// Append builds an OpAppend edit.
func Append(p Path, v *Value) Edit { return Edit{Op: OpAppend, Path: p, Value: v} }

// AppendText builds an OpAppendText edit.
func AppendText(text string) Edit { return Edit{Op: OpAppendText, Text: text} }

// Plan is a verified change of one file, not yet written.
type Plan struct {
	Path   string
	Format formats.Format
	// Before is the file as read; nil when it did not exist (the plan creates it).
	Before []byte
	After  []byte
	// Removed holds, per edit, the exact text OpDelete took out (in JSON the value, in TOML the
	// tables or the line); empty for other edits. It is what a copy keeps for undo.
	Removed []string
	// CheckBeforeApply revalidates any assumptions that depend on paths beyond the edited file.
	CheckBeforeApply func(*env.Env) error
	splices          []spliceSize
}

type spliceSize struct{ start, end, written int }

// PreservesUntouchedBytes compares the unchanged ranges of a plan against actual file bytes.
// For a newly created file there are no original bytes to preserve.
func (p *Plan) PreservesUntouchedBytes(before, after []byte) bool {
	if before == nil {
		return true
	}
	i, j := 0, 0
	for _, s := range p.splices {
		length := s.start - i
		if s.end > len(before) || j+length+s.written > len(after) ||
			!bytes.Equal(before[i:s.start], after[j:j+length]) {
			return false
		}
		i, j = s.end, j+length+s.written
	}
	return bytes.Equal(before[i:], after[j:])
}

// Make plans edits of the file at path whose content is before (nil: the file does not exist
// yet). Paths of all edits refer to the original document. The plan is verified: the result
// parses with the same parser and equals the original with the edits applied, every other node
// unchanged; otherwise the error wraps ErrUnsafe.
func Make(path string, format formats.Format, before []byte, edits ...Edit) (*Plan, error) {
	if len(edits) == 0 {
		return nil, unsafef("nothing to change")
	}
	source := before
	if source == nil {
		switch format {
		case formats.JSON, formats.JSONC:
			source = []byte("{\n}\n")
		default:
			source = []byte{}
		}
	}
	doc, err := parse(source, format)
	if err != nil {
		return nil, fmt.Errorf("%w: the file does not parse: %w", ErrUnsafe, err)
	}
	var after []byte
	var removed []string
	plan := &Plan{Path: path, Format: format, Before: before}
	switch format {
	case formats.JSON, formats.JSONC:
		after, removed, err = spliceJSON(doc, edits, plan)
	case formats.TOML:
		after, removed, err = spliceTOML(doc, edits, plan)
	default:
		return nil, unsafef("unknown format")
	}
	if err != nil {
		return nil, err
	}
	if err := verify(doc, after, edits); err != nil {
		return nil, err
	}
	plan.After, plan.Removed = after, removed
	return plan, nil
}

// parse reads a document; an empty TOML file is an empty table.
func parse(source []byte, format formats.Format) (*formats.Doc, error) {
	return formats.Parse(source, format)
}

// loc is where one step of a path lands: the container and the place in it.
type loc struct {
	parent *formats.Node
	index  int // member index (objects) or item index (arrays)
	node   *formats.Node
}

// resolve follows path from root. It returns the locations of the steps that exist; found is
// false when a step is missing (the returned chain then stops before it). A key that occurs more
// than once in its object on the way is refused: the writer does not guess which one counts.
func resolve(root *formats.Node, path Path) (chain []loc, found bool, err error) {
	cur := root
	for _, st := range path {
		if st.isKey() {
			if cur.Kind != formats.Object {
				return chain, false, unsafef("%s is not an object", path)
			}
			at, n := -1, 0
			for i, m := range cur.Members {
				if m.Key == st.Key {
					at = i
					n++
				}
			}
			if n > 1 {
				return chain, false, unsafef("the key %q occurs %d times", st.Key, n)
			}
			if at < 0 {
				return chain, false, nil
			}
			chain = append(chain, loc{parent: cur, index: at, node: cur.Members[at].Value})
			cur = cur.Members[at].Value
			continue
		}
		if cur.Kind != formats.Array {
			return chain, false, unsafef("%s is not an array", path)
		}
		if st.Index >= len(cur.Items) {
			return chain, false, nil
		}
		chain = append(chain, loc{parent: cur, index: st.Index, node: cur.Items[st.Index]})
		cur = cur.Items[st.Index]
	}
	return chain, true, nil
}

// span is one byte splice: source[start:end] is replaced by text. Insertions have start == end.
type span struct {
	start, end int
	text       string
	seq        int // order of insertions at the same offset
}
