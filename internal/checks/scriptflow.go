package checks

import (
	"slices"
	"strings"

	"github.com/gitua-dev/purrmit/internal/model"
)

// What a script does with what it takes: keys or the whole environment sent to the network, a
// shell handed to the network, something decoded or downloaded and then run.
//
// The script is read as statements (scriptflow_lex.go), names are followed from where a value
// comes from to where it goes (scriptflow_flow.go, scriptflow_carry.go, scriptflow_sinks.go; shell
// commands in scriptflow_shell.go). Whether a call sends is told by what its receiver was given
// (scriptflow_bindings.go, scriptflow_receivers.go), a shell on the network by the connection in its
// hands (scriptflow_tied.go). A finding needs the code to do the whole of it in one file: a
// path that is only named, a string that is only shown, a key used to log in say nothing. Steps
// spread over files, names built at run time and values passed through another program are not
// followed.

// scriptAsks tells which pairs of words make a script worth reading: without a place to take
// from and a place to give to there is nothing to find.
func scriptAsks(words wordSet) bool {
	return words&(wordSecret|wordEnviron) != 0 && words&wordNet != 0 ||
		words&(wordDecode|wordFetch) != 0 && words&wordRun != 0 ||
		words&(wordShell|wordTool) != 0 && words&(wordNet|wordRun|wordShell) != 0 ||
		words&wordUnpack != 0 && words&(wordTool|wordRun) != 0
}

// scriptHits reads a script in each of its languages.
func scriptHits(text, file string) []hit {
	if !scriptAsks(wordsOf(text)) {
		return nil
	}
	text = plainBytes(text)
	steps := 0
	var out []hit
	for _, lang := range scriptLangs(file, text) {
		s := readScript(text, lang)
		out = append(out, flowOfScript(s, text, 0, &steps)...)
		out = append(out, describedHits(s, &steps)...)
	}
	return out
}

// plainBytes takes out the bytes the reader uses as signs of its own.
func plainBytes(text string) string {
	if strings.IndexByte(text, strByte) < 0 && strings.IndexByte(text, refByte) < 0 {
		return text
	}
	return strings.NewReplacer("\x01", " ", "\x02", " ").Replace(text)
}

// describedHits reads the code inside the descriptions of a script (the strings that stand
// alone). It does not run there, but a program can cut it out and run it, and an example has no
// real payload: what counts is a payload with the code that decodes and runs it, and steps that
// stand complete in several statements.
func describedHits(s *script, steps *int) []hit {
	var out []hit
	for i := range s.stmts {
		st := &s.stmts[i]
		if !st.doc || len(st.lits) == 0 {
			continue
		}
		text := st.lits[0].content
		if len(text) < 40 || !scriptAsks(wordsOf(text)) {
			continue
		}
		for _, h := range flowOf(text, s.lang, 1, steps) {
			switch {
			case h.id == EncodedCommand && longLiteral.MatchString(text), h.id == DownloadAndRunID && h.address != "", h.id == SecretToNetwork && !h.single:
				h.line += st.line - 1
				out = append(out, h)
			}
		}
	}
	return out
}

// checkScriptFlow looks at what a script does with what it reads: keys or the environment sent to
// the network, a shell handed to the network, something decoded or downloaded and then run. One
// finding of a kind for a file; what the command rules already say of the file is not repeated.
func checkScriptFlow(text, file string, add adder) {
	if plain, own := ownEncoding(text, file); own {
		text = plain
	}
	hits := scriptHits(text, file)
	if len(hits) == 0 {
		return
	}
	// What is certain goes first: one finding of a kind is reported.
	slices.SortStableFunc(hits, func(a, b hit) int {
		if a.unsure == b.unsure {
			return 0
		}
		if b.unsure {
			return -1
		}
		return 1
	})
	said := map[string]bool{}
	for _, h := range hits {
		if h.id == EncodedCommand || h.id == DownloadAndRunID {
			checkCommandRules(text, true, file, func(id string, _ model.Outcome, _ string, _ map[string]string) { said[id] = true })
			break
		}
	}
	for _, h := range hits {
		if said[h.id] {
			continue
		}
		said[h.id] = true
		params := map[string]string{ParamFile: file}
		outcome := model.OutcomeBad
		if h.unsure {
			outcome = model.OutcomeWorthALook
		}
		switch h.id {
		case SecretToNetwork:
			params[ParamPlace] = quote(MaskText(h.place))
			add(h.id, outcome, evidenceOf(h.shown), params)
		case EnvToNetwork, FileRemoteShell:
			add(h.id, outcome, evidenceOf(h.shown), params)
		case EncodedCommand:
			add(h.id, model.OutcomeBad, quote(decodedSource(h.source)), params)
		case DownloadAndRunID:
			params[ParamScript], params[ParamAddress] = "1", quote(MaskAddress(h.address))
			add(h.id, model.OutcomeWorthALook, "", params)
		}
	}
}

// evidenceOf is the line that is quoted: a long one from the call that sends or runs. Keys are
// masked before the cut: a key cut in two is not known as one, and a string whose beginning is
// gone is not known as a string.
func evidenceOf(shown string) string {
	shown = strings.TrimSpace(strings.ReplaceAll(shown, ownDecoding, "b64decode"))
	if len(shown) > maxMaskedCode {
		shown = shown[callAt(shown):]
	}
	shown = maskCode(strings.ToValidUTF8(shown[:min(len(shown), maxMaskedCode)], ""))
	shown = strings.TrimSpace(shown[callAt(shown):])
	return quote(MaskText(strings.ToValidUTF8(shown[:min(len(shown), 4*evidenceMax)], "")))
}

// callAt is where a long line does what it is quoted for.
func callAt(shown string) int {
	if len(shown) <= evidenceMax {
		return 0
	}
	at := -1
	for _, loc := range netCall.FindAllStringIndex(shown, 4) {
		at = loc[0]
	}
	if loc := netTool.FindStringIndex(shown); at < 0 && loc != nil {
		at = loc[0]
	}
	if at > evidenceMax/3 {
		return at
	}
	return 0
}
