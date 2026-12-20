//go:build windows

package env

import (
	"syscall"
	"unsafe"
)

// systemLocale asks Windows for the user's default locale name, e.g. "uk-UA".
// Windows does not set LANG, so the environment alone says nothing there.
func systemLocale() string {
	const localeNameMaxLength = 85
	proc := syscall.NewLazyDLL("kernel32.dll").NewProc("GetUserDefaultLocaleName")
	buf := make([]uint16, localeNameMaxLength)
	n, _, _ := proc.Call(uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)))
	if n == 0 {
		return ""
	}
	return syscall.UTF16ToString(buf)
}
