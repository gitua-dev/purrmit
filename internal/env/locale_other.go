//go:build !windows

package env

// systemLocale has no source besides the environment variables outside Windows.
func systemLocale() string { return "" }
