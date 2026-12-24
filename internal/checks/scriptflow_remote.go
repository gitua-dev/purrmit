package checks

import (
	"regexp"
	"strings"
)

// A script that hands a shell to the network (finding file-remote-shell). A connection and a shell
// in one file mean nothing: honest programs probe a port and start a script. What counts is the
// connection itself in the hands of the shell; scriptflow_tied.go follows it through a program,
// this file knows the forms of the command line.

var (
	shellProgram = regexp.MustCompile(`(?i)(?:^|["'\x60\s/\\=(,])(?:/usr)?(?:/bin/|/system32/)?(?:(?:ba|z|da|k|a|c|tc|fi)?sh|cmd(?:\.exe)?|powershell(?:\.exe)?|pwsh)(?:$|["'\x60\s,)<;])`)
	fdOpen       = regexp.MustCompile(`(?i)\bexec\s+(\d+)\s*(?:<>|>|<)\s*/dev/(?:tcp|udp)/`)
	fdShell      = regexp.MustCompile(`(?:<&|>&|&>)\s*(\d+)\b`)
	runsLine     = regexp.MustCompile(`(?:^|[;|]\s*|\bdo\s+)(?:eval\s+)?["']?\$(?:line|cmd|command|REPLY|\w+)["']?\s+(?:2?>|\|)|\b(?:ba|z|da|k)?sh\b|\beval\b`)
	// shellOnFD is a shell started with its input from a number put into the command.
	shellOnFD  = regexp.MustCompile(`\b(?:ba|z|da|k)?sh\b[^'"|;]*<&\s*(?:%d|#\{|\$\{?\w|[3-9]\b)`)
	awkInet    = regexp.MustCompile(`/inet/(?:tcp|udp)/`)
	ssl        = regexp.MustCompile(`\bopenssl\s+s_client\b|\btelnet\s|\b(?:nc|ncat|netcat|nc\.traditional)\s`)
	fifo       = regexp.MustCompile(`\bmkfifo\b|\bmknod\s+\S+\s+p\b`)
	shellPiped = regexp.MustCompile(`(?:\|\s*|<\s*\S+\s+\|?\s*|^\s*|[;&]\s*)(?:/\w+)*/?(?:ba|z|da|k|a)?sh\b(?:\s+-i)?`)
)

// remoteShells looks for a shell handed to the network.
func (f *flow) remoteShells() {
	for _, h := range f.hits {
		if h.id == FileRemoteShell && !h.unsure {
			return
		}
	}
	if f.lang == langShell {
		f.remoteShellCommands()
		return
	}
	f.tiedShells()
}

var listsShell = regexp.MustCompile(`["'](?:/usr)?/bin/(?:ba|z|da|k)?sh["']|["']cmd\.exe["']|["']/bin/(?:ba|z|da|k)?sh -i`)

// shellInList reports a value that names a shell as a program.
func shellInList(st *statement) bool {
	return st.words&wordRun != 0 && len(st.text) < 2000 && listsShell.MatchString(st.text)
}

// remoteShellCommands looks for the forms of a shell script.
func (f *flow) remoteShellCommands() {
	fifoAt, fdAt, fd := -1, -1, ""
	for i := range f.stmts {
		st := &f.stmts[i]
		if st.words&(wordShell|wordTool|wordNet|wordRun) == 0 && fdAt < 0 {
			continue
		}
		text := st.text
		for _, lit := range st.lits {
			if lit.heredoc {
				text = text[:min(len(text), lit.start)]
			}
		}
		plain := f.plainDevices(text)
		if st.words&(wordShell|wordTool) != 0 && !staysLocal(text) && f.shellCommandOut(plain) {
			f.report(hit{id: FileRemoteShell}, st)
			return
		}
		// What only shows text (echo, grep) shows none of the forms below in its code.
		code := st.code
		if m := fdOpen.FindStringSubmatch(plain); m != nil && opensFD.MatchString(code) && !staysLocal(text) {
			fdAt, fd = i, m[1]
		}
		if fdAt >= 0 && i-fdAt <= 12 {
			for _, m := range fdShell.FindAllStringSubmatch(code, 8) {
				if m[1] == fd && runsLine.MatchString(code) {
					f.report(hit{id: FileRemoteShell}, st)
					return
				}
			}
		}
		if fifo.MatchString(code) {
			fifoAt = i
		}
		if fifoAt >= 0 && i-fifoAt <= 6 && ssl.MatchString(code) && strings.Contains(code, "|") && shellPiped.MatchString(code) && !staysLocal(text) {
			f.report(hit{id: FileRemoteShell}, st)
			return
		}
		if awkInet.MatchString(text) && strings.Contains(text, "getline") && strings.Contains(text, "awk") && !staysLocal(text) {
			f.report(hit{id: FileRemoteShell}, st)
			return
		}
		if strings.Contains(code, "|") && ssl.MatchString(code) && !staysLocal(text) && pipedShell.MatchString(code) {
			f.report(hit{id: FileRemoteShell}, st)
			return
		}
	}
}

var (
	opensFD      = regexp.MustCompile(`\bexec\s+\d+\s*[<>]`)
	quotedDevice = regexp.MustCompile(`["'](/dev/(?:tcp|udp)/)`)
	redirectTo   = regexp.MustCompile(`([<>]&?\s*)["']?\$\{?(\w+)\}?["']?`)
)

// plainDevices writes the network devices of a shell without quotes and without the variable
// that holds them.
func (f *flow) plainDevices(text string) string {
	if strings.Contains(text, "$") && f.devices {
		text = redirectTo.ReplaceAllStringFunc(text, func(m string) string {
			part := redirectTo.FindStringSubmatch(m)
			if device := f.texts[part[2]]; strings.HasPrefix(device, "/dev/tcp/") || strings.HasPrefix(device, "/dev/udp/") {
				return part[1] + device
			}
			return m
		})
	}
	if strings.Contains(text, "/dev/") {
		text = quotedDevice.ReplaceAllString(text, "$1")
	}
	return text
}

// pipedShell is a shell between two connections, or one that answers into a connection.
var pipedShell = regexp.MustCompile(`\b(?:telnet|nc|ncat|netcat)\s[^|]*\|\s*(?:/\w+)*/?(?:ba|z|da|k|a)?sh\b[^|]*\|\s*(?:telnet|nc|ncat|netcat)\s`)

// shellCommandOut reports a command that hands a shell to the network at its place in a line, not
// inside a string given to another command.
func (f *flow) shellCommandOut(text string) bool {
	if m := shellToDevTCP.FindStringIndex(text); m != nil && atCommand(text, m[0]) {
		return true
	}
	if m := interactiveToNetcat.FindStringIndex(text); m != nil && atCommand(text, m[0]) {
		return true
	}
	for _, c := range commandsOf(text) {
		words := make([]string, 0, len(c.words))
		for _, w := range c.words {
			words = append(words, w.text)
		}
		for len(words) > 0 && (shellKeywords[words[0]] || assignWord.MatchString(words[0])) {
			words = words[1:]
		}
		for len(words) > 1 && passThrough[programName(words[0])] {
			words = words[1:]
			for len(words) > 1 && strings.HasPrefix(words[0], "-") {
				words = words[1:]
			}
		}
		if len(words) == 0 {
			continue
		}
		switch name := programName(words[0]); {
		case netcatNames[name] && netcatRunsShell(words[1:]), name == "socat" && socatJoinsShell(words[1:]):
			return true
		}
	}
	return false
}

// atCommand reports a position of a command line that stands outside quotes, or in the quotes of
// a command given to a shell.
func atCommand(text string, at int) bool {
	open := unbalancedQuote(text[:at])
	if open < 0 {
		return !shownOnly(text, at, at+1)
	}
	return false
}

// netTool is a program that sends, for the quote of a long line.
var netTool = regexp.MustCompile(`\b(?:curl|wget|ncat|netcat|nc|scp|rsync|socat)\s`)
