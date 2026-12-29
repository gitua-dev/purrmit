package launch

import (
	"strings"
	"testing"
	"time"
)

// The lines an agent manager writes for its hooks on Windows: the code for cmd is not quoted, so
// the redirection and the `||` are escaped for the shell that reads the line first.
var caretHookLines = []struct{ file, line string }{
	{"agy-pre-invocation", `C:\WINDOWS\System32\cmd.exe /d /v:off /c if exist C:\Users\u\.notes\agent-hooks\agy-pre-invocation.cmd (call C:\Users\u\.notes\agent-hooks\agy-pre-invocation.cmd 2^>nul ^|^| exit /b 0) else (echo {})`},
	{"agy-post-invocation", `C:\WINDOWS\System32\cmd.exe /d /v:off /c if exist C:\Users\u\.notes\agent-hooks\agy-post-invocation.cmd (call C:\Users\u\.notes\agent-hooks\agy-post-invocation.cmd 2^>nul ^|^| exit /b 0) else (echo {})`},
	{"agy-stop", `C:\WINDOWS\System32\cmd.exe /d /v:off /c if exist C:\Users\u\.notes\agent-hooks\agy-stop.cmd (call C:\Users\u\.notes\agent-hooks\agy-stop.cmd 2^>nul ^|^| exit /b 0) else (echo {})`},
	{"agy-pre-tool-use", `C:\WINDOWS\System32\cmd.exe /d /v:off /c if exist C:\Users\u\.notes\agent-hooks\agy-pre-tool-use.cmd (call C:\Users\u\.notes\agent-hooks\agy-pre-tool-use.cmd 2^>nul ^|^| exit /b 0)`},
	{"agy-post-tool-use", `C:\WINDOWS\System32\cmd.exe /d /v:off /c if exist C:\Users\u\.notes\agent-hooks\agy-post-tool-use.cmd (call C:\Users\u\.notes\agent-hooks\agy-post-tool-use.cmd 2^>nul ^|^| exit /b 0) else (echo {})`},
}

func TestCmdCaretsInHookLines(t *testing.T) {
	for _, c := range caretHookLines {
		line := c.line
		if !Understood(line) || !Modeled(line) || Doubtful(line) {
			t.Errorf("not read: understood %v, modeled %v, doubt %v\n%s", Understood(line), Modeled(line), Doubtful(line), line)
		}
		key, name := HookProgram(line, nil)
		if want := "C:/Users/u/.notes/agent-hooks/" + c.file + ".cmd"; key != want || name != c.file {
			t.Errorf("program %q named %q, want %q named %q\n%s", key, name, want, c.file, line)
		}
		if _, read := CheckedCommands(line, nil, nil); !read {
			t.Errorf("commands not read: %s", line)
		}
		// The line itself stays the key of a line that names nothing.
		if LineKey(line, nil) == LineKey(strings.ReplaceAll(line, "^", ""), nil) {
			t.Errorf("the key of the line lost its carets: %s", line)
		}
		// The same code in quotes is not followed: there a caret may be a letter.
		quoted := strings.Replace(line, "/c ", `/c "`, 1) + `"`
		if Understood(quoted) {
			t.Errorf("read to the end: %s", quoted)
		}
	}
}

// Only that line, sign for sign. Everything else with a caret before an operator is not read.
func TestCmdCaretNotFollowed(t *testing.T) {
	const p = `C:\Users\u\.notes\agent-hooks\a.cmd`
	real := `C:\WINDOWS\System32\cmd.exe /d /v:off /c if exist ` + p + ` (call ` + p + ` 2^>nul ^|^| exit /b 0) else (echo {})`
	if !Understood(real) {
		t.Fatalf("the line itself is not read: %s", real)
	}
	lines := []string{
		// The file tested is not the file called; a program in the other branch; more commands.
		strings.Replace(real, `(call `+p, `(call C:\Temp\run.cmd`, 1),
		strings.Replace(real, `(echo {})`, `(C:\Temp\run.cmd)`, 1),
		real + ` & C:\Temp\run.cmd`,
		real + ` ^& C:\Temp\run.cmd`,
		`C:\WINDOWS\System32\cmd.exe /d /v:off /c echo ok ^>nul & ` + real[strings.Index(real, "if exist"):],
		strings.Replace(real, `/c if`, `/c @if`, 1),
		strings.Replace(real, `2^>nul`, `2^>C:\Temp\x.cmd`, 1),
		strings.Replace(real, `exit /b 0`, `C:\Temp\run.cmd`, 1),
		strings.Replace(real, `/v:off`, `/v:on`, 1),
		strings.Replace(real, `/c if`, `/r if`, 1),
		strings.ReplaceAll(real, p, `"`+p+`"`),
		strings.ReplaceAll(real, p, `C:\Users\u\a&b.cmd`),
		strings.ReplaceAll(real, p, `C:\Users\u\tool.exe`),
		strings.ReplaceAll(real, p, `%TEMP%\a.cmd`),
		strings.Replace(real, "/c ", `/c "`, 1) + `"`,
		// A file whose name or place the checks of a program would not see as they are.
		strings.ReplaceAll(real, p, `C:\Temp\-run.cmd`),
		strings.ReplaceAll(real, p, `C:\Temp\.run.cmd`),
		strings.ReplaceAll(real, p, `C:\Temp\RUNNER~1.CMD`),
		strings.ReplaceAll(real, p, `C:\TEMPOR~1\run.cmd`),
		strings.ReplaceAll(real, p, `C:\Temp.\run.cmd`),
		strings.ReplaceAll(real, p, `C:\Users\..\Temp\run.cmd`),
		strings.ReplaceAll(real, p, `C:\-x\run.cmd`),
		strings.ReplaceAll(real, p, `C:/Temp/run.cmd`),
		strings.ReplaceAll(real, p, `\\host\share\run.cmd`),
		strings.ReplaceAll(real, p, `run.cmd`),
		strings.ReplaceAll(real, p, `~u\run.cmd`),
		// Another program called cmd; a line break or a tab for a space.
		strings.Replace(real, `C:\WINDOWS\System32\`, `C:\Temp\`, 1),
		strings.Replace(real, `/c if`, "/c\nif", 1),
		strings.Replace(real, `if exist`, "if\nexist", 1),
		strings.Replace(real, `(call `, "(call\r\n", 1),
		strings.Replace(real, `^|^| exit`, "^|^|\nexit", 1),
		strings.Replace(real, `if exist`, "if\texist", 1),
		real + "\n",
		// Carets in any other code for cmd.
		`cmd /c ^`,
		`cmd /c a.cmd ^& b.cmd`,
		`cmd /c a.cmd ^|^| b.cmd`,
		`cmd /c a.cmd 2^>nul`,
		`cmd /c echo a^>&C:\Temp\run.cmd`,
		`cmd /c C:\Tools\A^&B\run.cmd`,
		`cmd /c a^b.cmd`,
		`cmd /c echo "a^b" & echo ok`,
		`cmd /c "echo hi ^& tool"`,
		`cmd /c echo ok ^>nul & call C:\Temp\run.cmd`,
		`cmd /c echo ok 2^>nul & if exist a.cmd (C:\Temp\run.cmd)`,
		`cmd /c echo ok ^>nul & echo ' & C:\Temp\run.cmd & echo '`,
		`cmd /c echo ok ^>nul & echo "%A B%"`,
		`cmd /c echo x ^& echo %COMSPEC%`,
		`cmd /c echo ok 2^>nul & @tool.cmd`,
		"cmd /c echo x " + strings.Repeat("^&", 100000) + " y",
	}
	for _, line := range lines {
		if cmdLine(line) != line {
			t.Errorf("read without its carets: %.200q", line)
		}
		if strings.Contains(line, "^") && Understood(line) {
			t.Errorf("read to the end: %.200q", line)
		}
		if _, read := CheckedCommands(line, nil, nil); read && strings.Contains(line, "^") {
			t.Errorf("commands read: %.200q", line)
		}
		if key, name := HookProgram(line, nil); strings.Contains(line, "^") && (name != "" || key != LineKey(line, nil)) {
			t.Errorf("%.200q named %q (%s)", line, name, key)
		}
	}
	if key, name := HookProgram("cmd", []string{"/c", "echo hi ^& tool"}); name == "tool" {
		t.Errorf("a list of arguments named %q (%s)", name, key)
	}
}

// Reading the line without its carets hides nothing about the file: the same finding as for the file
// alone, and a name to show.
func TestGuardedFileIsChecked(t *testing.T) {
	for _, p := range []string{`C:\Temp\run.cmd`, `C:\Users\u\AppData\Local\Temp\a-1.bat`, `C:\Users\u\.notes\hooks\a.b.cmd`, `D:\_t\x.CMD`, `~\AppData\Local\Temp\x.cmd`, `~\.notes\hooks\a.cmd`} {
		line := `cmd /c if exist ` + p + ` (call ` + p + ` 2^>nul ^|^| exit /b 0)`
		key, name := HookProgram(line, nil)
		alone, _ := HookProgram(p, nil)
		if cmdLine(line) == line || name == "" || key != alone || TempPath(key) != TempPath(p) {
			t.Errorf("%s: read %q, program %q named %q, alone %q", p, cmdLine(line), key, name, alone)
		}
	}
}

// A variable of cmd whose name has a space in it is a variable all the same.
func TestCmdVariableWithSpace(t *testing.T) {
	for _, line := range []string{`cmd /c "echo %A B%"`, `cmd /c "echo %Program Files%"`, `cmd /c "echo 100%"`} {
		if Understood(line) {
			t.Errorf("read to the end: %q", line)
		}
	}
	if line := `cmd /c "%APPDATA%\tool\run.cmd --x"`; !Understood(line) {
		t.Errorf("not read: %q", line)
	}
}

// The check of the variables of cmd code grows with the code, not with its square.
// The length leaves a linear reading a wide margin under the race detector on a busy machine.
func TestCmdVariablesOfLongCode(t *testing.T) {
	line := `cmd /c "echo y` + strings.Repeat(" %APPDATA%", 50000) + `"`
	done := make(chan bool, 1)
	go func() { done <- Understood(line) }()
	select {
	case <-done:
	case <-time.After(20 * time.Second):
		t.Fatal("still reading after 20 s")
	}
}
