package launch

import (
	"strings"
	"testing"
)

// A value never becomes a hook's name through syntax the reader does not model.
func TestNameNeverFromSyntaxNotModeled(t *testing.T) {
	for _, line := range []string{
		`ARGS=(--token FIXTURE-SECRET-q9302z); notify1 "${ARGS[@]}"`,
		`cmd /c "set API_KEY=one;FIXTURE-SECRET-q9301z&& tool"`,
		`API_KEY=$'a\' FIXTURE-SECRET-q9304z' notify3 \'`,
		`X=$"FIXTURE-SECRET-q9305z" tool`,
		`f(){ FIXTURE-SECRET-q9306z; }; f`,
		`echo $((FIXTURE_SECRET_q9307z)); tool`,
	} {
		key, name := HookProgram(line, nil)
		if name != "" || strings.Contains(key, "FIXTURE") {
			t.Errorf("%s: named %q, key %q", line, name, key)
		}
	}
}

// The understood shapes are read; a shape outside them is not.
func TestUnderstoodShapes(t *testing.T) {
	for _, line := range []string{
		`/opt/tool/run`, `a && b || c; d | e`, `X=1 tool`, `tool 2>&1 >/dev/null`, `tool <input.json`,
		`if [ -x /opt/t ]; then /opt/t; fi`, `case "$X" in a) /opt/a ;; *) /opt/b ;; esac`,
		`{ /opt/tool/run; } 2>/dev/null`, `bash -c '/opt/tool/run'`, `echo $(date)`,
		`cmd /c npx -y pkg@1.0.0`, `$env:MODE='quiet'`, `${CLAUDE_PLUGIN_ROOT}/scripts/x.sh`,
		`$GEMINI_PROJECT_DIR/.gemini/hooks/x.sh`, `node "$CURSOR_PROJECT_DIR"/x.js`, `"${GEMINI_CWD}/x.sh" --quiet`,
		`cd "${GEMINI_PROJECT_DIR:-.}" && bash .claude/x.sh`, `${CURSOR_PLUGIN_ROOT:-.}/x.sh`,
	} {
		if !Understood(line) {
			t.Errorf("%s: not understood", line)
		}
	}
	for _, line := range []string{
		`eval x`, `x | sh`, `sh`, `bash -s`, `python3 -`, `sh < x`, `$X/tool`, `X=/opt; $X/tool`,
		`HOME=/opt; $HOME/t`, `${HOME}/../t`, `a=(1 2)`, `f() { x; }`, `echo $((1))`, `cat <(x)`,
		`trap x EXIT`, `cmd /c "a;b"`, `powershell -Command "$x = 1; & $x"`, `bash -c 'eval x'`,
	} {
		if Understood(line) {
			t.Errorf("%s: understood", line)
		}
	}
}

func FuzzUnderstood(f *testing.F) {
	for _, s := range []string{`a && b`, `if x; then y; fi`, `cmd /c "%APPDATA%\x.cmd" a`, `$(a $(b))`, `case x in a) b;; esac`} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, line string) {
		if len(line) > 4096 {
			return
		}
		u := Understood(line)
		if u && !Modeled(line) {
			t.Errorf("understood but not modeled: %q", line)
		}
		key, name := HookProgram(line, nil)
		if name != "" && !plainName.MatchString(name) {
			t.Errorf("name %q of %q", name, line)
		}
		_ = key
	})
}
