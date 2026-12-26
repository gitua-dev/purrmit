//go:build !windows

package env

// TerminalConsole is asked on Windows only: the consoles of other systems are all terminals.
func TerminalConsole() bool { return false }
