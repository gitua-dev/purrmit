// Package skillpath validates the relative destinations of a skill bundle.
package skillpath

import (
	"strings"
	"unicode"
)

type entry struct {
	name     string
	file     bool
	children map[string]*entry
}

// Problem returns "" for slash-separated relative paths that can be written as distinct
// files on Linux, macOS and Windows. Otherwise it returns the first problem's code.
func Problem(paths []string) string {
	root := &entry{}
	for _, path := range paths {
		dir := root
		for segment, rest, more := strings.Cut(path, "/"); ; segment, rest, more = strings.Cut(rest, "/") {
			if reason := segmentProblem(segment); reason != "" {
				return reason
			}
			key := strings.Map(foldRune, segment)
			child := dir.children[key]
			if child == nil {
				child = &entry{name: segment, file: !more}
				if dir.children == nil {
					dir.children = make(map[string]*entry)
				}
				dir.children[key] = child
			} else if child.name != segment || child.file || !more {
				return "collision"
			}
			if !more {
				break
			}
			dir = child
		}
	}
	return ""
}

// foldRune uses the lowest rune in a simple-fold cycle, matching strings.EqualFold.
func foldRune(r rune) rune {
	smallest := r
	for next := unicode.SimpleFold(r); next != r; next = unicode.SimpleFold(next) {
		smallest = min(smallest, next)
	}
	return smallest
}

func segmentProblem(segment string) string {
	if segment == "" || strings.HasSuffix(segment, ".") || strings.HasSuffix(segment, " ") ||
		strings.ContainsAny(segment, "\\:<>\"|?*") || strings.ContainsFunc(segment, unicode.IsControl) {
		return "segment"
	}
	base, _, _ := strings.Cut(segment, ".")
	base = strings.ToUpper(strings.TrimRight(base, " "))
	switch base {
	case "CON", "PRN", "AUX", "NUL", "CONIN$", "CONOUT$":
		return "reserved"
	}
	if strings.HasPrefix(base, "COM") || strings.HasPrefix(base, "LPT") {
		switch base[3:] {
		case "1", "2", "3", "4", "5", "6", "7", "8", "9", "\u00b9", "\u00b2", "\u00b3":
			return "reserved"
		}
	}
	for _, r := range segment {
		if !normalizationDistinct(r) {
			return "unicode"
		}
	}
	return ""
}

// Without a Unicode normalization dependency, allow a repertoire whose distinct
// spellings cannot be canonically equivalent. In particular, combining marks and
// compatibility ideographs are outside these ranges.
// The dotless ı and the dotted İ are left out: Windows folds them onto I and i, which
// unicode.SimpleFold does not.
func normalizationDistinct(r rune) bool {
	if r == 0x0130 || r == 0x0131 {
		return false
	}
	return r <= unicode.MaxASCII ||
		(0x00c0 <= r && r <= 0x017f) || // Latin-1 letters and Latin Extended-A
		(0x0400 <= r && r <= 0x045f) || // Cyrillic letters
		(0x4e00 <= r && r <= 0x9fff) // CJK Unified Ideographs
}
