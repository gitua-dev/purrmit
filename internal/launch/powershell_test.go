package launch

import (
	"strings"
	"testing"

	"github.com/gitua-dev/purrmit/internal/model"
)

// Every option of powershell.exe and pwsh that takes a value, written in full, as a beginning or
// as an alias, is read with its value, so the encoded script, the command or the file after it
// is still found.
func TestPowerShellOptionFamily(t *testing.T) {
	values := map[string]string{
		"-W": "Hidden", "-Wi": "1", "-WindowStyle": "hidden", "-ep": "Bypass", "-ex": "bypass",
		"-Exec": "Bypass", "-ExecutionPolicy": "Unrestricted", "-inp": "Text", "-InputFormat": "XML",
		"-o": "Text", "-OutputFormat": "Text", "-v": "2", "-Version": "5.1", "-wd": `C:\work`,
		"-WorkingDirectory": "/tmp", "-ps": "x.psc1", "-config": "x", "-ConfigurationName": "x",
		"-if": "Text", "-of": "XML", "-SettingsFile": "s.json", "-cu": "pipe",
	}
	switches := []string{"-NoP", "-NoProfile", "-NonI", "-NonInteractive", "-NoLogo", "-noe", "-NoExit", "-Sta", "-MTA"}
	for flag, value := range values {
		for _, sw := range switches {
			args := []string{sw, flag, value, "-enc", "SQBFAFgA"}
			info := Parse(&model.Launch{Command: "powershell.exe", Args: args})
			if !info.Encoded || info.ShellCommand != "SQBFAFgA" {
				t.Errorf("%s: encoded %v, command %q", strings.Join(args, " "), info.Encoded, info.ShellCommand)
			}
			args = []string{flag, value, sw, "-Command", "Get-Date"}
			if info := Parse(&model.Launch{Command: "pwsh", Args: args}); info.ShellCommand != "Get-Date" || info.Encoded {
				t.Errorf("%s: command %q", strings.Join(args, " "), info.ShellCommand)
			}
			line := "powershell " + flag + " " + value + " " + sw + " -c Get-Date"
			if code, _, ok := shellOperand("powershell", strings.Fields(line)[1:]); !ok || code != "Get-Date" {
				t.Errorf("%s: shell operand %q %v", line, code, ok)
			}
			if inner, ok := wrapped("powershell", strings.Fields(line)[1:]); !ok || len(inner) != 1 || strings.Join(inner[0], " ") != "Get-Date" {
				t.Errorf("%s: wrapped %v %v", line, inner, ok)
			}
		}
	}
	for _, flag := range []string{"-e", "-ec", "-en", "-enc", "-EncodedCommand", "/e", "/EncodedCommand"} {
		if !IsPSEncodedFlag(flag) || isPSValueOption(flag) {
			t.Errorf("%s is the encoded flag", flag)
		}
	}
	for _, flag := range []string{"-c", "-co", "-Command", "-f", "-File", "-Encoding", "-x"} {
		if isPSValueOption(flag) {
			t.Errorf("%s takes no value of the shell", flag)
		}
	}
}
