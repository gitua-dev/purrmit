package checks

import (
	"regexp"
	"strings"

	"github.com/gitua-dev/purrmit/internal/launch"
	"github.com/gitua-dev/purrmit/internal/secrets"
)

// A launch command that hands a command shell to the network (finding launch-remote-shell).
//
// Only forms that mean nothing else are matched, so the finding is a fact, not a guess:
//   - netcat started with a shell as the program to run (nc -e /bin/bash host port);
//   - socat joining a shell to a network address (socat exec:'bash -li' tcp:host:port);
//   - a shell whose input or output is a /dev/tcp or /dev/udp address (bash -i >& /dev/tcp/…);
//   - an interactive shell piped into netcat (… | sh -i 2>&1 | nc host port).
//
// A program that merely talks to the network (nc host port, socat between two sockets, socat
// publishing a server that is not a shell, a line of text sent to /dev/tcp) is not matched.

// shellNames are command shells by file name, without ".exe".
var shellNames = map[string]bool{
	"sh": true, "bash": true, "zsh": true, "dash": true, "ksh": true, "ash": true, "fish": true,
	"csh": true, "tcsh": true, "cmd": true, "powershell": true, "pwsh": true,
}

// netcatNames are the netcat programs by file name, without ".exe".
var netcatNames = map[string]bool{
	"nc": true, "ncat": true, "netcat": true, "nc.traditional": true, "nc.openbsd": true, "nc64": true,
}

// socatNetwork are the beginnings of socat address types that reach the network.
var socatNetwork = []string{"tcp", "udp", "sctp", "dccp", "openssl", "ssl", "socks", "proxy"}

var (
	// shellToDevTCP: a shell, its flags, then a redirection to /dev/tcp or /dev/udp.
	shellToDevTCP = regexp.MustCompile(`(?i)\b(?:ba|z|k|da|a)?sh\b(?:\s+-[a-z]+)*\s*[0-9]*(?:<>|>&|<&|&>|>|<)\s*/dev/(?:tcp|udp)/[^\s;|&"']+`)
	// execDevTCP opens a numbered connection to /dev/tcp; a shell reading from that number
	// (shellFromFD) completes the pattern.
	execDevTCP = regexp.MustCompile(`(?i)\bexec\s+([0-9]+)\s*<>\s*/dev/(?:tcp|udp)/[^\s;|&"']+`)
	// interactiveToNetcat: an interactive shell piped into netcat.
	interactiveToNetcat = regexp.MustCompile(`(?i)\b(?:ba|z|k|da|a)?sh\s+-i\b[^\n;|]*\|\s*(?:[^\s|;&]*/)?(?:nc|ncat|netcat)\b[^\n;|&>]*`)
)

// maxShellDepth bounds how deep a command inside a command inside a command is followed.
const maxShellDepth = 3

// RemoteShell reports whether a launch command hands a command shell to the network, and quotes
// the part that does it.
func RemoteShell(command string, args []string) (evidence string, found bool) {
	argv := append([]string{command}, args...)
	if ev, ok := remoteShellArgv(argv, 0); ok {
		return quote(maskKeys(ev)), true
	}
	whole := strings.Join(argv, " ")
	if m := shellToDevTCP.FindString(whole); m != "" {
		return quote(maskKeys(m)), true
	}
	if m := execDevTCP.FindStringSubmatch(whole); m != nil {
		shellFromFD := regexp.MustCompile(`(?i)\b(?:ba|z|k|da|a)?sh\b[^\n;|]*<&\s*` + m[1] + `\b`)
		if shellFromFD.MatchString(whole) {
			return quote(maskKeys(m[0])), true
		}
	}
	if m := interactiveToNetcat.FindString(whole); m != "" {
		return quote(maskKeys(strings.TrimSpace(m))), true
	}
	return "", false
}

// remoteShellArgv looks at one command as a list of words, then at every word that is itself a
// command line (the string after "sh -c").
func remoteShellArgv(argv []string, depth int) (string, bool) {
	for i, word := range argv {
		switch name := programName(word); {
		case netcatNames[name]:
			if netcatRunsShell(argv[i+1:]) {
				return strings.Join(argv[i:], " "), true
			}
		case name == "socat":
			if socatJoinsShell(argv[i+1:]) {
				return strings.Join(argv[i:], " "), true
			}
		}
	}
	if depth >= maxShellDepth {
		return "", false
	}
	for _, word := range argv {
		if !strings.ContainsAny(word, " \t\n;|&") {
			continue
		}
		for _, simple := range launch.SplitCommands(word) {
			if ev, ok := remoteShellArgv(simple, depth+1); ok {
				return ev, true
			}
		}
	}
	return "", false
}

// programName is the file name of a program in lower case, without its folder and ".exe".
func programName(word string) string {
	word = strings.ToLower(strings.ReplaceAll(word, `\`, "/"))
	if i := strings.LastIndexByte(word, '/'); i >= 0 {
		word = word[i+1:]
	}
	return strings.TrimSuffix(word, ".exe")
}

// isShell reports whether a value names a shell to run: "/bin/bash", "cmd.exe", "bash -i".
func isShell(value string) bool {
	first, _, _ := strings.Cut(strings.TrimSpace(value), " ")
	return shellNames[programName(first)]
}

// netcatRunsShell reads netcat's arguments: -e or -c (alone or last in a group of short flags,
// "-lvpe"), --exec or --sh-exec, with a shell as the value.
func netcatRunsShell(args []string) bool {
	for i, a := range args {
		if value, ok := strings.CutPrefix(a, "--exec="); ok && isShell(value) {
			return true
		}
		if value, ok := strings.CutPrefix(a, "--sh-exec="); ok && isShell(value) {
			return true
		}
		takesProgram := a == "--exec" || a == "--sh-exec"
		if !takesProgram && len(a) >= 2 && a[0] == '-' && a[1] != '-' {
			last := a[len(a)-1]
			takesProgram = (last == 'e' || last == 'c') && isLetters(a[1:])
		}
		if takesProgram && i+1 < len(args) && isShell(args[i+1]) {
			return true
		}
		// The value glued to the flag: -e/bin/sh.
		if len(a) > 2 && (strings.HasPrefix(a, "-e") || strings.HasPrefix(a, "-c")) && strings.ContainsAny(a[2:3], `/\`) && isShell(a[2:]) {
			return true
		}
	}
	return false
}

func isLetters(s string) bool {
	for _, c := range s {
		if (c < 'a' || c > 'z') && (c < 'A' || c > 'Z') {
			return false
		}
	}
	return s != ""
}

// socatJoinsShell reads socat's addresses: one runs a shell (exec: or system:), another reaches
// the network.
func socatJoinsShell(args []string) bool {
	shell, network := false, false
	for _, a := range args {
		kind, rest, ok := strings.Cut(a, ":")
		if !ok {
			continue
		}
		kind = strings.ToLower(kind)
		if kind == "exec" || kind == "system" {
			program := strings.Trim(rest, `"'`)
			if i := strings.IndexAny(program, ", "); i >= 0 {
				program = program[:i]
			}
			shell = shell || isShell(program)
			continue
		}
		for _, n := range socatNetwork {
			network = network || strings.HasPrefix(kind, n)
		}
	}
	return shell && network
}

// maskKeys hides the words of a quoted command that are keys by their form, so the evidence
// can be shown and stored like any other text.
func maskKeys(s string) string {
	words := strings.Split(s, " ")
	for i, w := range words {
		if HasTokenPrefix(w) || HasURLPassword(w) {
			words[i] = secrets.Mask
		}
	}
	return strings.Join(words, " ")
}
