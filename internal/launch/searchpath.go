package launch

import (
	"path"
	"regexp"
	"strings"
)

// tempMarkers are path fragments of temporary and download folders (lower-case, forward slashes).
var tempMarkers = []string{
	"/tmp/", "/var/tmp/", "/dev/shm/", "/private/tmp/", "/private/var/folders/", "/var/folders/",
	"/appdata/local/temp/", "/temp/", "/downloads/", "%temp%", "%tmp%", "$tmpdir", "${tmpdir}",
	"$env:temp/", "$env:tmp/", "${env:temp}/", "${env:tmp}/",
}

// TempPath reports whether a program path sits in a temporary or a download folder.
func TempPath(p string) bool {
	low := strings.ToLower(strings.ReplaceAll(p, `\`, "/"))
	if !strings.ContainsAny(low, "/%$") {
		return false
	}
	padded := low
	if !strings.HasPrefix(padded, "/") {
		padded = "/" + padded
	}
	for _, m := range tempMarkers {
		if strings.Contains(padded, m) || strings.HasPrefix(padded, strings.TrimSuffix(m, "/")+"/") {
			return true
		}
	}
	return false
}

var pathExpansion = regexp.MustCompile("\\$|`|%[^%]+%")

// literalSearchPath recognizes absolute search directories on the target
// platform, independently of the OS running the check. Empty entries search
// the current directory. A drive letter's colon is part of the path.
func literalSearchPath(value string) bool {
	if pathExpansion.MatchString(value) {
		return false
	}
	value = strings.ReplaceAll(value, `\`, "/")
	separator := ":"
	if strings.Contains(value, ";") || driveRoot(value) {
		separator = ";"
	}
	for entry := range strings.SplitSeq(value, separator) {
		if driveRoot(entry) {
			entry = entry[2:]
		}
		if !path.IsAbs(entry) || strings.Contains(entry, ":") || TempPath(path.Clean(entry)+"/") {
			return false
		}
	}
	return true
}

func driveRoot(s string) bool {
	return len(s) >= 3 && driveLetter(s[0]) && s[1:3] == ":/"
}
