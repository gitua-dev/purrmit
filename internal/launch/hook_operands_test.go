package launch

import (
	"strings"
	"testing"
)

// Hook names and program keys of shell lines.

// A word of a line becomes a hook's name or program key only as the program itself or
// as the file a file test looks at (`-x`, `-f`, ... followed by a path). An operand of `test -n`,
// `[ … = … ]` or an argument of a program run as a condition is a value, and a value may be a key:
// no part of it may leave the reader, though it holds a slash.
func TestHookProgramTestOperandsAreNotNames(t *testing.T) {
	const secret = "FIXTURE-SECRET/with/slash"
	lines := []string{
		`test -n '` + secret + `'`,
		`[ -n "` + secret + `" ]`,
		`[[ "$TOKEN" == ` + secret + ` ]]`,
		`[ "` + secret + `" = x ] && :`,
		`test -n '` + secret + `' && :`,
		`if [ -z "` + secret + `" ]; then :; fi`,
		`if grep -q x ` + secret + `; then :; fi`,
		`[ -n "a" -a "` + secret + `" ]`,
		`/bin/sh -c 'test -n "` + secret + `"'`,
		`node -e 'require("` + secret + `")'`,
		`python3 -c "open('` + secret + `')"`,
		`mytool fixture-secret-abcdefghijklmnopqrstuvwxyz`,
	}
	for _, line := range lines {
		key, name := HookProgram(line, nil)
		for _, part := range []string{"FIXTURE", "SECRET", "with/slash", "slash", "fixture-secret"} {
			if strings.Contains(key, part) || strings.Contains(name, part) {
				t.Errorf("%q: key %q, name %q hold %q", line, key, name, part)
			}
		}
	}
	// A file test still names the file it looks at.
	for _, c := range []struct{ line, key, name string }{
		{`test -x /opt/tool/run`, "/opt/tool/run", "run"},
		{`[ ! -f ~/.tool/on ]`, "~/.tool/on", "on"},
		{`test -n "$X" && test -x /opt/tool/run`, "/opt/tool/run", "run"},
	} {
		if key, name := HookProgram(c.line, nil); key != c.key || name != c.name {
			t.Errorf("%q: %q, %q; want %q, %q", c.line, key, name, c.key, c.name)
		}
	}
}

// A line that names no program never becomes a key as it is written: the key is a
// digest of the line, so a value in it (`TOKEN=…`) stays out of the record.
func TestHookProgramLineWithoutProgramIsADigest(t *testing.T) {
	for _, line := range []string{`TOKEN=FIXTURE-SECRET`, `export TOKEN=FIXTURE-SECRET; :`, `env API_KEY=FIXTURE-SECRET`, `: FIXTURE-SECRET`, `[ -n FIXTURE-SECRET ]`} {
		key, name := HookProgram(line, nil)
		if strings.Contains(key, "FIXTURE") || strings.Contains(name, "FIXTURE") || !strings.HasPrefix(key, "cmd:") {
			t.Errorf("%q: key %q, name %q", line, key, name)
		}
	}
	a, _ := HookProgram(`TOKEN=one`, nil)
	b, _ := HookProgram(`TOKEN=two`, nil)
	if a == b {
		t.Errorf("two lines, one digest %q", a)
	}
	c, _ := HookProgram(`TOKEN=one`, nil)
	if a != c {
		t.Errorf("one line, two digests %q %q", a, c)
	}
}

// The wrappers in front of a program, with their options, are not the program and do
// not stop the reader, in any order.
func TestHookProgramWrappersWithOptions(t *testing.T) {
	cases := []struct{ line, key, name string }{
		{`exec env MODE=1 /opt/tool/p`, "/opt/tool/p", "p"},
		{`env -u MODE /opt/tool/p`, "/opt/tool/p", "p"},
		{`env --unset MODE /opt/tool/p`, "/opt/tool/p", "p"},
		{`env --unset=MODE /opt/tool/p`, "/opt/tool/p", "p"},
		{`env -i /opt/tool/p`, "/opt/tool/p", "p"},
		{`env - /opt/tool/p`, "/opt/tool/p", "p"},
		{`env -C /tmp /opt/tool/p`, "/opt/tool/p", "p"},
		{`/usr/bin/env -i PATH=/bin /opt/tool/p`, "/opt/tool/p", "p"},
		{`command -p /opt/tool/p`, "/opt/tool/p", "p"},
		{`nohup /opt/tool/p`, "/opt/tool/p", "p"},
		{`nice -n 5 /opt/tool/p`, "/opt/tool/p", "p"},
		{`nice -5 /opt/tool/p`, "/opt/tool/p", "p"},
		{`nice --adjustment=5 /opt/tool/p`, "/opt/tool/p", "p"},
		{`timeout 5 /opt/tool/p`, "/opt/tool/p", "p"},
		{`timeout -s KILL -k 2 10s /opt/tool/p --x`, "/opt/tool/p", "p"},
		{`timeout --signal=TERM 1.5m /opt/tool/p`, "/opt/tool/p", "p"},
		{`sudo -u x /opt/tool/p`, "/opt/tool/p", "p"},
		{`sudo -E -u x -- /opt/tool/p`, "/opt/tool/p", "p"},
		{`sudo --user=x /opt/tool/p`, "/opt/tool/p", "p"},
		{`exec -a name /opt/tool/p`, "/opt/tool/p", "p"},
		{`nohup nice -n 5 timeout 5 env A=1 mytool --x`, "cmd:mytool", "mytool"},
		{`[ -x /opt/tool/p ] && exec env MODE=1 /opt/tool/p`, "/opt/tool/p", "p"},
		{`sh -c 'exec env MODE=1 /opt/tool/p'`, "/opt/tool/p", "p"},
		// A lookup stays a lookup behind a wrapper word.
		{`command -v mytool && mytool --x`, "cmd:mytool", "mytool"},
	}
	for _, c := range cases {
		if key, name := HookProgram(c.line, nil); key != c.key || name != c.name {
			t.Errorf("%q:\n got  %q, %q\n want %q, %q", c.line, key, name, c.key, c.name)
		}
	}
	// Wrappers with nothing behind them name nothing.
	for _, line := range []string{`nohup`, `sudo -u x`, `timeout 5`, `env -u MODE`, `nice -n 5`} {
		if _, name := HookProgram(line, nil); name != "" {
			t.Errorf("%q: named %q", line, name)
		}
	}
}

// The variables of `env -u NAME prog` are not the program in the launches the checks read.
func TestHookLaunchesEnvOptions(t *testing.T) {
	ls := HookLaunches(`env -u MODE -C /tmp TOKEN=x /opt/tool/p run`, nil)
	if len(ls) != 1 || ls[0].Command != "/opt/tool/p" || len(ls[0].Env) != 1 || ls[0].Env[0].Name != "TOKEN" {
		t.Errorf("launches: %+v", ls)
	}
}

func TestHookAssignmentNames(t *testing.T) {
	for i, line := range []string{
		`$env:NTFY_TOKEN='FIXTURE-SECRET'`, `$TOKEN='FIXTURE-SECRET'`, `$TOKEN = "FIXTURE-SECRET"`,
		`[Environment]::SetEnvironmentVariable('TOKEN','FIXTURE-SECRET')`, `Set-Item env:TOKEN FIXTURE-SECRET`,
		`export TOKEN=FIXTURE-SECRET`, `set TOKEN=FIXTURE-SECRET`, `env:TOKEN`,
	} {
		if key, name := HookProgram(line, nil); name != "" || !strings.HasPrefix(key, "cmd:#") {
			t.Errorf("assignment %d named a program", i)
		}
		key, name := HookProgram(line+"; tool", nil)
		if strings.HasPrefix(line, "[") {
			// A .NET call is syntax the reader does not model: the line names nothing.
			if name != "" || !strings.HasPrefix(key, "cmd:#") {
				t.Errorf("assignment %d: a line in syntax not modeled named %q", i, name)
			}
			continue
		}
		if name != "tool" || key != "cmd:tool" {
			t.Errorf("assignment %d hid the program", i)
		}
	}
	if key, name := HookProgram(`powershell -Command "$env:TOKEN='FIXTURE-SECRET'; tool"`, nil); name != "tool" || key != "cmd:tool" {
		t.Error("nested assignment named a program")
	}
}

func TestHookPositionalValue(t *testing.T) {
	if key, name := HookProgram("pushover-cli FIXTURE-SECRET", nil); name != "pushover-cli" || key != "cmd:pushover-cli" {
		t.Error("positional value entered hook identity")
	}
}
