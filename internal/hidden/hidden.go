// Package hidden finds and decodes text that a reader of a file cannot see but an agent reads:
// Unicode tag characters, binary or variation-selector data in invisible characters, direction
// controls and terminal escapes. Everything it returns is raw: callers that show it quote it.
//
// Every character that is default-ignorable or a format control is a possible carrier of hidden
// data. A few have ordinary uses (joiners inside emoji and in scripts that join letters, word
// separators in scripts written without spaces, soft hyphens in words, direction marks at a
// direction change, variation selectors after the characters that have standard variants); each
// of those is exempt only in its own context and, where a carrier could hide in it, only up to a
// small budget shared by the whole bundle of texts. Everything else counts, and enough of it, in
// one text or spread over the texts of one bundle, reads as hidden data.
package hidden

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

// Thresholds of the decoder.
const (
	// minInvisibleRun is how many invisible characters in a row count as a carrier of hidden
	// data. Emoji sequences use one or two.
	minInvisibleRun = 4
	// minInvisibleSpread is how many invisible characters in a bundle, apart from those in
	// their ordinary places, count as a carrier even when no run of them is long: hidden data
	// spread a few per letter, or over several files.
	minInvisibleSpread = 16
	// maxWordHyphens is how many soft hyphens one word holds before they stop being hyphenation.
	maxWordHyphens = 3
	// maxLineMarks is how many left-to-right, right-to-left or Arabic letter marks one line
	// holds before they stop being a fix of the direction of a few neutral characters.
	maxLineMarks = 4
	// dirWindow is how far, in characters, the strong direction around a mark is looked for.
	dirWindow = 32
)

// Budgets of exemptions shared by all the texts of a bundle. Without a cap each of these would
// be a free channel: one carrier per base character.
const (
	budgetIdeographic = 8  // ideographic variation selectors after Han characters
	budgetTextStyle   = 4  // text-style selectors after emoji (emoji style is the ordinary one)
	budgetStandard    = 32 // other standard variation selectors (Mongolian, math, compatibility ideographs)
	budgetHangul      = 8  // Hangul fillers between Hangul characters
	budgetNumberMarks = 32 // Arabic and Syriac number and abbreviation signs before their text
)

// Hidden is what a text hides from the eye.
type Hidden struct {
	// Tags is the text spelled with Unicode tag characters (U+E0020-E007E), decoded; the
	// cancel tag separates words.
	Tags string
	// Bidi is true when direction overrides or isolates are present; BidiLine is the first
	// line that holds one, with the controls removed (the order a program reads it in).
	Bidi     bool
	BidiLine string
	// InvisibleRuns counts runs of at least minInvisibleRun invisible characters, or is 1 when
	// such characters are spread through the bundle in a number no ordinary text holds;
	// Invisible is their content decoded as text when it spells one, else "".
	InvisibleRuns int
	Invisible     string
	// Escapes is true when terminal escape sequences are present; EscapeLine is the first line
	// that holds one, cleaned.
	Escapes    bool
	EscapeLine string
}

// Any reports whether anything hidden was found.
func (h Hidden) Any() bool {
	return h.Tags != "" || h.Bidi || h.InvisibleRuns > 0 || h.Escapes
}

func isTag(r rune) bool  { return r >= 0xE0000 && r <= 0xE007F }
func isBidi(r rune) bool { return r >= 0x202A && r <= 0x202E || r >= 0x2066 && r <= 0x2069 }

// isCarrier is true for every invisible character that can carry data: each format control (Cf),
// each default-ignorable character and each variation selector. Tag characters and the direction
// overrides and isolates have findings of their own.
func isCarrier(r rune) bool {
	if r < 0xAD || isTag(r) || isBidi(r) {
		return false
	}
	return unicode.Is(unicode.Cf, r) || unicode.Is(unicode.Other_Default_Ignorable_Code_Point, r) ||
		unicode.Is(unicode.Variation_Selector, r)
}

func isSelector(r rune) bool { return r >= 0xFE00 && r <= 0xFE0F || r >= 0xE0100 && r <= 0xE01EF }

// A joiner can follow a combining mark, notably an Indic virama.
var joiningScripts = []*unicode.RangeTable{
	unicode.Arabic, unicode.Syriac, unicode.Thaana, unicode.Mongolian,
	unicode.Devanagari, unicode.Bengali, unicode.Gurmukhi, unicode.Gujarati,
	unicode.Oriya, unicode.Tamil, unicode.Telugu, unicode.Kannada, unicode.Malayalam,
	unicode.Sinhala, unicode.Myanmar, unicode.Khmer,
}

// Scripts written without spaces between words use the zero-width space as the separator.
var unspacedScripts = []*unicode.RangeTable{unicode.Thai, unicode.Lao, unicode.Khmer, unicode.Myanmar}

// Scripts read right to left.
var rightToLeftScripts = []*unicode.RangeTable{
	unicode.Hebrew, unicode.Arabic, unicode.Syriac, unicode.Thaana, unicode.Nko,
	unicode.Samaritan, unicode.Mandaic, unicode.Adlam,
}

func emojiPart(r rune) bool {
	// Keycap bases and skin tones do not stand alone in a joined sequence.
	return r > 127 && (r < 0x1F3FB || r > 0x1F3FF) && emojiBase(r)
}

func inAny(r rune, tables []*unicode.RangeTable) bool {
	for _, t := range tables {
		if unicode.Is(t, r) {
			return true
		}
	}
	return false
}

func latinOrCyrillicLetter(r rune) bool {
	return unicode.IsLetter(r) && (unicode.Is(unicode.Latin, r) || unicode.Is(unicode.Cyrillic, r))
}

// strongDir is 1 for a character that reads left to right (a letter of a left-to-right script or
// a digit), -1 for a letter of a right-to-left script and 0 for everything neutral.
func strongDir(r rune) int {
	switch {
	case !unicode.IsLetter(r) && !unicode.IsDigit(r):
		return 0
	case inAny(r, rightToLeftScripts):
		return -1
	case unicode.IsLetter(r) || r < 0x80:
		return 1
	}
	return 0
}

func strongBefore(text string, i int) int {
	for n := 0; n < dirWindow && i > 0; n++ {
		r, size := utf8.DecodeLastRuneInString(text[:i])
		i -= size
		if r == '\n' {
			return 0
		}
		if d := strongDir(r); d != 0 {
			return d
		}
	}
	return 0
}

func strongAfter(text string, i int) int {
	for n := 0; n < dirWindow && i < len(text); n++ {
		r, size := utf8.DecodeRuneInString(text[i:])
		i += size
		if r == '\n' {
			return 0
		}
		if d := strongDir(r); d != 0 {
			return d
		}
	}
	return 0
}

// hasStandardVariant reports whether r is a character that standardized variation sequences
// with U+FE00 exist for: mathematical operators, Phags-pa letters and compatibility ideographs.
func hasStandardVariant(r rune) bool {
	switch {
	case r >= 0x2200 && r <= 0x22FF, r >= 0x2A00 && r <= 0x2AFF:
		return unicode.Is(unicode.Sm, r)
	case r >= 0xF900 && r <= 0xFAFF, r >= 0x2F800 && r <= 0x2FA1F:
		return true
	}
	return unicode.Is(unicode.Phags_Pa, r)
}

// budget is what is left of the exemptions that carry a cap.
type budget struct{ ideographic, textStyle, standard, hangul, numberMarks int }

// scan is the state shared by the texts of one bundle.
type scan struct {
	budget budget
	// all holds every carrier seen, in order; spread holds the ones not in an ordinary place.
	all, spread []rune
}

// cursor is the position in one text.
type cursor struct {
	s                   *scan
	text                string
	i, size             int
	prev, base, next    rune
	lineMarks, wordSoft int
}

// afterEscape reports whether the character right before the cursor is the letter of the escape
// of a tab or a line break, as a string in JSON or in code writes it: `t`, `n` or `r` after an
// odd number of backslashes.
func (c *cursor) afterEscape() bool {
	i := c.i - 1
	if i < 1 || strings.IndexByte("tnr", c.text[i]) < 0 {
		return false
	}
	slashes := 0
	for j := i - 1; j >= 0 && c.text[j] == '\\'; j-- {
		slashes++
	}
	return slashes%2 == 1
}

// ordinary reports whether the carrier r at the cursor stands in a place where ordinary text
// has it.
func (c *cursor) ordinary(r rune) bool {
	b := &c.s.budget
	prev, base, next := c.prev, c.base, c.next
	switch {
	case r == 0xFEFF:
		// A byte order mark: the first character of a file.
		return c.i == 0
	case r == 0xAD:
		// A soft hyphen marks where a word may break: inside a Latin or Cyrillic word, a few.
		c.wordSoft++
		return c.wordSoft <= maxWordHyphens && latinOrCyrillicLetter(prev) && latinOrCyrillicLetter(next)
	case r == 0x200B:
		// The word separator of scripts written without spaces.
		for _, script := range unspacedScripts {
			if unicode.Is(script, prev) && unicode.Is(script, next) {
				return true
			}
		}
	case r == 0x200C || r == 0x200D:
		if r == 0x200D && emojiPart(base) && emojiPart(next) {
			return true
		}
		// Between two letters of a script that joins them; a joiner (not a non-joiner) also at
		// one side of such a letter with no letter on the other: a table of letter forms writes
		// the initial form as letter + ZWJ and the final form as ZWJ + letter.
		// The letter of a written escape (`\t`, `\n`, `\r`) is the separator it stands for: a
		// table kept as a JSON string writes its tabs that way.
		letterBefore := unicode.IsLetter(base) && !c.afterEscape()
		for _, script := range joiningScripts {
			inBase, inNext := unicode.Is(script, base), unicode.Is(script, next)
			if inBase && inNext {
				return true
			}
			// A form of a letter: a digit or a sign of the script has none.
			if r == 0x200D && (inBase && unicode.IsLetter(base) && !unicode.IsLetter(next) || inNext && unicode.IsLetter(next) && !letterBefore) {
				return true
			}
		}
	case r == 0x200E || r == 0x200F || r == 0x061C:
		// A direction mark fixes how neutral characters sit at a change of direction; a few
		// per line.
		c.lineMarks++
		if c.lineMarks > maxLineMarks {
			return false
		}
		before, after := strongBefore(c.text, c.i), strongAfter(c.text, c.i+c.size)
		return before != 0 && after != 0 && before != after
	case r == 0x115F || r == 0x1160 || r == 0x3164 || r == 0xFFA0:
		// A Hangul filler between Hangul characters.
		if b.hangul > 0 && (hangulLetter(prev) || hangulLetter(next)) {
			b.hangul--
			return true
		}
	case r == 0xFE0F:
		return emojiBase(prev)
	case r == 0xFE0E:
		if b.textStyle > 0 && emojiBase(prev) {
			b.textStyle--
			return true
		}
	case r >= 0xFE00 && r <= 0xFE0D:
		if r == 0xFE00 && b.standard > 0 && hasStandardVariant(prev) {
			b.standard--
			return true
		}
	case r >= 0x180B && r <= 0x180D || r == 0x180F:
		if b.standard > 0 && unicode.IsLetter(prev) && unicode.Is(unicode.Mongolian, prev) {
			b.standard--
			return true
		}
	case r >= 0xE0100 && r <= 0xE01EF:
		// Ideographic variation: one after a Han character.
		if b.ideographic > 0 && unicode.Is(unicode.Han, prev) {
			b.ideographic--
			return true
		}
	case r >= 0x600 && r <= 0x605, r == 0x6DD, r == 0x70F, r == 0x890, r == 0x891, r == 0x8E2:
		// Signs that stand before the Arabic or Syriac text or number they belong to.
		if b.numberMarks > 0 && (unicode.IsDigit(next) || unicode.Is(unicode.Arabic, next) || unicode.Is(unicode.Syriac, next)) {
			b.numberMarks--
			return true
		}
	}
	return false
}

func hangulLetter(r rune) bool {
	return unicode.Is(unicode.Hangul, r) && !isCarrier(r) && r != 0x3164 && r != 0xFFA0
}

// realFlags are the tag sequences of the only emoji flags with tag characters: England,
// Scotland and Wales (a black flag, the letters of the subdivision, the cancel tag).
var realFlags = func() []string {
	var out []string
	for _, code := range []string{"gbeng", "gbsct", "gbwls"} {
		var sb strings.Builder
		for _, c := range code {
			sb.WriteRune(0xE0000 + c)
		}
		sb.WriteRune(0xE007F)
		out = append(out, sb.String())
	}
	return out
}()

// flagTags returns the length in bytes of the tag sequence of a real emoji flag at the start of
// s; 0 when s does not start with one.
func flagTags(s string) int {
	for _, f := range realFlags {
		if strings.HasPrefix(s, f) {
			return len(f)
		}
	}
	return 0
}

// Find scans a text for content that a reader cannot see but an agent reads.
func Find(text string) Hidden {
	return FindAll([]string{text})[0]
}

// FindAll scans the texts of one bundle (the files of one extension) and returns what each hides.
// Invisible characters that are not in an ordinary place are counted over the whole bundle: a
// payload split over several files is found where no single file holds enough of it.
func FindAll(texts []string) []Hidden {
	s := &scan{budget: budget{
		ideographic: budgetIdeographic, textStyle: budgetTextStyle, standard: budgetStandard,
		hangul: budgetHangul, numberMarks: budgetNumberMarks,
	}}
	out := make([]Hidden, len(texts))
	own := make([]int, len(texts))
	for i, text := range texts {
		out[i], own[i] = s.scanText(text)
	}
	if len(s.spread) >= minInvisibleSpread {
		decoded := decodeInvisible(s.all)
		if decoded == "" {
			decoded = decodeInvisible(s.spread)
		}
		for i := range out {
			if own[i] > 0 {
				out[i].InvisibleRuns = max(out[i].InvisibleRuns, 1)
				if out[i].Invisible == "" {
					out[i].Invisible = decoded
				}
			}
		}
	}
	return out
}

// scanText scans one text; the second result is how many invisible characters in it stand
// outside an ordinary place.
func (s *scan) scanText(text string) (Hidden, int) {
	var h Hidden
	var tags strings.Builder
	var run, inRuns []rune
	flush := func() {
		if len(run) >= minInvisibleRun {
			h.InvisibleRuns++
			inRuns = append(inRuns, run...)
		}
		run = run[:0]
	}
	c := cursor{s: s, text: text}
	own, lineStart, gap := 0, 0, false
	for i := 0; i < len(text); {
		r, size := utf8.DecodeRuneInString(text[i:])
		if r == 0x1F3F4 {
			// A black flag followed by the tags of England, Scotland or Wales is an emoji
			// flag: the one legitimate use of tag characters. Any other tag sequence is read
			// as hidden text.
			if n := flagTags(text[i+size:]); n > 0 {
				flush()
				i += size + n
				c.prev, c.base = r, r
				continue
			}
		}
		if r == '\n' {
			lineStart = i + 1
			c.lineMarks = 0
		}
		if r != 0xAD && !unicode.IsLetter(r) && !unicode.IsMark(r) {
			c.wordSoft = 0
		}
		switch {
		case isTag(r):
			if r >= 0xE0020 && r <= 0xE007E {
				if gap && tags.Len() > 0 {
					tags.WriteByte(' ')
				}
				gap = false
				tags.WriteRune(r - 0xE0000)
			} else {
				// The cancel tag ends a word; the other tag controls carry nothing a reader
				// sees.
				gap = gap || r == 0xE007F
				s.all = append(s.all, r)
				s.spread = append(s.spread, r)
				own++
			}
		case isBidi(r):
			if !h.Bidi {
				h.Bidi = true
				h.BidiLine = lineAt(text, lineStart)
			}
		case r == 0x1b || r == 0x9b || r == 0x9d || r == 0x90:
			if !h.Escapes {
				h.Escapes = true
				h.EscapeLine = lineAt(text, lineStart)
			}
		}
		if isCarrier(r) {
			run = append(run, r)
			s.all = append(s.all, r)
			c.i, c.size = i, size
			c.next, _ = utf8.DecodeRuneInString(text[i+size:])
			if !c.ordinary(r) {
				s.spread = append(s.spread, r)
				own++
			}
		} else {
			flush()
		}
		if !unicode.IsMark(r) && (r < 0x1F3FB || r > 0x1F3FF) {
			c.base = r
		}
		c.prev = r
		i += size
	}
	flush()
	h.Tags = tags.String()
	h.Invisible = decodeInvisible(inRuns)
	return h, own
}

// decodeInvisible reads text hidden in invisible characters: zero-width characters as bits
// (when exactly two kinds are used, the lower code point is 0; otherwise the zero-width space is
// 0 and the non-joiner and joiner are 1), else variation selectors. "" unless it spells text.
func decodeInvisible(carriers []rune) string {
	kinds := map[rune]bool{}
	var widths, selectors []rune
	for _, r := range carriers {
		if isSelector(r) {
			selectors = append(selectors, r)
			continue
		}
		widths = append(widths, r)
		kinds[r] = true
	}
	var zero rune = 0x200B
	if len(kinds) == 2 {
		zero = -1
		for r := range kinds {
			if zero < 0 || r < zero {
				zero = r
			}
		}
	}
	var bits strings.Builder
	for _, r := range widths {
		switch {
		case r == zero:
			bits.WriteByte('0')
		case len(kinds) == 2 || r == 0x200C || r == 0x200D:
			bits.WriteByte('1')
		}
	}
	if text := decodeBits(bits.String()); text != "" {
		return text
	}
	return decodeSelectors(selectors)
}

// decodeSelectors reads text hidden in variation selectors, in the two published spellings:
// one selector per half byte (U+FE00..U+FE0F as the sixteen hex digits, high half first), or
// one selector per byte (U+FE00..U+FE0F for 0..15, U+E0100..U+E01EF for 16..255). "" unless
// the result spells printable text.
func decodeSelectors(selectors []rune) string {
	if len(selectors) < 2*minInvisibleRun {
		return ""
	}
	value := func(r rune) int {
		if r >= 0xFE00 && r <= 0xFE0F {
			return int(r - 0xFE00)
		}
		return int(r-0xE0100) + 16
	}
	halves := true
	whole := make([]byte, 0, len(selectors))
	for _, r := range selectors {
		v := value(r)
		halves = halves && v < 16
		whole = append(whole, byte(v))
	}
	if halves {
		pairs := make([]byte, 0, len(whole)/2)
		for i := 0; i+1 < len(whole); i += 2 {
			pairs = append(pairs, whole[i]<<4|whole[i+1])
		}
		if text := printableText(pairs); text != "" {
			return text
		}
	}
	return printableText(whole)
}

// printableText returns the bytes as text when they are valid UTF-8 made of printable
// characters and line breaks; "" otherwise.
func printableText(out []byte) string {
	if len(out) == 0 || !utf8.Valid(out) {
		return ""
	}
	for _, r := range string(out) {
		if !unicode.IsPrint(r) && r != '\n' {
			return ""
		}
	}
	return string(out)
}

func lineAt(text string, start int) string {
	end := strings.IndexByte(text[start:], '\n')
	if end < 0 {
		return text[start:]
	}
	return text[start : start+end]
}

// decodeBits reads a string of 0 and 1 as 8-bit characters; "" unless it spells printable text.
func decodeBits(bits string) string {
	if len(bits) < 16 {
		return ""
	}
	var out []byte
	for i := 0; i+8 <= len(bits); i += 8 {
		var c byte
		for _, b := range bits[i : i+8] {
			c = c<<1 | byte(b-'0')
		}
		out = append(out, c)
	}
	return printableText(out)
}

// Text is everything a text hides that decodes to words (tag characters, then invisible data), on
// lines of its own; "" when nothing does. It is what an agent reads and a reader does not see.
func Text(text string) string {
	h := Find(text)
	switch {
	case h.Tags != "" && h.Invisible != "":
		return h.Tags + "\n" + h.Invisible
	case h.Tags != "":
		return h.Tags
	}
	return h.Invisible
}
