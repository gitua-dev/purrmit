//go:build windows

package env

import (
	"syscall"
	"unsafe"
)

// TerminalConsole reports that the console of this process is drawn by a terminal program such as
// Windows Terminal and not by the old console window. A program started by a double click gets no
// variable that says so (WT_SESSION is set only for the shells a terminal starts itself), but the
// window that stands in for its console is of a class of its own.
func TerminalConsole() bool {
	window, _, _ := kernel32.NewProc("GetConsoleWindow").Call()
	if window == 0 {
		return false
	}
	const maxClassName = 256
	buf := make([]uint16, maxClassName+1)
	n, _, _ := syscall.NewLazyDLL("user32.dll").NewProc("GetClassNameW").Call(window, uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)))
	return n != 0 && syscall.UTF16ToString(buf) == "PseudoConsoleWindow"
}
