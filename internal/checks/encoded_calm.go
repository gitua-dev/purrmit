package checks

import (
	"regexp"
	"strings"
	"unicode"
)

// PowerShell's -EncodedCommand is also how apps hand a script through another shell without
// quoting trouble: a hook launcher written once for cmd, Git Bash and PowerShell encodes the
// script so no shell rewrites its paths and switches. purrmit decodes it, so the decoded script
// can be judged like any command line. A script that only runs commands on this computer is
// worth a look, with the decoded text shown. A script that goes online or to another computer,
// builds or decodes code to run, decodes another layer, names a temporary or download folder, or
// hides its window stays bad, and so
// does a payload that is not text, a hidden window on the outer line, and every shell form of
// decode-and-run (base64 -d | sh and the like), which has no use but hiding.

// encodedStaysBad matches what a decoded PowerShell script must not do to read as calm.
var encodedStaysBad = regexp.MustCompile(`(?i)` +
	// Online, or to another computer.
	`[a-z][a-z0-9+.-]*://|\\\\[^\\\s'"]+\\` +
	`|\b(?:iwr|irm|curl|wget|scp|sftp|ssh|nc|ncat|telnet|certutil|bitsadmin|mshta|rundll32|regsvr32)\b` +
	`|invoke-(?:webrequest|restmethod|command)|webclient|webrequest|httpclient|xmlhttp|net\.sockets|tcpclient|udpclient` +
	`|bitstransfer|download(?:string|file|data)|send-mailmessage|pssession` +
	// Code built or decoded at run time.
	`|\b(?:iex|invoke-expression)\b|scriptblock|frombase64string|add-type|reflection\.assembly` +
	// A hidden window.
	`|windowstyle\s+["']?(?:hidden|1)\b`)

// hiddenWindow matches PowerShell's -WindowStyle Hidden on a command line, in any spelling of the
// option.
var hiddenWindow = regexp.MustCompile(`(?i)(?:^|[\s"'])[-/]w[a-z]*\s+["']?(?:hidden|1)\b`)

// calmEncoded reports a command line whose encoding is PowerShell's -EncodedCommand only, with
// every payload read in full as a script that stays on this computer (see the top of the file).
func calmEncoded(whole string) bool {
	if encodedForm(whole) || hiddenWindow.MatchString(whole) {
		return false
	}
	payloads, calm := 0, true
	encodedOptionValues(whole, func(raw []byte) bool {
		payloads++
		calm = calmScript(decodeText(raw))
		return calm
	})
	if payloads == 0 || !calm {
		return false
	}
	// Another literal of the line that decodes to a command the rules match is not vouched for
	// by a calm payload.
	_, other := decodedCommand(whole, 0)
	return !other
}

// calmScript reports a decoded PowerShell script that runs commands on this computer only.
func calmScript(text string) bool {
	if text == "" || encodedStaysBad.MatchString(text) || encodedForm(text) {
		return false
	}
	// Programs from temporary and download folders are what droppers run.
	for _, word := range strings.FieldsFunc(text, func(r rune) bool {
		return unicode.IsSpace(r) || strings.ContainsRune("'\";(){}|&,=", r)
	}) {
		if TempPath(word) {
			return false
		}
	}
	if _, hit := DownloadAndRun(text); hit {
		return false
	}
	if _, hit := decodedRun(text); hit {
		return false
	}
	nested := false
	encodedOptionValues(text, func([]byte) bool {
		nested = true
		return false
	})
	if nested {
		return false
	}
	_, inner := decodedCommand(text, 1)
	return !inner
}
