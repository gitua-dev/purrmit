package launch

import (
	"strings"
	"testing"

	"github.com/gitua-dev/purrmit/internal/model"
)

func TestHookProgram(t *testing.T) {
	cases := []struct {
		command   string
		args      []string
		key, name string
	}{
		// The shapes of a real Windows machine (tests/fixtures/real/windows).
		{`cmd.exe /d /c "~\.agent-hub\hooks\agent-hub-hook.exe" claude`, nil, "~/.agent-hub/hooks/agent-hub-hook.exe", "agent-hub-hook"},
		{`cmd /d /s /c ""%APPDATA%/tool/app/bin/1.0.23/deck.cmd" status "abc" --event "SessionStart""`, nil, "%APPDATA%/tool/app/bin/1.0.23/deck.cmd", "deck"},
		{`cmd /d /s /c ""%APPDATA%/tool/app/bin/1.0.23/deck.cmd" status "abc" --event "Stop""`, nil, "%APPDATA%/tool/app/bin/1.0.23/deck.cmd", "deck"},
		{`~/tools/hooks/notify.cmd`, nil, "~/tools/hooks/notify.cmd", "notify"},
		{`"C:\Program Files\Tool\hook.exe" --event Stop`, nil, "C:/Program Files/Tool/hook.exe", "hook"},
		{`cmd /c "C:\Program Files\Tool\hook.exe" --event Stop`, nil, "C:/Program Files/Tool/hook.exe", "hook"},
		// Shell wrappers and interpreters.
		{`sh -c '~/bin/log-tool.sh "$1"'`, nil, "~/bin/log-tool.sh", "log-tool"},
		{`bash -lc "python3 /opt/hooks/audit.py --all"`, nil, "/opt/hooks/audit.py", "audit"},
		{`node ./hooks/format.mjs`, nil, "./hooks/format.mjs", "format"},
		{`powershell -NoProfile -File C:\hooks\done.ps1`, nil, "C:/hooks/done.ps1", "done"},
		{`pwsh -Command "& 'C:\hooks\done.ps1' -Quiet"`, nil, "C:/hooks/done.ps1", "done"},
		{`env FOO=1 BAR=2 /usr/local/bin/guard --strict`, nil, "/usr/local/bin/guard", "guard"},
		{`FOO=1 ./guard.sh`, nil, "./guard.sh", "guard"},
		{`bash ~/hooks/x.sh`, nil, "~/hooks/x.sh", "x"},
		// Commands found on PATH.
		{`git pull`, nil, "cmd:git pull", "git pull"},
		{`git pull --rebase`, nil, "cmd:git pull", "git pull"},
		{`mytool --event SessionStart`, nil, "cmd:mytool", "mytool"},
		{`mytool --event Stop`, nil, "cmd:mytool", "mytool"},
		{`jq -r .tool_input | tee -a log`, nil, "cmd:jq", "jq"},
		{`npx -y prettier@3.1.0 --write .`, nil, "cmd:npx prettier", "npx prettier"},
		{`python -m black .`, nil, "cmd:python -m black", "black"},
		{`uvx ruff@0.5.0 check`, nil, "cmd:uvx ruff", "uvx ruff"},
		// Arguments given apart from the command.
		{`/opt/tool/run`, []string{"--event", "Stop"}, "/opt/tool/run", "run"},
		// Words of the shell before the program are not the program.
		{`cmd.exe /d /s /c call "%APPDATA%/agent-hub/client/bin/1.0.23/agent-hub.cmd" hook claude --event PreToolUse`, nil, "%APPDATA%/agent-hub/client/bin/1.0.23/agent-hub.cmd", "agent-hub"},
		{`C:\WINDOWS\System32\cmd.exe`, []string{"/d", "/v:off", "/c", "if exist", `~\tools\notes\notes-hook.exe`, "hook", "||", "echo", "{}&", "exit", "0"}, "~/tools/notes/notes-hook.exe", "notes-hook"},
		{`cmd /c IF NOT EXIST C:\tools\run.cmd exit 0`, nil, "C:/tools/run.cmd", "run"},
		{`cmd /c start "" /b C:\tools\tray.exe --quiet`, nil, "C:/tools/tray.exe", "tray"},
		{`sh -c 'exec /opt/tool/run --event Stop'`, nil, "/opt/tool/run", "run"},
		{`nohup mytool --watch`, nil, "cmd:mytool", "mytool"},
		{`call`, nil, lineKey(`call`, nil), ""},
		// A redirection is not the program (a row was once named `2>nul`).
		{`C:\WINDOWS\System32\cmd.exe`, []string{"/d", "/v:off", "/c", "2>nul", `~\.deck\agent-hooks\deck-hook.exe`, "claude", "||", "(echo", "{}&", "exit", "0)"}, "~/.deck/agent-hooks/deck-hook.exe", "deck-hook"},
		{`cmd /c >nul 2>&1 C:\tools\run.exe --quiet`, nil, "C:/tools/run.exe", "run"},
		{`cmd /c > nul C:\tools\run.exe`, nil, "C:/tools/run.exe", "run"},
		{`sh -c '2>/dev/null /opt/tool/run --event Stop'`, nil, "/opt/tool/run", "run"},
		{`/opt/tool/run --event Stop >>/tmp/log 2>&1`, nil, "/opt/tool/run", "run"},
		{`mytool <input.json`, nil, "cmd:mytool", "mytool"},
		// Preparations of the shell are not the program either.
		{`cmd /c set DECK=1&& C:\tools\run.exe`, nil, "C:/tools/run.exe", "run"},
		{`cmd /c "cd /d C:\tools && run.cmd --event Stop"`, nil, "run.cmd", "run"},
		{`cmd /c chcp 65001 >nul & C:\tools\run.exe`, nil, "C:/tools/run.exe", "run"},
		{`cmd /c @echo off & C:\tools\run.exe`, nil, "C:/tools/run.exe", "run"},
		{`sh -c 'cd ~/tool && ./run.sh'`, nil, "./run.sh", "run"},
		{`export A=b; /opt/tool/run`, nil, "/opt/tool/run", "run"},
		{`cmd /c (C:\tools\run.exe hook || echo {})`, nil, "C:/tools/run.exe", "run"},
		{`echo done`, nil, lineKey(`echo done`, nil), ""},
		{`cd /tmp`, nil, "cmd:cd", "cd"},
		{`>nul`, nil, lineKey(`>nul`, nil), ""},
		// Nothing to read.
		{``, nil, lineKey(``, nil), ""},
		{`   `, nil, lineKey(`   `, nil), ""},
		// Only assignments: the line holds values, so it is neither a key nor a name (a digest).
		{`TOKEN=FIXTURE-VALUE`, nil, lineKey(`TOKEN=FIXTURE-VALUE`, nil), ""},
		{`env A=b`, nil, lineKey(`env A=b`, nil), ""},
	}
	for _, c := range cases {
		key, name := HookProgram(c.command, c.args)
		if key != c.key || name != c.name {
			t.Errorf("%q %q:\n got  %q, %q\n want %q, %q", c.command, c.args, key, name, c.key, c.name)
		}
	}
}

// The POSIX shell family seen on a real macOS machine: rows were named `[`, `:` and `git` after
// the syntax around the program. Shell syntax, builtins and keywords never name a hook; the
// program run for its effect does, then the file a test looks at, then a program run as a
// condition, then nothing (the caller's fallback).
func TestHookProgramShellFamily(t *testing.T) {
	const hook = `"${HOME-}/.orca/agent-hooks/claude-hook.sh"`
	cases := []struct {
		command   string
		key, name string
	}{
		// `[ … ] && prog` and `test -x p && p`: the test is not the program.
		{`[ -x ` + hook + ` ] && ` + hook + ` --event Stop`, "~/.orca/agent-hooks/claude-hook.sh", "claude-hook"},
		{`[ -x "$HOME/.orca/agent-hooks/claude-hook.sh" ] && "$HOME/.orca/agent-hooks/claude-hook.sh" claude`, "~/.orca/agent-hooks/claude-hook.sh", "claude-hook"},
		{`test -x /opt/tool/run && /opt/tool/run --event Stop`, "/opt/tool/run", "run"},
		{`[[ -f ~/x.json ]] && mytool sync`, "cmd:mytool", "mytool"},
		{`command -v mytool >/dev/null 2>&1 && mytool --event Stop`, "cmd:mytool", "mytool"},
		// if/then/fi: the program in the branch wins over the one in the condition.
		{`if [ -x /opt/tool/run ]; then /opt/tool/run --event Stop; fi`, "/opt/tool/run", "run"},
		{`if git rev-parse --git-dir >/dev/null 2>&1; then ~/bin/snap.sh; fi`, "~/bin/snap.sh", "snap"},
		{`if git diff --quiet; then :; else ~/bin/notify.sh changed; fi`, "~/bin/notify.sh", "notify"},
		{"if [ -n \"$X\" ]\nthen\n  /opt/tool/run\nfi", "/opt/tool/run", "run"},
		{`while ! [ -f /tmp/ready ]; do sleep 1; done; /opt/tool/run`, "/opt/tool/run", "run"},
		{`{ /opt/tool/run; } 2>/dev/null`, "/opt/tool/run", "run"},
		// Only a condition: the program it runs, else the file it looks at.
		{`if git rev-parse --git-dir >/dev/null 2>&1; then :; fi`, "cmd:git rev-parse", "git rev-parse"},
		{`[ -x ~/bin/hook.sh ]`, "~/bin/hook.sh", "hook"},
		{`if [ -f ~/.tool/on ]; then :; fi`, "~/.tool/on", "on"},
		// `:` is the shell's no-op.
		{`: ; /opt/tool/run --event Stop`, "/opt/tool/run", "run"},
		{`:`, lineKey(`:`, nil), ""},
		{`: hook placeholder`, lineKey(`: hook placeholder`, nil), ""},
		{`true`, lineKey(`true`, nil), ""},
		{`[ -n "$X" ]`, lineKey(`[ -n "$X" ]`, nil), ""},
		// Words in front of the program.
		{`FOO=1 /opt/tool/run`, "/opt/tool/run", "run"},
		{`exec /opt/tool/run`, "/opt/tool/run", "run"},
		{`command /opt/tool/run --x`, "/opt/tool/run", "run"},
		{`env -i A=1 mytool --x`, "cmd:mytool", "mytool"},
		{`exec`, lineKey(`exec`, nil), ""},
		{`command`, lineKey(`command`, nil), ""},
		// Each of these behind a shell wrapper.
		{`/bin/sh -c '[ -x ` + hook + ` ] && ` + hook + ` --event PreInvocation'`, "~/.orca/agent-hooks/claude-hook.sh", "claude-hook"},
		{`/bin/sh -c 'if [ -x /opt/tool/run ]; then /opt/tool/run; fi'`, "/opt/tool/run", "run"},
		{`bash -lc ": ; exec /opt/tool/run --event Stop"`, "/opt/tool/run", "run"},
		{`/bin/sh -c ':'`, lineKey(`/bin/sh -c ':'`, nil), ""},
		{`sh -c 'FOO=1 command /opt/tool/run'`, "/opt/tool/run", "run"},
		// A builtin that only writes text is no program,
		// whatever stands after it; a line of nothing but such builtins names none.
		{`echo start; tool-e1 --x`, "cmd:tool-e1", "tool-e1"},
		{`echo start >> ~/hook.log; tool-e2 --x`, "cmd:tool-e2", "tool-e2"},
		{`echo "start" > /tmp/x; tool-e3`, "cmd:tool-e3", "tool-e3"},
		{`echo start && tool-e4`, "cmd:tool-e4", "tool-e4"},
		{`echo {} | tool-e5`, "cmd:tool-e5", "tool-e5"},
		{`echo x | tool-p1 && echo done`, "cmd:tool-p1", "tool-p1"},
		{`printf x >> ~/l; tool-e7`, "cmd:tool-e7", "tool-e7"},
		{`echo hi >> ~/h.log`, lineKey(`echo hi >> ~/h.log`, nil), ""},
		{`echo`, lineKey(`echo`, nil), ""},
		{`/bin/echo hi`, lineKey(`/bin/echo hi`, nil), ""},
		{`case "$X" in a*|b*) exit 0 ;; *) printf ok ;; esac`, lineKey(`case "$X" in a*|b*) exit 0 ;; *) printf ok ;; esac`, nil), ""},
		{`cmd /c "@echo hi & tool-w5"`, "cmd:tool-w5", "tool-w5"},
		// cmd prints "& tool-w6", sh starts tool-w6: shells disagree, so nothing names the line.
		{`cmd /c ECHO hi ^& tool-w6`, lineKey(`cmd /c ECHO hi ^& tool-w6`, nil), ""},
		{`powershell -NoProfile -Command "Write-Output x; tool-w7"`, "cmd:tool-w7", "tool-w7"},
		{`pwsh -Command "Write-Host x; Add-Content log.txt y; tool-w8 -a"`, "cmd:tool-w8", "tool-w8"},
		{`source ~/.profile; tool-s1`, "cmd:tool-s1", "tool-s1"},
		{`. ~/.nvm/nvm.sh && tool-s2 run`, "cmd:tool-s2", "tool-s2"},
		{`eval "$(tool-init x)"; trap '' PIPE; read -r line; tool-s3`, "cmd:tool-s3", "tool-s3"},
		{`umask 077; ulimit -n 1024; tool-s4`, "cmd:tool-s4", "tool-s4"},
		{`echo.sh --x`, "echo.sh", "echo"},
		{`~/bin/echo.sh --x`, "~/bin/echo.sh", "echo"},
		// The forms of the home folder are one program.
		{`${HOME}/bin/x.sh`, "~/bin/x.sh", "x"},
		{`${HOME:-/root}/bin/x.sh`, "~/bin/x.sh", "x"},
		{`%USERPROFILE%\bin\x.cmd`, "~/bin/x.cmd", "x"},
		{`$HOMEDIR/bin/x.sh`, "$HOMEDIR/bin/x.sh", "x"},
	}
	for _, c := range cases {
		key, name := HookProgram(c.command, nil)
		if key != c.key || name != c.name {
			t.Errorf("%q:\n got  %q, %q\n want %q, %q", c.command, key, name, c.key, c.name)
		}
		if neverNames[name] && !hasScriptExt(key) {
			t.Errorf("%q: named after shell syntax %q", c.command, name)
		}
	}
}

// Any text a settings file can hold goes through the reader without a panic, and the same line
// always gives the same answer.
func FuzzHookProgram(f *testing.F) {
	for _, s := range []string{`echo $(tool-sub)`, `python3 -m tool_mod`, `python3 -m test`, `cmd /d /s /c ""a.cmd" "b""`, `sh -c 'sh -c "sh -c x"'`, `env -i A=b`, `"`, `'`, `cmd /c`, "a\x00b", `powershell -File`,
		`[ -x "${HOME-}/a.sh" ] && "${HOME-}/a.sh" x`, `if git x; then :; else y; fi`, `: ; exec command env`, "while true\ndo sleep 1; done",
		`test -n 'a/b' && :`, `exec env -u A -- nice -n 5 timeout -s KILL 5 sudo -u x p`, `timeout`, `env -S`, `env -S "node /tmp/demo.js"`, `node -e 'x/y'`, "test -x /a\n/b"} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, line string) {
		key, name := HookProgram(line, nil)
		key2, name2 := HookProgram(line, nil)
		if key != key2 || name != name2 {
			t.Fatalf("not stable: %q", line)
		}
		if strings.TrimSpace(line) != "" && key == "" {
			t.Fatalf("empty key for %q", line)
		}
		// A word of the shell names nothing on its own. A script or module can share its name.
		if neverNames[name] && !hasScriptExt(key) && !strings.HasSuffix(key, " -m "+name) {
			t.Fatalf("named after shell syntax %q: %q", name, line)
		}
	})
}

// Words keeps the place of every word in the line, so that a reader can change one word and
// leave the rest as written; SplitCommands is the same reading without the places.
func TestWords(t *testing.T) {
	line := `A=1 "C:\Program Files\tool.cmd" 'two words' --x=\"q\" ; next|last && ще "не закрито`
	var texts []string
	for _, w := range Words(line) {
		raw := line[w.Start:w.End]
		if w.Start >= w.End || strings.TrimSpace(raw) != raw {
			t.Errorf("word %q stands at %q", w.Text, raw)
		}
		mark := ""
		if w.First {
			mark = "^"
		}
		texts = append(texts, mark+w.Text)
	}
	want := []string{"^A=1", `C:\Program Files\tool.cmd`, "two words", `--x="q"`, "^next", "^last", "^ще", "не закрито"}
	if strings.Join(texts, "\n") != strings.Join(want, "\n") {
		t.Errorf("words:\n%s\nwant:\n%s", strings.Join(texts, "\n"), strings.Join(want, "\n"))
	}
	if got := len(SplitCommands(line)); got != 4 {
		t.Errorf("simple commands: %d, want 4", got)
	}
	if Words("") != nil || Words("  ;; | ") != nil {
		t.Error("no words in an empty line")
	}
}

// A hook's line as programs with their arguments and variables.
func TestHookLaunches(t *testing.T) {
	show := func(ls []model.Launch) string {
		var out []string
		for _, l := range ls {
			var env []string
			for _, v := range l.Env {
				env = append(env, v.Name+"="+v.Value.Reveal())
			}
			out = append(out, strings.Join(env, ",")+" | "+l.Command+" | "+strings.Join(l.Args, ","))
		}
		return strings.Join(out, "\n")
	}
	cases := []struct {
		command string
		args    []string
		want    string
	}{
		{`node hook.js --event Stop`, nil, ` | node | hook.js,--event,Stop`},
		{`API_TOKEN=abc LOG=1 node "my hook.js"`, nil, `API_TOKEN=abc,LOG=1 | node | my hook.js`},
		{`env -i TOKEN=x tool run`, nil, `TOKEN=x | tool | run`},
		{`curl -s https://x.example | sh; KEY=1 report`, nil, " | curl | -s,https://x.example\n | sh | \nKEY=1 | report | "},
		{`TOKEN=only`, nil, `TOKEN=only |  | `},
		{`/opt/tool/hook`, []string{"--token", "x y"}, ` | /opt/tool/hook | --token,x y`},
		{`cmd.exe /d /s /c call "%APPDATA%/hub/hub.cmd" hook`, nil, ` | cmd.exe | /d,/s,/c,call,%APPDATA%/hub/hub.cmd,hook`},
		{``, []string{"x"}, ``},
	}
	for _, c := range cases {
		if got := show(HookLaunches(c.command, c.args)); got != c.want {
			t.Errorf("HookLaunches(%q, %q):\n%s\nwant:\n%s", c.command, c.args, got, c.want)
		}
	}
}

// Whatever the line, the words stand inside it in order, and the two other readers of a hook
// line built on them do not fail.
func FuzzWords(f *testing.F) {
	for _, seed := range []string{
		`cmd.exe /d /s /c call "%APPDATA%/hub/hub.cmd" hook --event Stop`, `A=1 B="two words" node 'my hook.js' | tee x; true`,
		`\"`, `"не закрито`, "a\nb\r\n\tc", `x\`, "ключ=\x00 значення", `''""`,
	} {
		f.Add(seed)
	}
	f.Fuzz(func(t *testing.T, line string) {
		at := 0
		for _, w := range Words(line) {
			if w.Start < at || w.End <= w.Start || w.End > len(line) {
				t.Fatalf("word %q at [%d,%d) after %d in a line of %d bytes", w.Text, w.Start, w.End, at, len(line))
			}
			at = w.End
		}
		for _, l := range HookLaunches(line, []string{"arg"}) {
			if l.Command == "" && len(l.Env) == 0 {
				t.Fatalf("an empty launch from %q", line)
			}
		}
		HookProgram(line, nil)
	})
}

func TestHookDisplay(t *testing.T) {
	tests := []struct{ command, key, name string }{
		{`python3 -m tool_mod`, "cmd:python3 -m tool_mod", "tool_mod"},
		{`echo $(tool-sub)`, lineKey(`echo $(tool-sub)`, nil), "tool-sub"},
		{`echo "$(tool-sub)"`, lineKey(`echo "$(tool-sub)"`, nil), "tool-sub"},
		{`echo '$(tool-sub)'`, lineKey(`echo '$(tool-sub)'`, nil), ""},
		{`echo \$(tool-sub)`, lineKey(`echo \$(tool-sub)`, nil), ""},
		{`echo # $(tool-sub)`, lineKey(`echo # $(tool-sub)`, nil), ""},
		{`echo $(tool-sub); git diff`, "cmd:git diff", "git diff"},
	}
	for _, tc := range tests {
		if key, name := HookProgram(tc.command, nil); key != tc.key || name != tc.name {
			t.Errorf("%q: got (%q, %q), want (%q, %q)", tc.command, key, name, tc.key, tc.name)
		}
	}
}
