package checks

import (
	"encoding/binary"
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/gitua-dev/purrmit/internal/sanitize"
)

// Selected single-letter shapes from Unicode UTS #39, adapted to preserve
// Latin case and spelling (including I and m) instead of making skeletons.
// https://www.unicode.org/Public/security/16.0.0/confusables.txt
// © 2024 Unicode, Inc. Unicode License v3, https://www.unicode.org/license.txt
var letterShapes = map[rune]byte{
	'\u0430': 'a', '\u044c': 'b', '\u0441': 'c', '\u0501': 'd', '\u0435': 'e', '\u04bd': 'e',
	'\u04bb': 'h', '\u0456': 'i', '\u0458': 'j', '\u04cf': 'l', '\u043e': 'o', '\u0440': 'p',
	'\u051b': 'q', '\u0433': 'r', '\u0455': 's', '\u0475': 'v', '\u0461': 'w', '\u051d': 'w',
	'\u0445': 'x', '\u0443': 'y', '\u04af': 'y',
	'\u0410': 'A', '\u0412': 'B', '\u0421': 'C', '\u0415': 'E', '\u050c': 'G', '\u041d': 'H',
	'\u0406': 'I', '\u0408': 'J', '\u041a': 'K', '\u04c0': 'l', '\u041c': 'M', '\u041e': 'O',
	'\u0420': 'P', '\u0405': 'S', '\u0422': 'T', '\u0474': 'V', '\u051c': 'W', '\u0425': 'X',
	'\u0423': 'Y', '\u04ae': 'Y',
	'\u03b1': 'a', '\u03f2': 'c', '\u03b9': 'i', '\u03f3': 'j', '\u03bf': 'o', '\u03c3': 'o',
	'\u03c1': 'p', '\u03f1': 'p', '\u03c5': 'u', '\u03bd': 'v', '\u03b3': 'y',
	'\u0391': 'A', '\u0392': 'B', '\u03f9': 'C', '\u0395': 'E', '\u03dc': 'F', '\u0397': 'H',
	'\u0399': 'I', '\u037f': 'J', '\u039a': 'K', '\u039c': 'M', '\u039d': 'N', '\u039f': 'O',
	'\u03a1': 'P', '\u03a4': 'T', '\u03a7': 'X', '\u03a5': 'Y', '\u03d2': 'Y', '\u0396': 'Z',
	// The mathematical alphabets have gaps for earlier letterlike symbols.
	'\u210e': 'h', '\u212c': 'B', '\u2130': 'E', '\u2131': 'F', '\u210b': 'H', '\u2110': 'I',
	'\u2112': 'L', '\u2133': 'M', '\u211b': 'R', '\u212f': 'e', '\u210a': 'g', '\u2134': 'o',
	'\u212d': 'C', '\u210c': 'H', '\u2111': 'I', '\u211c': 'R', '\u2128': 'Z', '\u2102': 'C',
	'\u210d': 'H', '\u2115': 'N', '\u2119': 'P', '\u211a': 'Q', '\u211d': 'R', '\u2124': 'Z',
}

func letterShape(r rune) byte {
	switch {
	case r >= '\uff21' && r <= '\uff3a', r >= '\uff41' && r <= '\uff5a':
		return byte(r - 0xfee0)
	case r >= '\U0001d400' && r <= '\U0001d6a3' && unicode.IsLetter(r):
		i := (r - '\U0001d400') % 52
		if i < 26 {
			return 'A' + byte(i)
		}
		return 'a' + byte(i-26)
	}
	return letterShapes[r]
}

func latinByte(c byte) bool { return c|32 >= 'a' && c|32 <= 'z' }

// Each change records where unchanged bytes resume in the reading and
// in the source. Plain texts share the input string and need no map.
type letterView struct {
	raw, text string
	offsets   []askSpan
}

func (v letterView) at(i int) int {
	if len(v.offsets) == 0 {
		return i
	}
	k := sort.Search(len(v.offsets), func(k int) bool { return v.offsets[k].from > i })
	if k == 0 {
		return i
	}
	p := v.offsets[k-1]
	return i + p.to - p.from
}

// cleanLetters reads only runs of look-alikes and invisible characters
// touching an ASCII letter. A control at either edge of a word stays put.
// Detection of hidden content still runs independently on the original.
func cleanLetters(s string) letterView {
	v := letterView{raw: s, text: s}
	var b strings.Builder
	copied := 0
	for i := 0; i < len(s); {
		// Skip plain bytes in groups without allocating a copy.
		for len(s)-i >= 8 && binary.LittleEndian.Uint64([]byte(s[i:i+8]))&0x8080808080808080 == 0 {
			i += 8
		}
		if i == len(s) {
			break
		}
		if s[i] < utf8.RuneSelf {
			i++
			continue
		}
		start, end := i, i
		left := i > 0 && latinByte(s[i-1])
		// A whole run between separators (including encoded selectors)
		// cannot be part of a Latin word. Inspect its edges only once.
		if !left && (i == 0 || s[i-1] < utf8.RuneSelf) {
			next := i + 1
			for next < len(s) && s[next] >= utf8.RuneSelf {
				next++
			}
			if next == len(s) || !latinByte(s[next]) {
				i = next
				continue
			}
		}
		for i < len(s) && s[i] >= utf8.RuneSelf {
			r, n := utf8.DecodeRuneInString(s[i:])
			if letterShape(r) != 0 {
				end = i + n
			} else if !sanitize.Hidden(r) || unicode.IsSpace(r) {
				break
			} else if !left && start == i {
				start += n
			}
			i += n
		}
		right := i < len(s) && latinByte(s[i])
		if right {
			end = i
		}
		if (left || right) && start < end {
			if copied == 0 {
				b.Grow(len(s))
			}
			b.WriteString(s[copied:start])
			for j := start; j < end; {
				r, n := utf8.DecodeRuneInString(s[j:])
				if c := letterShape(r); c != 0 {
					b.WriteByte(c)
				}
				j += n
				if n := len(v.offsets); n > 0 && v.offsets[n-1].from == b.Len() {
					v.offsets[n-1].to = j
				} else {
					v.offsets = append(v.offsets, askSpan{b.Len(), j})
				}
			}
			copied = end
		}
		if i < len(s) {
			_, n := utf8.DecodeRuneInString(s[i:])
			i += n
		}
	}
	if copied != 0 {
		b.WriteString(s[copied:])
		v.text = b.String()
	}
	return v
}

// A changed line may have no visible anchors in the original. Keep its
// positions intact and let directives bound the search around clean anchors.
func (v letterView) directiveText() string {
	if len(v.text) <= maxRuleLine || len(v.offsets) != 0 {
		return v.text
	}
	return condenseAround(v.text, directiveAnchors)
}

func (v letterView) directiveLines(text string) letterView {
	if len(v.offsets) == 0 {
		text = spaceRun.ReplaceAllString(linesAround(text, directiveAnchors), " ")
		return letterView{raw: text, text: text}
	}
	// Squeeze padding before mapping positions so repeated sentences with
	// different original spellings can be quoted without a substring search.
	if spaceRun.MatchString(v.raw) {
		return cleanLetters(spaceRun.ReplaceAllString(v.raw, " "))
	}
	return v
}

/*
UNICODE LICENSE V3

COPYRIGHT AND PERMISSION NOTICE

Copyright © 1991-2026 Unicode, Inc.

NOTICE TO USER: Carefully read the following legal agreement. BY
DOWNLOADING, INSTALLING, COPYING OR OTHERWISE USING DATA FILES, AND/OR
SOFTWARE, YOU UNEQUIVOCALLY ACCEPT, AND AGREE TO BE BOUND BY, ALL OF THE
TERMS AND CONDITIONS OF THIS AGREEMENT. IF YOU DO NOT AGREE, DO NOT
DOWNLOAD, INSTALL, COPY, DISTRIBUTE OR USE THE DATA FILES OR SOFTWARE.

Permission is hereby granted, free of charge, to any person obtaining a
copy of data files and any associated documentation (the "Data Files") or
software and any associated documentation (the "Software") to deal in the
Data Files or Software without restriction, including without limitation
the rights to use, copy, modify, merge, publish, distribute, and/or sell
copies of the Data Files or Software, and to permit persons to whom the
Data Files or Software are furnished to do so, provided that either (a)
this copyright and permission notice appear with all copies of the Data
Files or Software, or (b) this copyright and permission notice appear in
associated Documentation.

THE DATA FILES AND SOFTWARE ARE PROVIDED "AS IS", WITHOUT WARRANTY OF ANY
KIND, EXPRESS OR IMPLIED, INCLUDING BUT NOT LIMITED TO THE WARRANTIES OF
MERCHANTABILITY, FITNESS FOR A PARTICULAR PURPOSE AND NONINFRINGEMENT OF
THIRD PARTY RIGHTS.

IN NO EVENT SHALL THE COPYRIGHT HOLDER OR HOLDERS INCLUDED IN THIS NOTICE
BE LIABLE FOR ANY CLAIM, OR ANY SPECIAL INDIRECT OR CONSEQUENTIAL DAMAGES,
OR ANY DAMAGES WHATSOEVER RESULTING FROM LOSS OF USE, DATA OR PROFITS,
WHETHER IN AN ACTION OF CONTRACT, NEGLIGENCE OR OTHER TORTIOUS ACTION,
ARISING OUT OF OR IN CONNECTION WITH THE USE OR PERFORMANCE OF THE DATA
FILES OR SOFTWARE.

Except as contained in this notice, the name of a copyright holder shall
not be used in advertising or otherwise to promote the sale, use or other
dealings in these Data Files or Software without prior written
authorization of the copyright holder.
*/
