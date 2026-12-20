package writer

import (
	"cmp"
	"fmt"
	"slices"

	"github.com/gitua-dev/purrmit/internal/formats"
)

// verify parses the new source with the parser of the original and compares the tree with the
// original tree changed the way the edits mean, built independently of the splicer: any other
// difference (a lost comma, a member eaten with its neighbour, a broken string) refuses the plan.
func verify(doc *formats.Doc, after []byte, edits []Edit) error {
	got, err := formats.Parse(after, doc.Format)
	if err != nil {
		return fmt.Errorf("%w: %w: the result does not parse: %w", ErrUnsafe, errVerify, err)
	}
	if got.BOM != doc.BOM {
		return fmt.Errorf("%w: %w: the byte order mark changed", ErrUnsafe, errVerify)
	}
	want, err := expected(doc, edits)
	if err != nil {
		return err
	}
	if path, ok := equal(want, got.Root, ""); !ok {
		return fmt.Errorf("%w: %w: differs at %s", ErrUnsafe, errVerify, path)
	}
	return nil
}

// expected applies the edits to a copy of the original tree.
func expected(doc *formats.Doc, edits []Edit) (*formats.Node, error) {
	twin := map[*formats.Node]*formats.Node{}
	root := clone(doc.Root, twin)
	toml := doc.Format == formats.TOML
	drop := map[*formats.Node]bool{}
	var merges []*formats.Node
	for _, ed := range edits {
		if ed.Op == OpAppendText {
			add, err := formats.Parse([]byte(ed.Text), formats.TOML)
			if err != nil {
				return nil, unsafef("the appended text does not parse: %v", err)
			}
			merges = append(merges, add.Root)
			continue
		}
		chain, found, err := resolve(doc.Root, ed.Path)
		if err != nil {
			return nil, err
		}
		switch {
		case ed.Op == OpDelete:
			drop[twin[chain[len(chain)-1].node]] = true
		case found && ed.Op == OpSet:
			at := chain[len(chain)-1]
			parent := twin[at.parent]
			if parent.Kind == formats.Object {
				parent.Members[at.index].Value = clone(ed.Value.node, nil)
			} else {
				parent.Items[at.index] = clone(ed.Value.node, nil)
			}
		case found && ed.Op == OpAppend:
			arr := twin[chain[len(chain)-1].node]
			arr.Items = append(arr.Items, clone(ed.Value.node, nil))
		default:
			// A missing key: nested objects down to the value.
			parent := root
			if len(chain) > 0 {
				parent = twin[chain[len(chain)-1].node]
			}
			value := clone(ed.Value.node, nil)
			if ed.Op == OpAppend {
				value = &formats.Node{Kind: formats.Array, Items: []*formats.Node{value}}
			}
			rest := ed.Path[len(chain):]
			for _, st := range rest[:len(rest)-1] {
				n := &formats.Node{Kind: formats.Object}
				parent.Members = append(parent.Members, formats.Member{Key: st.Key, Value: n})
				parent = n
			}
			parent.Members = append(parent.Members, formats.Member{Key: rest[len(rest)-1].Key, Value: value})
		}
	}
	removeMarked(root, drop, toml)
	for _, m := range merges {
		if err := merge(root, m); err != nil {
			return nil, err
		}
	}
	return root, nil
}

// clone copies a tree; twin, when given, maps every original node to its copy.
func clone(n *formats.Node, twin map[*formats.Node]*formats.Node) *formats.Node {
	c := *n
	c.Items, c.Members = nil, nil
	for _, it := range n.Items {
		c.Items = append(c.Items, clone(it, twin))
	}
	for _, m := range n.Members {
		m.Value = clone(m.Value, twin)
		c.Members = append(c.Members, m)
	}
	if twin != nil {
		twin[n] = &c
	}
	return &c
}

// removeMarked drops the marked nodes. In TOML a table that exists only because of what was
// below it ([a.b] without [a]) goes when nothing is left below it, and so does an emptied array
// of tables: the file no longer names them.
func removeMarked(n *formats.Node, drop map[*formats.Node]bool, toml bool) {
	items := n.Items[:0]
	for _, it := range n.Items {
		if drop[it] {
			continue
		}
		removeMarked(it, drop, toml)
		items = append(items, it)
	}
	n.Items = items
	members := n.Members[:0]
	for _, m := range n.Members {
		if drop[m.Value] {
			continue
		}
		removeMarked(m.Value, drop, toml)
		if toml && vanished(m.Value) {
			continue
		}
		members = append(members, m)
	}
	n.Members = members
}

func vanished(n *formats.Node) bool {
	switch {
	case n.Kind == formats.Object && n.Form == formats.FormImplicit:
		return len(n.Members) == 0
	case n.Kind == formats.Array && n.Form == formats.FormHeader:
		return len(n.Items) == 0
	}
	return false
}

// merge adds the tables of appended TOML text: new keys, new items of arrays of tables, and
// keys inside tables that exist. Anything else would redefine a value.
func merge(dst, src *formats.Node) error {
	for _, m := range src.Members {
		cur := dst.Get(m.Key)
		switch {
		case cur == nil:
			dst.Members = append(dst.Members, formats.Member{Key: m.Key, Value: clone(m.Value, nil)})
		case cur.Kind == formats.Object && m.Value.Kind == formats.Object:
			if err := merge(cur, m.Value); err != nil {
				return err
			}
		case cur.Kind == formats.Array && cur.Form == formats.FormHeader &&
			m.Value.Kind == formats.Array && m.Value.Form == formats.FormHeader:
			for _, it := range m.Value.Items {
				cur.Items = append(cur.Items, clone(it, nil))
			}
		default:
			return unsafef("the appended text redefines %q", m.Key)
		}
	}
	return nil
}

// equal compares two trees by value: kinds, scalars, items in order, and members regardless of
// order (TOML puts an inserted key where the table's text is, JSON at the end) but with every
// duplicate. It returns where they first differ.
func equal(a, b *formats.Node, at string) (string, bool) {
	if a.Kind != b.Kind || a.Text != b.Text || a.Bool != b.Bool ||
		len(a.Items) != len(b.Items) || len(a.Members) != len(b.Members) {
		return at, false
	}
	for i := range a.Items {
		if p, ok := equal(a.Items[i], b.Items[i], fmt.Sprintf("%s[%d]", at, i)); !ok {
			return p, false
		}
	}
	am, bm := sortedMembers(a), sortedMembers(b)
	for i := range am {
		if am[i].Key != bm[i].Key {
			return fmt.Sprintf("%s.%q", at, am[i].Key), false
		}
		if p, ok := equal(am[i].Value, bm[i].Value, fmt.Sprintf("%s.%q", at, am[i].Key)); !ok {
			return p, false
		}
	}
	return "", true
}

func sortedMembers(n *formats.Node) []formats.Member {
	out := slices.Clone(n.Members)
	slices.SortStableFunc(out, func(x, y formats.Member) int { return cmp.Compare(x.Key, y.Key) })
	return out
}
