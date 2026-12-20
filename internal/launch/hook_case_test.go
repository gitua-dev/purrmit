package launch

import (
	"reflect"
	"testing"
)

// A hook line of a third-party tool that branches by system with
// `case` was named after a pattern (`cygwin*`). The line below has the shape of that hook (made-up
// values): Windows arms with `echo`, `cat` and PowerShell, the POSIX arm runs a script with sh.
const orcaShape = `if [ -z "${HOME-}" ]; then case "${OSTYPE-}" in msys*|cygwin*|win32*) printf '{}'; ` +
	`if [ -z "${A-}" ] || [ -z "${B-}" ]; then exit 0; fi; { command -p cat 2>/dev/null || cat; } >/dev/null 2>&1 || : ;; ` +
	`*) { command -p cat 2>/dev/null || cat; } >/dev/null 2>&1 || :; printf '{}' ;; esac; ` +
	`else case "${OSTYPE-}" in msys*|cygwin*|win32*) if [ -f "${HOME}/.tool/hooks/agent-hook.cmd" ]; then ` +
	`case "${HOME}" in /*) if [ -f "${SYSTEMROOT}/System32/WindowsPowerShell/v1.0/powershell.exe" ]; then ` +
	`"${SYSTEMROOT}/System32/WindowsPowerShell/v1.0/powershell.exe" -NoProfile -Command x; else printf '{}'; fi ;; ` +
	`*) "${HOME}/.tool/hooks/agent-hook.cmd" ;; esac; else printf '{}'; fi ;; ` +
	`*) if [ -n "${HOME-}" ] && [ -x "${HOME-}/.tool/hooks/agent-hook.sh" ]; then TOOL_ID="${TOOL_ID:-}"; export TOOL_ID; ` +
	`/bin/sh "${HOME-}/.tool/hooks/agent-hook.sh"; else printf '{}'; fi ;; esac; fi`

func TestCaseIsSyntax(t *testing.T) {
	for _, tc := range []struct{ line, key, name string }{
		{orcaShape, "~/.tool/hooks/agent-hook.sh", "agent-hook"},
		{`case "${OSTYPE-}" in msys*|cygwin*) exit 0 ;; *) /opt/tools/baz-hook ;; esac`, "/opt/tools/baz-hook", "baz-hook"},
		{"case \"$X\" in\n  a) /opt/a/run.sh ;;\n  *) /opt/b/run.sh\n  ;;\nesac", "/opt/a/run.sh", "run"},
		{`case $X in (ghp_secret1234|b) exit 0;; esac; /x/y`, "/x/y", "y"},
	} {
		key, name := HookProgram(tc.line, nil)
		if key != tc.key || name != tc.name {
			t.Errorf("HookProgram(%q) = %q, %q; want %q, %q", tc.line, key, name, tc.key, tc.name)
		}
	}
}

func TestSplitCommandsDropsCase(t *testing.T) {
	got := SplitCommands(`case "$X" in a|b) foo 1 ;; c) case $Y in d) bar;; esac; baz ;;& *) qux;& esac; last`)
	want := [][]string{{}, {"foo", "1"}, {"bar"}, {}, {"baz"}, {"qux"}, {}, {"last"}}
	var clean [][]string
	for _, c := range got {
		if c == nil {
			c = []string{}
		}
		clean = append(clean, c)
	}
	if !reflect.DeepEqual(clean, want) {
		t.Errorf("SplitCommands = %q, want %q", clean, want)
	}
}

// A pattern never reaches a launch either (checks read launches).
func TestHookLaunchesSkipPatterns(t *testing.T) {
	for _, l := range HookLaunches(`case $X in ghp_secret*|other) /opt/a ;; esac`, nil) {
		if l.Command != "/opt/a" {
			t.Errorf("launch %q from a case pattern", l.Command)
		}
	}
}
