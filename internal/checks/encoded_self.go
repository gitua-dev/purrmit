package checks

import (
	"regexp"
	"slices"
	"strings"
)

// A program that encodes a command itself. A script of its own text is hard to pass through a
// shell on another computer: the quotes get lost. So a Python program encodes the script it
// holds and starts "python3 -c" with the code that decodes it there:
//
//	encoded = base64.b64encode(script.encode()).decode()
//	command = f"exec(base64.b64decode('{encoded}').decode())"
//
// What runs is written in the open a few lines above, so nothing is hidden. This holds only when
// it is certain: the name that is decoded gets its value from b64encode and from nothing else in
// the whole file, in the same function, it is decoded alone, and the file decodes nothing else.
// Everything short of that stays a hidden command. Only Python is read this way.

// ownDecoding stands for b64decode where the script decodes what it encoded itself; the two are
// of one length, so the lines and the places in them stay.
const ownDecoding = "b64_as_is"

var (
	decodesName = regexp.MustCompile(`\bb64decode\(\s*(\\?['"]?)\{?([A-Za-z_]\w*)\}?(\\?['"]?)\s*\)`)
	encodesOwn  = regexp.MustCompile(`^\s*([A-Za-z_]\w*)\s*=\s*(?:base64\.)?b64encode\(`)
	endsAsText  = regexp.MustCompile(`^(?:\.decode\((?:["']\x01*["'])?\))?\s*$`)
	// otherModule gives the names of the module or of its functions another meaning.
	otherModule = regexp.MustCompile(`\bas\s+(?:base64|b64encode|b64decode|exec)\b|\b(?:def|class)\s+(?:base64|b64encode|b64decode)\b|\b(?:base64|b64encode|b64decode)\s*=[^=]|\bfrom\s+\.*\w*\s+import\s+.*\bbase64\b`)
	// namesByText reach a name without writing it.
	namesByText = regexp.MustCompile(`\b(?:globals|locals|vars|setattr|__dict__|__setattr__|import_module|__import__|modules|__builtins__|builtins)\b|\bimport\s*\*`)
	importsB64  = regexp.MustCompile(`(?m)^\s*(?:import\s+(?:[\w.]+\s*,\s*)*base64\b|from\s+base64\s+import\b[\w, ()]*)`)
)

// ownEncoding reports a Python script whose every decoding that is run decodes what the script
// encoded itself, and returns the script with these decodings taken out.
func ownEncoding(text, file string) (plain string, own bool) {
	if !strings.Contains(text, "b64decode") || !strings.Contains(text, "b64encode") || strings.Contains(text, ownDecoding) ||
		!importsB64.MatchString(text) || otherModule.MatchString(text) || namesByText.MatchString(text) {
		return "", false
	}
	if langs := scriptLangs(file, text); len(langs) != 1 || langs[0] != langPython {
		return "", false
	}
	s := readScript(plainBytes(text), langPython)
	if !onlyCalled(s) {
		return "", false
	}
	plain = text
	taken := map[string]bool{}
	for _, m := range decodesName.FindAllStringSubmatch(text, 20) {
		if m[1] != m[3] || taken[m[0]] {
			continue
		}
		taken[m[0]] = true
		if !encodedHere(s, m[0], m[2]) {
			return "", false
		}
		plain = strings.ReplaceAll(plain, m[0], strings.Replace(m[0], "b64decode", ownDecoding, 1))
	}
	if len(taken) == 0 || decodes.MatchString(importsB64.ReplaceAllString(plain, "")) {
		return "", false
	}
	if _, found := hiddenCommand(plain, condense(plain), true); found {
		return "", false
	}
	if slices.ContainsFunc(scriptHits(plain, file), func(h hit) bool { return h.id == EncodedCommand }) {
		return "", false
	}
	return plain, true
}

var (
	// reliedOn are the names the proof rests on.
	reliedOn      = regexp.MustCompile(`\b(?:base64|b64encode|b64decode|exec)\b`)
	calledAfter   = regexp.MustCompile(`^(?:\.\w+)?\s*\(`)
	definesBefore = regexp.MustCompile(`\b(?:def|class)\s+$`)
	importsOnlyIt = regexp.MustCompile(`^\s*(?:import\s+(?:[\w.]+\s*,\s*)*base64(?:\s*,\s*[\w.]+(?:\s+as\s+\w+)?)*|from\s+base64\s+import\s+[\w, ()]*)\s*$`)
)

// onlyCalled reports that a script does nothing with the names the proof rests on but import them
// from base64 and call them. Any other place of such a name (a parameter, an assignment, a loop,
// "global", "del", an argument) may give it another meaning.
func onlyCalled(s *script) bool {
	for i := range s.stmts {
		code := s.stmts[i].code
		locs := reliedOn.FindAllStringIndex(code, -1)
		if locs == nil || importsOnlyIt.MatchString(code) {
			continue
		}
		for _, loc := range locs {
			if loc[0] > 0 && code[loc[0]-1] == '.' {
				continue // of another object, or base64.b64encode seen already
			}
			if !calledAfter.MatchString(code[loc[1]:]) || definesBefore.MatchString(code[:loc[0]]) {
				return false
			}
		}
	}
	return true
}

// encodedHere reports that the name decoded by call holds only what b64encode gave, wherever the
// script sets it, and that each function that decodes it sets it.
func encodedHere(s *script, call, name string) bool {
	set, used := map[int]bool{}, map[int]bool{}
	for i := range s.stmts {
		st := &s.stmts[i]
		if m := encodesOwn.FindStringSubmatchIndex(st.code); m != nil && st.code[m[2]:m[3]] == name {
			end := closing(st.code, m[1]-1)
			if end >= len(st.code) || !endsAsText.MatchString(st.code[end+1:]) || !onlyReads(st, name, m[3]) {
				return false
			}
			set[st.scope] = true
			continue
		}
		if !onlyReads(st, name, 0) {
			return false
		}
		if strings.Contains(st.text, call) {
			used[st.scope] = true
		}
	}
	if len(used) == 0 {
		return false
	}
	for scope := range used {
		if !set[scope] {
			return false
		}
	}
	return true
}

// bindsNames is a statement or a part of one that gives names a value.
var bindsNames = regexp.MustCompile(`^\s*(?:import|from|global|nonlocal|del|case)\b|\bfor\b|\blambda\b`)

// onlyReads reports that a statement, from a place on, does no more with a name than read it as a
// whole value: in the braces of a string or as an argument.
func onlyReads(st *statement, name string, from int) bool {
	for i := from; i < len(st.text); {
		k := strings.Index(st.text[i:], name)
		if k < 0 {
			return true
		}
		at, end := i+k, i+k+len(name)
		i = end
		if at > 0 && isNameByte(st.text[at-1]) || end < len(st.text) && isNameByte(st.text[end]) {
			continue
		}
		if st.code[at] == strByte {
			return false // named in a string: a script in it may set it
		}
		before, after := strings.TrimRight(st.code[:at], " "), strings.TrimLeft(st.code[end:], " ")
		if before == "" || after == "" || strings.IndexByte("{(,", before[len(before)-1]) < 0 || strings.IndexByte("}),", after[0]) < 0 {
			return false
		}
		if st.opens >= 0 || bindsNames.MatchString(st.code) || strings.HasSuffix(strings.TrimSpace(st.code), ":") || setsAfter(st.code, end) {
			return false
		}
	}
	return true
}

// setsAfter reports an assignment outside brackets after a place: what stands before it is set.
func setsAfter(code string, from int) bool {
	depth := 0
	for i := range len(code) {
		switch code[i] {
		case '(', '[', '{':
			depth++
		case ')', ']', '}':
			depth--
		case '=':
			if depth == 0 && i > from && code[i-1] != '=' && (i+1 >= len(code) || code[i+1] != '=') && strings.IndexByte("!<>", code[i-1]) < 0 {
				return true
			}
		}
	}
	return false
}
