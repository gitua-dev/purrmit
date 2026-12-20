package cli

import (
	"os"

	"github.com/charmbracelet/x/term"
)

// TerminalWidth is the width of the terminal f is, in columns; 0 when it cannot be read. It lives
// here, not in internal/env: the terminal library links the net package on Windows, and
// internal/env must stay free of anything that can open a connection.
func TerminalWidth(f *os.File) int {
	if w, _, err := term.GetSize(f.Fd()); err == nil {
		return w
	}
	return 0
}
