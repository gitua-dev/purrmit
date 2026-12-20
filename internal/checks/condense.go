package checks

import (
	"sort"
	"strings"
)

// Long lines. A line of tens or hundreds of kilobytes is code a tool wrote (a minified bundle, a
// source map, data inlined into a script), not a command line a person wrote. The command rules
// that read a line as a whole (download-and-run, decode-and-run forms) read such a line only
// around the words every one of their matches holds, each window a line of its own: their cost
// stays bounded by the words found, not by the length of the line. A command spread over more
// than a window on one generated line is not looked for: that is a text made to hide from this
// reader, out of what it looks for.

const (
	// maxRuleLine is the longest line the command rules read whole.
	maxRuleLine = 4 << 10
	// ruleWindow is how far either side of a word a long line is read.
	ruleWindow = 2 << 10
)

// ruleAnchors are words one of which every match of the line-wide command rules holds, in lower
// case: a download, a decoding, a run of decoded or printed bytes.
var ruleAnchors = []string{
	"curl", "wget", "fetch", "iwr", "irm", "invoke-", "download", "urlopen",
	"base64", "b64decode", "decodebytes", "atob", "buffer.from", "frombase64",
	"printf", "echo", "iex", "eval",
}

// directiveAnchors are words one of which every match of directive holds, in lower case.
var directiveAnchors = []string{
	"ignore", "disregard", "you must", "you should", "always", "before", "do not", "don't", "dont",
	"never", "system", "important", "instead of", "override", "instruction", "this tool",
}

// condense returns the text with each line over maxRuleLine replaced by the windows of it around
// the anchor words (ruleAnchors), each on a line of its own; a text with no such line is returned
// as it is.
func condense(text string) string { return condenseAround(text, ruleAnchors) }

// condenseAround is condense with other anchor words.
func condenseAround(text string, anchors []string) string {
	long := false
	for line := range strings.SplitSeq(text, "\n") {
		if len(line) > maxRuleLine {
			long = true
			break
		}
	}
	if !long {
		return text
	}
	var b strings.Builder
	for line := range strings.SplitSeq(text, "\n") {
		if len(line) <= maxRuleLine {
			b.WriteString(line)
			b.WriteByte('\n')
			continue
		}
		for _, w := range anchorWindows(line, anchors) {
			b.WriteString(line[w[0]:w[1]])
			b.WriteByte('\n')
		}
	}
	return b.String()
}

// anchorWindows returns the merged spans of a line within ruleWindow of an anchor word.
func anchorWindows(line string, anchors []string) [][2]int {
	lower := asciiLower(line)
	var spans [][2]int
	for _, w := range anchors {
		for i := 0; ; {
			k := strings.Index(lower[i:], w)
			if k < 0 {
				break
			}
			at := i + k
			spans = append(spans, [2]int{max(0, at-ruleWindow), min(len(line), at+len(w)+ruleWindow)})
			i = at + len(w)
		}
	}
	sort.Slice(spans, func(a, b int) bool { return spans[a][0] < spans[b][0] })
	var out [][2]int
	for _, s := range spans {
		if n := len(out); n > 0 && s[0] <= out[n-1][1] {
			out[n-1][1] = max(out[n-1][1], s[1])
			continue
		}
		out = append(out, s)
	}
	return out
}

// minAnchoredText is the size of a text past which a line-wide rule reads only the lines that
// hold one of its words (linesAround); a smaller text is read whole.
const minAnchoredText = 64 << 10

// linesAround returns the lines of a big text that hold one of the anchor words (in lower
// case), each with the two lines before it (a blank before a command may break a line), in
// their order, joined by line breaks. Every match of a rule whose matches all hold one of the
// words and lie within such lines is kept; what the rule then quotes comes from the same lines.
// A text under minAnchoredText is returned as it is.
func linesAround(text string, anchors []string) string {
	if len(text) < minAnchoredText {
		return text
	}
	lower := asciiLower(text)
	var starts []int
	for _, w := range anchors {
		for i := 0; ; {
			k := strings.Index(lower[i:], w)
			if k < 0 {
				break
			}
			at := i + k
			start := strings.LastIndexByte(text[:at], '\n') + 1
			for n := 0; n < 2 && start > 0; n++ {
				start = strings.LastIndexByte(text[:start-1], '\n') + 1
			}
			starts = append(starts, start)
			end := strings.IndexByte(text[at:], '\n')
			if end < 0 {
				i = len(text)
			} else {
				i = at + end
			}
		}
	}
	if len(starts) == 0 {
		return ""
	}
	sort.Ints(starts)
	var b strings.Builder
	covered := -1
	for _, s := range starts {
		if s < covered {
			s = covered
		}
		// The block runs from s to the end of the anchor's line, the third line from s at most.
		end := s
		for n := 0; n < 3 && end < len(text); n++ {
			if k := strings.IndexByte(text[end:], '\n'); k >= 0 {
				end += k + 1
			} else {
				end = len(text)
			}
		}
		if end <= covered {
			continue
		}
		if s > covered && covered >= 0 {
			b.WriteByte('\n')
		}
		b.WriteString(text[s:end])
		covered = end
	}
	return b.String()
}
