package launch

import (
	"regexp"
	"strings"
)

// guardedCall matches the one line with carets this reader follows, sign for sign: the wrapper an
// agent manager writes around its hook script on Windows.
//
//	cmd.exe /d /v:off /c if exist FILE (call FILE 2^>nul ^|^| exit /b 0) else (echo {})
//
// The code for cmd is not quoted, so the redirection and the `||` are escaped for the shell that
// reads the line first. FILE is a batch file given by its full path (guardedFile), the same in both
// places; the `else` part may be missing. Whichever shell takes the carets out, the line calls FILE
// when it is there and nothing else. Between the words stands one space, never a line break, which
// would start another command.
var guardedCall = regexp.MustCompile(`^((?i:(?:[a-z]:\\windows\\system32\\)?cmd(?:\.exe)?(?: /(?:d|q|v:off))* /c) if exist )(` + guardedFile + `)( \(call )(` + guardedFile + `)( 2)\^(>nul )\^(\|)\^(\| exit /b 0\)(?: else \(echo \{\}\))?)$`)

// guardedFile is a path whose place and name the checks of a program read as they stand: no folder
// or file that starts with a sign (but for the dot of a hidden folder), ends with a dot or is given
// by its short name (`RUNNER~1`), no `..`. It starts at a drive, or at `~` as in a scrubbed sample.
const guardedFile = `(?:[A-Za-z]:|~)\\(?:\.?[A-Za-z0-9_](?:[A-Za-z0-9_.-]*[A-Za-z0-9_-])?\\)*[A-Za-z0-9_](?:[A-Za-z0-9_.-]*[A-Za-z0-9_-])?\.(?i:cmd|bat)`

// cmdLine gives the line the readers read. It is the line itself, but for a guarded call
// (guardedCall), which is read without its carets. Any other line with a caret before an
// operator stays in doubt for the readers: what a caret does depends on the shell, on quotes and
// on the signs around it, and a rule wide enough for all of them would also let a program
// through unread.
func cmdLine(line string) string {
	if !strings.Contains(line, "^") {
		return line
	}
	m := guardedCall.FindStringSubmatch(line)
	if m == nil || m[2] != m[4] {
		return line
	}
	return strings.Join(m[1:], "")
}
