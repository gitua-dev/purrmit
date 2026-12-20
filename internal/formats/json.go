package formats

import (
	"bytes"
	"strings"
	"unicode/utf16"
	"unicode/utf8"
)

type jsonParser struct {
	data  []byte
	pos   int
	jsonc bool
	depth int
}

func parseJSON(data []byte, format Format) (*Doc, error) {
	p := &jsonParser{data: data, jsonc: format == JSONC}
	doc := &Doc{Format: format, Source: data}
	if bytes.HasPrefix(data, bom) {
		doc.BOM = true
		p.pos = len(bom)
	}
	if err := p.skipSpace(); err != nil {
		return nil, err
	}
	if p.pos >= len(p.data) {
		return nil, p.errorf(p.pos, "the file is empty")
	}
	root, err := p.value()
	if err != nil {
		return nil, err
	}
	if err := p.skipSpace(); err != nil {
		return nil, err
	}
	if p.pos < len(p.data) {
		return nil, p.errorf(p.pos, "unexpected text after the end of the document")
	}
	doc.Root = root
	return doc, nil
}

func (p *jsonParser) errorf(offset int, msg string) *SyntaxError {
	line, col := position(p.data, offset)
	return &SyntaxError{Line: line, Column: col, Offset: offset, Msg: msg}
}

// skipSpace skips white space and, in JSONC, comments.
func (p *jsonParser) skipSpace() error {
	for p.pos < len(p.data) {
		switch c := p.data[p.pos]; {
		case c == ' ' || c == '\t' || c == '\n' || c == '\r':
			p.pos++
		case c == '/' && p.jsonc && p.pos+1 < len(p.data) && p.data[p.pos+1] == '/':
			end := bytes.IndexByte(p.data[p.pos:], '\n')
			if end < 0 {
				p.pos = len(p.data)
			} else {
				p.pos += end + 1
			}
		case c == '/' && p.jsonc && p.pos+1 < len(p.data) && p.data[p.pos+1] == '*':
			end := bytes.Index(p.data[p.pos+2:], []byte("*/"))
			if end < 0 {
				return p.errorf(p.pos, "comment is not closed")
			}
			p.pos += end + 4
		default:
			return nil
		}
	}
	return nil
}

func (p *jsonParser) value() (*Node, error) {
	if p.pos >= len(p.data) {
		return nil, p.errorf(p.pos, "unexpected end of file")
	}
	start := p.pos
	switch c := p.data[p.pos]; {
	case c == '{':
		return p.object()
	case c == '[':
		return p.array()
	case c == '"':
		s, err := p.str()
		if err != nil {
			return nil, err
		}
		return &Node{Kind: String, Text: s, Start: start, End: p.pos}, nil
	case c == '-' || (c >= '0' && c <= '9'):
		return p.number()
	case p.keyword("true"):
		return &Node{Kind: Bool, Bool: true, Start: start, End: p.pos}, nil
	case p.keyword("false"):
		return &Node{Kind: Bool, Start: start, End: p.pos}, nil
	case p.keyword("null"):
		return &Node{Kind: Null, Start: start, End: p.pos}, nil
	}
	return nil, p.errorf(p.pos, "unexpected character")
}

func (p *jsonParser) keyword(word string) bool {
	if bytes.HasPrefix(p.data[p.pos:], []byte(word)) {
		p.pos += len(word)
		return true
	}
	return false
}

func (p *jsonParser) enter() error {
	p.depth++
	if p.depth > MaxDepth {
		return p.errorf(p.pos, "nesting is too deep")
	}
	return nil
}

func (p *jsonParser) object() (*Node, error) {
	if err := p.enter(); err != nil {
		return nil, err
	}
	defer func() { p.depth-- }()
	n := &Node{Kind: Object, Start: p.pos}
	p.pos++ // {
	for first := true; ; first = false {
		if err := p.skipSpace(); err != nil {
			return nil, err
		}
		if p.pos >= len(p.data) {
			return nil, p.errorf(p.pos, "object is not closed")
		}
		if p.data[p.pos] == '}' && (first || p.jsonc) {
			p.pos++
			n.End = p.pos
			return n, nil
		}
		if p.data[p.pos] != '"' {
			return nil, p.errorf(p.pos, "expected a key in double quotes")
		}
		m := Member{KeyStart: p.pos}
		key, err := p.str()
		if err != nil {
			return nil, err
		}
		m.Key, m.KeyEnd = key, p.pos
		if err := p.skipSpace(); err != nil {
			return nil, err
		}
		if p.pos >= len(p.data) || p.data[p.pos] != ':' {
			return nil, p.errorf(p.pos, "expected a colon after the key")
		}
		p.pos++
		if err := p.skipSpace(); err != nil {
			return nil, err
		}
		if m.Value, err = p.value(); err != nil {
			return nil, err
		}
		n.Members = append(n.Members, m)
		if err := p.skipSpace(); err != nil {
			return nil, err
		}
		if p.pos >= len(p.data) {
			return nil, p.errorf(p.pos, "object is not closed")
		}
		switch p.data[p.pos] {
		case ',':
			p.pos++
		case '}':
			p.pos++
			n.End = p.pos
			return n, nil
		default:
			return nil, p.errorf(p.pos, "expected a comma or a closing brace")
		}
	}
}

func (p *jsonParser) array() (*Node, error) {
	if err := p.enter(); err != nil {
		return nil, err
	}
	defer func() { p.depth-- }()
	n := &Node{Kind: Array, Start: p.pos}
	p.pos++ // [
	for first := true; ; first = false {
		if err := p.skipSpace(); err != nil {
			return nil, err
		}
		if p.pos >= len(p.data) {
			return nil, p.errorf(p.pos, "array is not closed")
		}
		if p.data[p.pos] == ']' && (first || p.jsonc) {
			p.pos++
			n.End = p.pos
			return n, nil
		}
		item, err := p.value()
		if err != nil {
			return nil, err
		}
		n.Items = append(n.Items, item)
		if err := p.skipSpace(); err != nil {
			return nil, err
		}
		if p.pos >= len(p.data) {
			return nil, p.errorf(p.pos, "array is not closed")
		}
		switch p.data[p.pos] {
		case ',':
			p.pos++
		case ']':
			p.pos++
			n.End = p.pos
			return n, nil
		default:
			return nil, p.errorf(p.pos, "expected a comma or a closing bracket")
		}
	}
}

func (p *jsonParser) number() (*Node, error) {
	start := p.pos
	digits := func() int {
		from := p.pos
		for p.pos < len(p.data) && p.data[p.pos] >= '0' && p.data[p.pos] <= '9' {
			p.pos++
		}
		return p.pos - from
	}
	if p.data[p.pos] == '-' {
		p.pos++
	}
	intStart := p.pos
	if digits() == 0 {
		return nil, p.errorf(p.pos, "malformed number")
	}
	if p.data[intStart] == '0' && p.pos-intStart > 1 {
		return nil, p.errorf(intStart, "a number cannot start with zero")
	}
	if p.pos < len(p.data) && p.data[p.pos] == '.' {
		p.pos++
		if digits() == 0 {
			return nil, p.errorf(p.pos, "malformed number")
		}
	}
	if p.pos < len(p.data) && (p.data[p.pos] == 'e' || p.data[p.pos] == 'E') {
		p.pos++
		if p.pos < len(p.data) && (p.data[p.pos] == '+' || p.data[p.pos] == '-') {
			p.pos++
		}
		if digits() == 0 {
			return nil, p.errorf(p.pos, "malformed number")
		}
	}
	return &Node{Kind: Number, Text: string(p.data[start:p.pos]), Start: start, End: p.pos}, nil
}

// str parses a string literal starting at the opening quote and returns its decoded value.
func (p *jsonParser) str() (string, error) {
	start := p.pos
	p.pos++ // opening quote
	// Fast path: no escapes.
	for i := p.pos; i < len(p.data); i++ {
		c := p.data[i]
		if c == '"' {
			s := string(p.data[p.pos:i])
			p.pos = i + 1
			return strings.ToValidUTF8(s, string(utf8.RuneError)), nil
		}
		if c == '\\' {
			break
		}
		if c < 0x20 {
			return "", p.errorf(i, "control character inside a string")
		}
	}
	var b strings.Builder
	for p.pos < len(p.data) {
		c := p.data[p.pos]
		switch {
		case c == '"':
			p.pos++
			return strings.ToValidUTF8(b.String(), string(utf8.RuneError)), nil
		case c < 0x20:
			return "", p.errorf(p.pos, "control character inside a string")
		case c != '\\':
			b.WriteByte(c)
			p.pos++
		default:
			if p.pos+1 >= len(p.data) {
				return "", p.errorf(start, "string is not closed")
			}
			esc := p.data[p.pos+1]
			p.pos += 2
			switch esc {
			case '"', '\\', '/':
				b.WriteByte(esc)
			case 'b':
				b.WriteByte('\b')
			case 'f':
				b.WriteByte('\f')
			case 'n':
				b.WriteByte('\n')
			case 'r':
				b.WriteByte('\r')
			case 't':
				b.WriteByte('\t')
			case 'u':
				r, ok := p.hex4()
				if !ok {
					return "", p.errorf(p.pos, "malformed \\u escape")
				}
				if utf16.IsSurrogate(r) {
					// A high surrogate must be followed by an escaped low one.
					if p.pos+1 < len(p.data) && p.data[p.pos] == '\\' && p.data[p.pos+1] == 'u' {
						save := p.pos
						p.pos += 2
						if r2, ok := p.hex4(); ok {
							if dec := utf16.DecodeRune(r, r2); dec != utf8.RuneError {
								b.WriteRune(dec)
								continue
							}
						}
						p.pos = save
					}
					r = utf8.RuneError
				}
				b.WriteRune(r)
			default:
				return "", p.errorf(p.pos-2, "unknown escape in a string")
			}
		}
	}
	return "", p.errorf(start, "string is not closed")
}

func (p *jsonParser) hex4() (rune, bool) {
	if p.pos+4 > len(p.data) {
		return 0, false
	}
	var r rune
	for _, c := range p.data[p.pos : p.pos+4] {
		r <<= 4
		switch {
		case c >= '0' && c <= '9':
			r |= rune(c - '0')
		case c >= 'a' && c <= 'f':
			r |= rune(c-'a') + 10
		case c >= 'A' && c <= 'F':
			r |= rune(c-'A') + 10
		default:
			return 0, false
		}
	}
	p.pos += 4
	return r, true
}
