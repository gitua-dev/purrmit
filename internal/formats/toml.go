package formats

import (
	"bytes"
	"errors"
	"fmt"

	"github.com/pelletier/go-toml/v2"
	"github.com/pelletier/go-toml/v2/unstable"
)

// maxTOML is the largest TOML file purrmit parses.
const maxTOML = 128 << 10

// parseTOML validates the document with the full decoder (duplicate keys, redefined tables),
// then walks the library's syntax tree to build nodes in file order with positions for keys and
// scalar values.
func parseTOML(data []byte) (doc *Doc, err error) {
	// The library is well tested, but its syntax-tree API is marked unstable and panics on
	// misuse; an attacker-influenced file must never take the program down.
	defer func() {
		if r := recover(); r != nil {
			doc, err = nil, &SyntaxError{Msg: fmt.Sprintf("malformed TOML: %v", r)}
		}
	}()
	// The decoder's time grows faster than the file (a 340 KiB file of plain keys takes seconds), and
	// a checked repository can hold many such files: a TOML file larger than any real settings or
	// project file is not read.
	if len(data) > maxTOML {
		return nil, &SyntaxError{Msg: fmt.Sprintf("TOML file larger than %d KiB", maxTOML>>10)}
	}
	doc = &Doc{Format: TOML, Source: data}
	body, shift := data, 0
	if bytes.HasPrefix(data, bom) {
		doc.BOM = true
		body, shift = data[len(bom):], len(bom)
	}
	var probe map[string]any
	if uerr := toml.Unmarshal(body, &probe); uerr != nil {
		var derr *toml.DecodeError
		if errors.As(uerr, &derr) {
			line, col := derr.Position()
			return nil, &SyntaxError{Line: line, Column: col, Msg: derr.Error()}
		}
		return nil, &SyntaxError{Msg: uerr.Error()}
	}

	root := &Node{Kind: Object}
	current := root
	var p unstable.Parser
	p.Reset(body)
	for p.NextExpression() {
		expr := p.Expression()
		switch expr.Kind {
		case unstable.Table:
			if current, err = descend(root, expr.Key(), shift, false); err != nil {
				return nil, err
			}
		case unstable.ArrayTable:
			if current, err = descend(root, expr.Key(), shift, true); err != nil {
				return nil, err
			}
		case unstable.KeyValue:
			if err = setKeyValue(current, expr, shift, 0, FormDotted); err != nil {
				return nil, err
			}
		}
	}
	if perr := p.Error(); perr != nil {
		return nil, &SyntaxError{Msg: perr.Error()}
	}
	doc.Root = root
	return doc, nil
}

var errTOMLShape = &SyntaxError{Msg: "a TOML key is used both as a value and as a table"}

// child returns the object under key, creating it if absent. For an array of tables it returns
// the array's last element.
func child(parent *Node, key *unstable.Node, shift int, form Form) (*Node, error) {
	name := string(key.Data)
	existing := parent.Get(name)
	if existing == nil {
		n := &Node{Kind: Object, Form: form}
		parent.Members = append(parent.Members, Member{
			Key: name, KeyStart: int(key.Raw.Offset) + shift,
			KeyEnd: int(key.Raw.Offset+key.Raw.Length) + shift, Value: n,
		})
		return n, nil
	}
	switch existing.Kind {
	case Object:
		return existing, nil
	case Array:
		if len(existing.Items) > 0 && existing.Items[len(existing.Items)-1].Kind == Object {
			return existing.Items[len(existing.Items)-1], nil
		}
	}
	return nil, errTOMLShape
}

// descend walks a table header ([a.b] or [[a.b]]) from the root and returns the table that
// following key-value lines belong to.
func descend(root *Node, key unstable.Iterator, shift int, arrayTable bool) (*Node, error) {
	var parts []*unstable.Node
	for key.Next() {
		parts = append(parts, key.Node())
	}
	if len(parts) == 0 || len(parts) > MaxDepth {
		return nil, errTOMLShape
	}
	current := root
	for _, part := range parts[:len(parts)-1] {
		next, err := child(current, part, shift, FormImplicit)
		if err != nil {
			return nil, err
		}
		current = next
	}
	last := parts[len(parts)-1]
	headerAt := int(parts[0].Raw.Offset) + shift
	if !arrayTable {
		table, err := child(current, last, shift, FormHeader)
		if err != nil {
			return nil, err
		}
		// A table named before by a deeper header ([a.b], then [a]) gets its own header now.
		table.Form, table.HeaderAt = FormHeader, headerAt
		return table, nil
	}
	name := string(last.Data)
	arr := current.Get(name)
	if arr == nil {
		arr = &Node{Kind: Array, Form: FormHeader}
		current.Members = append(current.Members, Member{
			Key: name, KeyStart: int(last.Raw.Offset) + shift,
			KeyEnd: int(last.Raw.Offset+last.Raw.Length) + shift, Value: arr,
		})
	}
	if arr.Kind != Array {
		return nil, errTOMLShape
	}
	table := &Node{Kind: Object, Form: FormHeader, HeaderAt: headerAt}
	arr.Items = append(arr.Items, table)
	return table, nil
}

// setKeyValue stores one `a.b = value` line under table.
func setKeyValue(table *Node, kv *unstable.Node, shift, depth int, form Form) error {
	var parts []*unstable.Node
	for key := kv.Key(); key.Next(); {
		parts = append(parts, key.Node())
	}
	if len(parts) == 0 || len(parts) > MaxDepth {
		return errTOMLShape
	}
	for _, part := range parts[:len(parts)-1] {
		next, err := child(table, part, shift, form)
		if err != nil {
			return err
		}
		table = next
	}
	value, err := tomlValue(kv.Value(), shift, depth)
	if err != nil {
		return err
	}
	last := parts[len(parts)-1]
	table.Members = append(table.Members, Member{
		Key: string(last.Data), KeyStart: int(last.Raw.Offset) + shift,
		KeyEnd: int(last.Raw.Offset+last.Raw.Length) + shift, Value: value,
	})
	return nil
}

func tomlValue(v *unstable.Node, shift, depth int) (*Node, error) {
	if depth > MaxDepth {
		return nil, &SyntaxError{Msg: "nesting is too deep"}
	}
	n := &Node{}
	if v.Raw.Length > 0 {
		n.Start = int(v.Raw.Offset) + shift
		n.End = n.Start + int(v.Raw.Length)
	}
	switch v.Kind {
	case unstable.String:
		n.Kind, n.Text = String, string(v.Data)
	case unstable.Bool:
		n.Kind, n.Bool = Bool, string(v.Data) == "true"
	case unstable.Integer, unstable.Float:
		n.Kind, n.Text = Number, string(v.Data)
	case unstable.LocalDate, unstable.LocalTime, unstable.LocalDateTime, unstable.DateTime:
		n.Kind, n.Text = String, string(v.Data)
	case unstable.Array:
		n.Kind, n.Start, n.End = Array, 0, 0
		for it := v.Children(); it.Next(); {
			if it.Node().Kind == unstable.Comment {
				continue
			}
			item, err := tomlValue(it.Node(), shift, depth+1)
			if err != nil {
				return nil, err
			}
			n.Items = append(n.Items, item)
		}
	case unstable.InlineTable:
		n.Kind, n.Start, n.End, n.Form = Object, 0, 0, FormInline
		for it := v.Children(); it.Next(); {
			if it.Node().Kind != unstable.KeyValue {
				continue
			}
			if err := setKeyValue(n, it.Node(), shift, depth+1, FormInline); err != nil {
				return nil, err
			}
		}
	default:
		return nil, &SyntaxError{Msg: "unsupported TOML value"}
	}
	return n, nil
}
