package writer

import (
	"bytes"
	"slices"
	"strings"

	"github.com/gitua-dev/purrmit/internal/formats"
)

// tomlText is a TOML source with the positions of its table headers.
type tomlText struct {
	src     []byte
	st      style
	headers []int // line starts of every [header] and [[header]], ascending
}

func newTOMLText(doc *formats.Doc) *tomlText {
	t := &tomlText{src: doc.Source, st: detectStyle(doc.Source)}
	var at []int
	collectHeaders(doc.Root, true, &at)
	for _, h := range at {
		t.headers = append(t.headers, t.lineStart(h))
	}
	slices.Sort(t.headers)
	return t
}

// collectHeaders gathers the header offsets of n and of every table below it that has a header.
// Tables made by dotted keys or written inline live inside some header's block and hold none.
func collectHeaders(n *formats.Node, root bool, out *[]int) {
	switch {
	case n.Kind == formats.Object && (root || n.Form == formats.FormHeader || n.Form == formats.FormImplicit):
		if n.Form == formats.FormHeader {
			*out = append(*out, n.HeaderAt)
		}
		for _, m := range n.Members {
			collectHeaders(m.Value, false, out)
		}
	case n.Kind == formats.Array && n.Form == formats.FormHeader:
		for _, it := range n.Items {
			collectHeaders(it, false, out)
		}
	}
}

// restOfLine returns the offset of the line break after i when only spaces, tabs and a comment
// follow on the line (len(src) at the end of the file), or -1.
func (t *tomlText) restOfLine(i int) int {
	for i < len(t.src) {
		switch c := t.src[i]; {
		case c == ' ' || c == '\t':
			i++
		case c == '#':
			end := bytes.IndexByte(t.src[i:], '\n')
			if end < 0 {
				return len(t.src)
			}
			i += end
			if t.src[i-1] == '\r' {
				i--
			}
			return i
		case c == '\n', c == '\r' && i+1 < len(t.src) && t.src[i+1] == '\n':
			return i
		default:
			return -1
		}
	}
	return len(t.src)
}

// lineStart is the start of the line of i, after a byte order mark.
func (t *tomlText) lineStart(i int) int {
	s := lineStart(t.src, i)
	if s == 0 && bytes.HasPrefix(t.src, bomBytes) {
		s = len(bomBytes)
	}
	return s
}

func (t *tomlText) afterBreak(i int) int {
	if i < len(t.src) && t.src[i] == '\r' {
		i++
	}
	if i < len(t.src) && t.src[i] == '\n' {
		i++
	}
	return i
}

// block is the text of the table whose header starts at headerAt: from its header line to the
// next header, without the comment lines that sit right above that next header (they describe
// it). The last block of the file takes the blank lines above its header with it.
func (t *tomlText) block(headerAt int) (int, int) {
	s := t.lineStart(headerAt)
	i, _ := slices.BinarySearch(t.headers, s+1)
	if i >= len(t.headers) {
		return t.blankAbove(s), len(t.src)
	}
	e := t.headers[i]
	for e > s {
		pls := t.lineStart(e - 1)
		line := bytes.TrimLeft(t.src[pls:e], " \t")
		if pls <= s || len(line) == 0 || line[0] != '#' {
			break
		}
		e = pls
	}
	return s, e
}

// blankAbove moves a line start s up over the blank lines right above it (not above the first line).
func (t *tomlText) blankAbove(s int) int {
	for s > 0 && s > t.lineStart(0) {
		pls := t.lineStart(s - 1)
		if len(bytes.Trim(t.src[pls:s], " \t\r\n")) != 0 {
			break
		}
		s = pls
	}
	return s
}

// tableBlocks returns the blocks of a table (or of every item of an array of tables) and of all
// the tables below it.
func (t *tomlText) tableBlocks(n *formats.Node) [][2]int {
	var at []int
	collectHeaders(n, false, &at)
	var out [][2]int
	for _, h := range at {
		s, e := t.block(h)
		out = append(out, [2]int{s, e})
	}
	slices.SortFunc(out, func(a, b [2]int) int { return a[0] - b[0] })
	// Neighbouring blocks may share the blank lines between them: one span covers both.
	merged := out[:0]
	for _, b := range out {
		if n := len(merged); n > 0 && b[0] <= merged[n-1][1] {
			merged[n-1][1] = max(merged[n-1][1], b[1])
			continue
		}
		merged = append(merged, b)
	}
	// A table with tables below it that ends the file is the last block as a whole: the blank
	// lines above its own header go with it, as the last block's do (else the undo of an append
	// leaves one blank line behind).
	if n := len(merged); n > 0 && merged[n-1][1] == len(t.src) {
		merged[n-1][0] = t.blankAbove(merged[n-1][0])
	}
	return merged
}

func spliceTOML(doc *formats.Doc, edits []Edit, plan *Plan) ([]byte, []string, error) {
	t := newTOMLText(doc)
	removed := make([]string, len(edits))
	var spans []span
	var tail []string // blocks appended at the end of the file, in order
	for i, ed := range edits {
		if ed.Op == OpAppendText {
			block, err := t.normalizeBlock(ed.Text)
			if err != nil {
				return nil, nil, err
			}
			add, err := formats.Parse([]byte(ed.Text), formats.TOML)
			if err != nil {
				return nil, nil, unsafef("the appended text does not parse: %v", err)
			}
			if err := merge(clone(doc.Root, nil), add.Root); err != nil {
				return nil, nil, err
			}
			tail = append(tail, block)
			continue
		}
		if len(ed.Path) == 0 {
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
			last := chain[len(chain)-1]
			if last.parent.Kind == formats.Array && last.parent.Form != formats.FormHeader {
				sp, err := t.deleteStringItem(chain[len(chain)-2], last)
				if err != nil {
					return nil, nil, err
				}
				spans = append(spans, sp...)
				removed[i] = string(doc.Source[last.node.Start:last.node.End])
				continue
			}
			sp, text, err := t.deleteSpans(doc.Root, last)
			if err != nil {
				return nil, nil, err
			}
			spans = append(spans, sp...)
			removed[i] = text
		case OpSet:
			if ed.Value == nil {
				return nil, nil, unsafef("set without a value")
			}
			if found && chain[len(chain)-1].node.Kind == formats.Array && ed.Value.node.Kind == formats.Array {
				lit, err := tomlStrings(ed.Value)
				if err != nil {
					return nil, nil, err
				}
				s, e, err := t.arraySpan(chain[len(chain)-1])
				if err != nil {
					return nil, nil, err
				}
				spans = append(spans, span{start: s, end: e, text: lit})
				continue
			}
			lit, err := tomlScalar(ed.Value)
			if err != nil {
				return nil, nil, err
			}
			if found {
				n := chain[len(chain)-1].node
				if n.Kind == formats.Object || n.Kind == formats.Array || n.End <= n.Start {
					return nil, nil, unsafef("%s is not a scalar", ed.Path)
				}
				spans = append(spans, span{start: n.Start, end: n.End, text: lit})
				continue
			}
			sp, block, err := t.insertKey(doc, chain, ed.Path, lit, i)
			if err != nil {
				return nil, nil, err
			}
			spans = append(spans, sp...)
			if block != "" {
				tail = append(tail, block)
			}
		default:
			return nil, nil, unsafef("this edit is for JSON files")
		}
	}
	if len(tail) > 0 {
		spans = append(spans, span{start: len(t.src), end: len(t.src), text: t.joinTail(tail), seq: len(edits) + 1})
	}
	out, err := plan.applySpans(doc.Source, spans)
	return out, removed, err
}

// TOML allows a trailing comma. Keep the preceding separator and all trivia, including comments
// between the selected item and its following comma.
func (t *tomlText) deleteStringItem(array, item loc) ([]span, error) {
	_, end, err := t.arraySpan(array)
	if err != nil {
		return nil, err
	}
	n := item.node
	if !t.quotedString(n) {
		return nil, unsafef("the array item is not a positioned string")
	}
	spans := []span{{start: n.Start, end: n.End}}
	for i := n.End; i < end; i++ {
		switch t.src[i] {
		case ',':
			return append(spans, span{start: i, end: i + 1}), nil
		case ']':
			return spans, nil
		case '#':
			for i < end && t.src[i] != '\n' {
				i++
			}
		case ' ', '\t', '\n', '\r':
		default:
			return nil, unsafef("unexpected text after an array item")
		}
	}
	return nil, unsafef("unclosed array")
}

func (t *tomlText) quotedString(n *formats.Node) bool {
	return n.Kind == formats.String && n.End > n.Start && n.End <= len(t.src) &&
		(t.src[n.Start] == '"' || t.src[n.Start] == '\'') && tomlStringEnd(t.src, n.Start) == n.End
}

// arraySpan finds the text of an inline array written as a key's value (`args = [...]`, on one
// line or several): the reader gives no position for an array, so it is found from the end of the
// key, past "=", to its closing bracket, with strings and comments skipped. Verification of the
// plan checks what this finds.
func (t *tomlText) arraySpan(a loc) (int, int, error) {
	if a.parent.Kind != formats.Object || a.node.Form != 0 {
		return 0, 0, unsafef("the array is not a key's value")
	}
	i := a.parent.Members[a.index].KeyEnd
	if i < len(t.src) && (t.src[i] == '"' || t.src[i] == '\'') {
		i++
	}
	for i < len(t.src) && (t.src[i] == ' ' || t.src[i] == '\t') {
		i++
	}
	if i >= len(t.src) || t.src[i] != '=' {
		return 0, 0, unsafef("no = after the key")
	}
	i++
	for i < len(t.src) && (t.src[i] == ' ' || t.src[i] == '\t') {
		i++
	}
	if i >= len(t.src) || t.src[i] != '[' {
		return 0, 0, unsafef("the value is not an inline array")
	}
	start, depth := i, 0
	for i < len(t.src) {
		switch t.src[i] {
		case '[':
			depth++
		case ']':
			depth--
			if depth == 0 {
				return start, i + 1, nil
			}
		case '#':
			for i < len(t.src) && t.src[i] != '\n' {
				i++
			}
			continue
		case '"', '\'':
			end := tomlStringEnd(t.src, i)
			if end < 0 {
				return 0, 0, unsafef("an unclosed string in the array")
			}
			i = end
			continue
		}
		i++
	}
	return 0, 0, unsafef("an unclosed array")
}

// tomlStringEnd returns the offset just past the string starting at i (basic, literal, and their
// multi-line forms), or -1.
func tomlStringEnd(src []byte, i int) int {
	q := src[i]
	if bytes.HasPrefix(src[i:], []byte{q, q, q}) {
		j := i + 3
		for j < len(src) {
			if q == '"' && src[j] == '\\' {
				j += 2
				continue
			}
			if bytes.HasPrefix(src[j:], []byte{q, q, q}) {
				// Up to two more quotes may close the string with it ("""a""""").
				j += 3
				for k := 0; k < 2 && j < len(src) && src[j] == q; k++ {
					j++
				}
				return j
			}
			j++
		}
		return -1
	}
	for j := i + 1; j < len(src); j++ {
		switch {
		case src[j] == '\n':
			return -1
		case q == '"' && src[j] == '\\':
			j++
		case src[j] == q:
			return j + 1
		}
	}
	return -1
}

// deleteSpans removes the thing at a: a table with its sub-tables, the items of an array of
// tables, one item of it, or a `key = scalar` line of a table with a header (or of the root).
func (t *tomlText) deleteSpans(root *formats.Node, a loc) ([]span, string, error) {
	n := a.node
	switch {
	case n.Kind == formats.Object && (n.Form == formats.FormHeader || n.Form == formats.FormImplicit),
		n.Kind == formats.Array && n.Form == formats.FormHeader:
		blocks := t.tableBlocks(n)
		if len(blocks) == 0 {
			return nil, "", unsafef("the table has no text of its own")
		}
		var sp []span
		var text strings.Builder
		for _, b := range blocks {
			sp = append(sp, span{start: b[0], end: b[1]})
			text.Write(t.src[b[0]:b[1]])
		}
		return sp, text.String(), nil
	case n.Kind == formats.Object || n.Kind == formats.Array:
		return nil, "", unsafef("the entry is written inline or by dotted keys")
	}
	if a.parent != root && a.parent.Form != formats.FormHeader {
		return nil, "", unsafef("the value is inside an inline or dotted table")
	}
	key := a.parent.Members[a.index]
	ks := key.KeyStart
	if ks > 0 && (t.src[ks-1] == '"' || t.src[ks-1] == '\'') {
		ks--
	}
	if _, ok := startsLine(t.src, ks); !ok || n.End <= n.Start {
		return nil, "", unsafef("the key is not alone on its line")
	}
	br := t.restOfLine(n.End)
	if br < 0 {
		return nil, "", unsafef("something follows the value on its line")
	}
	s, e := t.lineStart(ks), t.afterBreak(br)
	return []span{{start: s, end: e}}, string(t.src[s:e]), nil
}

// insertKey adds `key = lit` to the table of path: right under its header, at the top of the
// file for the root, or as a new [table] at the end of the file when the table has no header.
func (t *tomlText) insertKey(doc *formats.Doc, chain []loc, path Path, lit string, seq int) ([]span, string, error) {
	line := tomlKey(path[len(path)-1].Key) + " = " + lit + t.st.nl
	if len(chain) == len(path)-1 {
		parent := doc.Root
		if len(chain) > 0 {
			parent = chain[len(chain)-1].node
		}
		switch {
		case parent.Kind != formats.Object:
			return nil, "", unsafef("%s is not under a table", path)
		case parent == doc.Root:
			at := 0
			if doc.BOM {
				at = len(bomBytes)
			}
			return []span{{start: at, end: at, text: line, seq: seq}}, "", nil
		case parent.Form == formats.FormHeader:
			br := bytes.IndexByte(t.src[parent.HeaderAt:], '\n')
			if br < 0 {
				return []span{{start: len(t.src), end: len(t.src), text: t.st.nl + line, seq: seq}}, "", nil
			}
			at := parent.HeaderAt + br + 1
			return []span{{start: at, end: at, text: line, seq: seq}}, "", nil
		case parent.Form != formats.FormImplicit:
			return nil, "", unsafef("%s is inside an inline or dotted table", path)
		}
	}
	keys := make([]string, 0, len(path)-1)
	for _, st := range path[:len(path)-1] {
		if !st.isKey() {
			return nil, "", unsafef("%s goes through an array", path)
		}
		keys = append(keys, st.Key)
	}
	return nil, "[" + tomlKeys(keys) + "]" + t.st.nl + line, nil
}

// normalizeBlock gives appended text the file's line ending and a final line break.
func (t *tomlText) normalizeBlock(text string) (string, error) {
	text = strings.ReplaceAll(text, "\r\n", "\n")
	text = strings.Trim(text, "\n")
	if strings.TrimSpace(text) == "" {
		return "", unsafef("nothing to append")
	}
	return strings.ReplaceAll(text, "\n", t.st.nl) + t.st.nl, nil
}

// joinTail is the text appended at the end of the file: each block after a blank line.
func (t *tomlText) joinTail(blocks []string) string {
	var b strings.Builder
	body := bytes.TrimPrefix(t.src, bomBytes)
	switch {
	case len(body) == 0:
	case !bytes.HasSuffix(body, []byte("\n")):
		b.WriteString(t.st.nl + t.st.nl)
	case bytes.HasSuffix(body, []byte("\n\n")) || bytes.HasSuffix(body, []byte("\n\r\n")):
	default:
		b.WriteString(t.st.nl)
	}
	for i, bl := range blocks {
		if i > 0 {
			b.WriteString(t.st.nl)
		}
		b.WriteString(bl)
	}
	return b.String()
}
