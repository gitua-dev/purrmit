package launch

import (
	"testing"

	"github.com/gitua-dev/purrmit/internal/model"
)

// An interpreter asked for its version starts nothing; without a script it reads its standard input.
func TestInterpreterVersion(t *testing.T) {
	for _, tc := range []struct {
		line string
		args []string
		read bool
	}{
		{"node --version", []string{"--version"}, true},
		{"python3 --version", []string{"--version"}, true},
		{"node", nil, false},
		{"node -", []string{"-"}, false},
	} {
		if got := Understood(tc.line); got != tc.read {
			t.Errorf("Understood(%q) = %v", tc.line, got)
		}
		program := "node"
		if tc.line[0] == 'p' {
			program = "python3"
		}
		if got := !Parse(&model.Launch{Command: program, Args: tc.args}).Unread; got != tc.read {
			t.Errorf("Parse(%q) read = %v", tc.line, got)
		}
	}
}
