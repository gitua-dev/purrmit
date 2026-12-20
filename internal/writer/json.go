package writer

import (
	"bytes"
	"slices"
	"strings"

	"github.com/gitua-dev/purrmit/internal/formats"
)

// jsonText is a JSON or JSONC source with the scanning the splicer needs.
type jsonText struct {
	src   []byte
	jsonc bool
	st    style
}

// skip returns the first offset at or after i that is not white space or a comment.
func (t *jsonText) skip(i int) int {
	for i < len(t.src) {
		c := t.src[i]
		switch {
		case c == ' ' || c == '\t' || c == '\n' || c == '\r':
			i++
		case c == '/' && t.jsonc && i+1 < len(t.src) && t.src[i+1] == '/':
			end := bytes.IndexByte(t.src[i:], '\n')
			if end < 0 {
				return len(t.src)
			}
			i += end + 1
		case c == '/' && t.jsonc && i+1 < len(t.src) && t.src[i+1] == '*':
			end := bytes.Index(t.src[i+2:], []byte("*/"))
			if end < 0 {
				return len(t.src)
			}
			i += end + 4
		default:
			return i
		}
	}
	return i
}

// restOfLine returns the offset of the line break after i when only spaces, tabs and comments
// follow on the line (len(src) at the end of the file), or -1.
func (t *jsonText) restOfLine(i int) int {
	for i < len(t.src) {
		c := t.src[i]
		switch {
		case c == ' ' || c == '\t':
			i++
		case c == '\r' && i+1 < len(t.src) && t.src[i+1] == '\n', c == '\n':
			return i
		case c == '/' && t.jsonc && i+1 < len(t.src) && t.src[i+1] == '/':
			end := bytes.IndexByte(t.src[i:], '\n')
			if end < 0 {
				return len(t.src)
			}
			i += end
			if i > 0 && t.src[i-1] == '\r' {
				i--
			}
			return i
		case c == '/' && t.jsonc && i+1 < len(t.src) && t.src[i+1] == '*':
			end := bytes.Index(t.src[i+2:], []byte("*/"))
			if end < 0 || bytes.IndexByte(t.src[i:i+2+end], '\n') >= 0 {
				return -1
			}
			i += end + 4
		default:
			return -1
		}
	}
	return len(t.src)
}

// afterBreak returns the offset just past the line break at i.
func (t *jsonText) afterBreak(i int) int {
	if i < len(t.src) && t.src[i] == '\r' {
		i++
	}
	if i < len(t.src) && t.src[i] == '\n' {
		i++
	}
	return i
}

func lineStart(src []byte, i int) int {
	return bytes.LastIndexByte(src[:i], '\n') + 1
}

func blank(b []byte) bool {
	return len(bytes.Trim(b, " \t")) == 0
}

// startsLine reports whether only spaces and tabs precede i on its line; it returns the line's
// indentation.
func startsLine(src []byte, i int) (string, bool) {
	ls := lineStart(src, i)
	if ls == 0 && bytes.HasPrefix(src, bomBytes) {
		ls = len(bomBytes)
	}
	if ls > i || !blank(src[ls:i]) {
		return "", false
	}
	return string(src[ls:i]), true
}

var bomBytes = []byte{0xef, 0xbb, 0xbf}

// elements are the members (from the key) or items of a container, as byte ranges.
func elements(n *formats.Node) [][2]int {
	var out [][2]int
	if n.Kind == formats.Object {
		for _, m := range n.Members {
			out = append(out, [2]int{m.KeyStart, m.Value.End})
		}
		return out
	}
	for _, it := range n.Items {
		out = append(out, [2]int{it.Start, it.End})
	}
	return out
}

// comma returns the offset of the comma after the element ending at end, or -1.
func (t *jsonText) comma(end int) int {
	j := t.skip(end)
	if j < len(t.src) && t.src[j] == ',' {
		return j
	}
	return -1
}

// lineSpan widens [s, e) of an element to its whole line(s) when it stands alone on them (with
// a comment that ends its last line); otherwise it takes the spaces on one side, so that
// `[1, 2, 3]` loses `2, ` and not more.
func (t *jsonText) lineSpan(s, e int, spacesLeft bool) (int, int) {
	if _, ok := startsLine(t.src, s); ok {
		if br := t.restOfLine(e); br >= 0 {
			return lineStart(t.src, s), t.afterBreak(br)
		}
	}
	if spacesLeft {
		for s > 0 && (t.src[s-1] == ' ' || t.src[s-1] == '\t') {
			s--
		}
		return s, e
	}
	for e < len(t.src) && (t.src[e] == ' ' || t.src[e] == '\t') {
		e++
	}
	return s, e
}

// spliceJSON computes the splices of all edits and returns the new source and the removed text
// of each OpDelete.
func spliceJSON(doc *formats.Doc, edits []Edit, plan *Plan) ([]byte, []string, error) {
	t := &jsonText{src: doc.Source, jsonc: doc.Format == formats.JSONC, st: detectStyle(doc.Source)}
	removed := make([]string, len(edits))
	deletes := map[*formats.Node]map[int]bool{}
	adds := &additions{at: map[*formats.Node][]addition{}}
	var spans []span
	for i, ed := range edits {
		if ed.Op != OpAppendText && len(ed.Path) == 0 {
			return nil, nil, unsafef("an edit without a path")
		}
		chain, found, err := resolve(doc.Root, ed.Path)
		if err != nil {
			return nil, nil, err
		}
		switch ed.Op {
		case OpDelete:
			if !found {
				return nil, nil, ErrNotFound
			}
			at := chain[len(chain)-1]
			if deletes[at.parent] == nil {
				deletes[at.parent] = map[int]bool{}
			}
			if deletes[at.parent][at.index] {
				return nil, nil, unsafef("%s is deleted twice", ed.Path)
			}
			deletes[at.parent][at.index] = true
			removed[i] = string(doc.Source[at.node.Start:at.node.End])
		case OpSet:
			if ed.Value == nil {
				return nil, nil, unsafef("set without a value")
			}
			if found {
				at := chain[len(chain)-1]
				indent := lineIndent(doc.Source, at.node.Start)
				spans = append(spans, span{start: at.node.Start, end: at.node.End, text: renderJSON(ed.Value, indent, t.st)})
				continue
			}
			if err := adds.missing(doc.Root, chain, ed.Path, ed.Value); err != nil {
				return nil, nil, err
			}
		case OpAppend:
			if ed.Value == nil {
				return nil, nil, unsafef("append without a value")
			}
			if !found {
				if err := adds.missing(doc.Root, chain, ed.Path, &Value{node: &formats.Node{Kind: formats.Array, Items: []*formats.Node{ed.Value.node}}, raw: wrapRaw(ed.Value)}); err != nil {
					return nil, nil, err
				}
				continue
			}
			arr := chain[len(chain)-1].node
			if arr.Kind != formats.Array {
				return nil, nil, unsafef("%s is not an array", ed.Path)
			}
			adds.add(arr, "", ed.Value)
		default:
			return nil, nil, unsafef("this edit is for TOML files")
		}
	}
	for parent, idx := range deletes {
		if _, ok := adds.at[parent]; ok {
			return nil, nil, unsafef("one plan both adds to and deletes from the same place")
		}
		spans = append(spans, t.deleteSpans(parent, idx)...)
	}
	for _, n := range adds.order {
		spans = append(spans, t.insert(n, adds.at[n])...)
	}
	out, err := plan.applySpans(doc.Source, spans)
	return out, removed, err
}

// wrapRaw keeps a raw appended item raw inside the new array.
func wrapRaw(v *Value) string {
	if v.raw == "" {
		return ""
	}
	return "[" + v.raw + "]"
}

func lineIndent(src []byte, i int) string {
	ls := lineStart(src, i)
	j := ls
	for j < i && (src[j] == ' ' || src[j] == '\t') {
		j++
	}
	return string(src[ls:j])
}

// deleteSpans removes the elements idx of a container with their commas and lines.
func (t *jsonText) deleteSpans(n *formats.Node, idx map[int]bool) []span {
	if t.jsonc {
		return t.deleteJSONC(n, idx)
	}
	els := elements(n)
	last := -1
	for i := range els {
		if !idx[i] {
			last = i
		}
	}
	if last < 0 {
		// Everything goes: the container becomes empty, {} or [].
		return []span{{start: n.Start + 1, end: n.End - 1}}
	}
	var out []span
	for i, el := range els {
		if !idx[i] || i > last {
			continue
		}
		s, e := t.lineSpan(el[0], t.comma(el[1])+1, false)
		out = append(out, span{start: s, end: e})
	}
	if last == len(els)-1 {
		return out
	}
	// Everything after the last kept element goes as one run, with a trailing comma; the
	// comma after the last kept one goes on its own, so a comment after it stays.
	prev := t.comma(els[last][1])
	out = append(out, span{start: prev, end: prev + 1})
	end := els[len(els)-1][1]
	if c := t.comma(end); c >= 0 {
		end = c + 1
	}
	s, e := t.lineSpan(els[last+1][0], end, true)
	return append(out, span{start: s, end: e})
}

// An own-line comment belongs to the container. A comment on the member's line after its
// comma belongs to the member. A comma across detached trivia is removed as its own span.
func (t *jsonText) deleteJSONC(n *formats.Node, idx map[int]bool) []span {
	els := elements(n)
	var out []span
	lastKept := -1
	for i, el := range els {
		if !idx[i] {
			lastKept = i
			continue
		}
		s, end := el[0], el[1]
		comma := t.comma(end)
		switch {
		case comma >= 0 && blank(t.src[end:comma]):
			s, end = t.lineSpan(s, comma+1, false)
		case comma >= 0:
			out = append(out, span{start: comma, end: comma + 1})
		default:
			lineEnd := end
			for lineEnd < len(t.src) && (t.src[lineEnd] == ' ' || t.src[lineEnd] == '\t') {
				lineEnd++
			}
			if next := t.afterBreak(lineEnd); next > lineEnd {
				if _, alone := startsLine(t.src, s); alone {
					s, end = lineStart(t.src, s), next
				}
			}
		}
		out = append(out, span{start: s, end: end})
	}
	if lastKept >= 0 && lastKept < len(els)-1 && t.comma(els[len(els)-1][1]) < 0 {
		// Keep the original trailing-comma style. Remove just the separator after the survivor.
		comma := t.comma(els[lastKept][1])
		out = append(out, span{start: comma, end: comma + 1})
	}
	if lastKept < 0 && t.onlyBlankLeft(n, out) {
		// Everything goes and no comment stays: the container becomes {} or [], as in JSON, so
		// that the undo of an add into an empty container gives its bytes back.
		return []span{{start: n.Start + 1, end: n.End - 1}}
	}
	return out
}

// onlyBlankLeft reports whether the inside of container n holds only white space once spans are
// taken out.
func (t *jsonText) onlyBlankLeft(n *formats.Node, spans []span) bool {
	cut := make([]bool, n.End-n.Start)
	for _, s := range spans {
		for i := max(s.start, n.Start+1); i < min(s.end, n.End-1); i++ {
			cut[i-n.Start] = true
		}
	}
	for i := n.Start + 1; i < n.End-1; i++ {
		if !cut[i-n.Start] && !strings.ContainsRune(" \t\r\n", rune(t.src[i])) {
			return false
		}
	}
	return true
}

// addition is one member (key, value) to add to an object, or one item (key "") to an array.
type addition struct {
	key   string
	value *Value
}

// additions collects what a plan adds, per container in the order of the edits: every addition
// to one container is written as one splice after its last element, so a plan may add several
// members to one object or several items to one array.
type additions struct {
	at    map[*formats.Node][]addition
	order []*formats.Node
}

func (a *additions) add(n *formats.Node, key string, v *Value) {
	if _, ok := a.at[n]; !ok {
		a.order = append(a.order, n)
	}
	a.at[n] = append(a.at[n], addition{key, v})
}

// missing adds the missing part of path: at the deepest object that exists, one member holding
// the rest of the path as nested objects with v at the end. Two edits that would add the same key
// to one object (each its own nested part) are refused: the file would get the key twice.
func (a *additions) missing(root *formats.Node, chain []loc, path Path, v *Value) error {
	parent := root
	if len(chain) > 0 {
		parent = chain[len(chain)-1].node
	}
	rest := path[len(chain):]
	if parent.Kind != formats.Object {
		return unsafef("%s is not under an object", path)
	}
	for _, st := range rest {
		if !st.isKey() {
			return unsafef("%s: an array item that does not exist", path)
		}
	}
	for _, ad := range a.at[parent] {
		if ad.key == rest[0].Key {
			return unsafef("%s: two additions of the same key", path)
		}
	}
	value := v
	for i := len(rest) - 1; i >= 1; i-- {
		value = Object(Member{Key: rest[i].Key, Value: value})
	}
	a.add(parent, rest[0].Key, value)
	return nil
}

// insert adds members to an object, or items to an array, after its last element, in the style
// of the file.
func (t *jsonText) insert(n *formats.Node, adds []addition) []span {
	render := func(indent string) []string {
		out := make([]string, len(adds))
		for i, ad := range adds {
			if n.Kind == formats.Object {
				out[i] = jsonString(ad.key) + ": "
			}
			out[i] += renderJSON(ad.value, indent, t.st)
		}
		return out
	}
	els := elements(n)
	if len(els) == 0 {
		outer := lineIndent(t.src, n.Start)
		inner := outer + t.st.unit
		text := strings.Join(render(inner), ","+t.st.nl+inner)
		if len(bytes.Trim(t.src[n.Start+1:n.End-1], " \t\r\n")) == 0 {
			return []span{{start: n.Start + 1, end: n.End - 1, text: t.st.nl + inner + text + t.st.nl + outer}}
		}
		return []span{{start: n.Start + 1, end: n.Start + 1, text: t.st.nl + inner + text}}
	}
	lastEl := els[len(els)-1]
	c := t.comma(lastEl[1])
	trailing := c >= 0
	indent, alone := startsLine(t.src, lastEl[0])
	if !alone {
		text := strings.Join(render(lineIndent(t.src, lastEl[0])), ", ")
		if trailing {
			return []span{{start: c + 1, end: c + 1, text: " " + text + ","}}
		}
		return []span{{start: lastEl[1], end: lastEl[1], text: ", " + text}}
	}
	text := strings.Join(render(indent), ","+t.st.nl+indent)
	var out []span
	from := lastEl[1]
	if trailing {
		from = c + 1
		text += ","
	} else {
		out = append(out, span{start: lastEl[1], end: lastEl[1], text: ",", seq: 0})
	}
	at := t.restOfLine(from)
	if at < 0 {
		// Something else follows on the line (the closing bracket): the new elements go
		// right after the last one.
		at = from
	}
	return append(out, span{start: at, end: at, text: t.st.nl + indent + text, seq: 1})
}

// applySpans replaces the spans in src; overlapping spans are refused.
func (p *Plan) applySpans(src []byte, spans []span) ([]byte, error) {
	slices.SortStableFunc(spans, func(a, b span) int {
		if a.start != b.start {
			return a.start - b.start
		}
		if (a.start == a.end) != (b.start == b.end) {
			// An insertion before a removal starting at the same offset.
			if a.start == a.end {
				return -1
			}
			return 1
		}
		return a.seq - b.seq
	})
	var b strings.Builder
	pos := 0
	for _, s := range spans {
		if s.start < pos || s.end < s.start || s.end > len(src) {
			return nil, unsafef("the changes overlap")
		}
		b.Write(src[pos:s.start])
		b.WriteString(s.text)
		p.splices = append(p.splices, spliceSize{start: s.start, end: s.end, written: len(s.text)})
		pos = s.end
	}
	b.Write(src[pos:])
	return []byte(b.String()), nil
}
