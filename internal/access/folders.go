package access

import (
	"path"
	"strings"
)

// FolderClass says how much of the computer a folder covers.
type FolderClass uint8

// Folder classes, from narrow to wide.
const (
	// FolderSpecific: one ordinary folder.
	FolderSpecific FolderClass = iota
	// FolderSensitive: a place where keys and settings live (~/.ssh, ~/.aws, /etc).
	FolderSensitive
	// FolderHome: the whole home folder.
	FolderHome
	// FolderRoot: a whole disk, or a folder that holds every user's home.
	FolderRoot
)

// sensitiveInHome are folders under the home that hold keys, tokens or app settings.
var sensitiveInHome = []string{
	".ssh", ".aws", ".gnupg", ".kube", ".docker", ".config", ".azure", ".local/share/keyrings",
	".claude", ".codex", ".gemini", ".cursor", ".netrc", ".npmrc", ".pypirc", ".git-credentials",
	"library", "appdata", ".password-store", ".mozilla", ".thunderbird",
}

// systemWide are locations outside any home that cover the system or every user.
var systemWide = []string{
	"/etc", "/var", "/root", "/usr", "/bin", "/sbin", "/boot", "/sys", "/proc", "/dev", "/opt",
	"/users", "/home", "/library", "/system", "/private", "/mnt", "/volumes",
	"/windows", "/program files", "/program files (x86)", "/programdata",
}

// NormalizeFolder turns a folder as written in a config into a comparable form: forward
// slashes, no drive letter case differences, "~" for the home. home may be empty.
func NormalizeFolder(folder, home string) string {
	f := strings.TrimSpace(folder)
	f = strings.Trim(f, `"'`)
	f = strings.ReplaceAll(f, `\`, "/")
	h := strings.TrimSuffix(strings.ReplaceAll(home, `\`, "/"), "/")
	for _, v := range []string{"${HOME}", "$HOME", "%USERPROFILE%", "%HOMEPATH%", "${env:HOME}", "${userHome}"} {
		if len(f) >= len(v) && strings.EqualFold(f[:len(v)], v) {
			f = "~" + f[len(v):]
		}
	}
	if h != "" && len(f) >= len(h) && strings.EqualFold(f[:len(h)], h) && (len(f) == len(h) || f[len(h)] == '/') {
		f = "~" + f[len(h):]
	}
	if strings.HasPrefix(f, "~") {
		rest := path.Clean("/" + strings.TrimPrefix(f, "~"))
		if rest == "/" {
			return "~"
		}
		return "~" + rest
	}
	// Drive letter: keep it, clean the rest.
	if len(f) >= 2 && f[1] == ':' {
		return strings.ToUpper(f[:1]) + ":" + path.Clean("/"+f[2:])
	}
	if strings.HasPrefix(f, "/") {
		return path.Clean(f)
	}
	return f
}

// ClassifyFolder says how wide a folder (already normalized) is.
func ClassifyFolder(norm string) FolderClass {
	low := strings.ToLower(norm)
	switch {
	case low == "~":
		return FolderHome
	case strings.HasPrefix(low, "~/"):
		rel := low[2:]
		for _, s := range sensitiveInHome {
			if rel == s || strings.HasPrefix(rel, s+"/") {
				return FolderSensitive
			}
		}
		return FolderSpecific
	}
	// Strip a drive letter: "C:/Users" is judged as "/users".
	if len(low) >= 2 && low[1] == ':' {
		low = low[2:]
	}
	if low == "/" || low == "" {
		return FolderRoot
	}
	if !strings.HasPrefix(low, "/") {
		// A relative path or an unresolved variable: one folder, wherever it is.
		return FolderSpecific
	}
	for _, s := range systemWide {
		if low == s {
			return FolderRoot
		}
		if strings.HasPrefix(low, s+"/") {
			// /home/<user> and /Users/<user> are someone's whole home.
			if (s == "/home" || s == "/users") && strings.Count(low, "/") == 2 {
				return FolderHome
			}
			if s == "/home" || s == "/users" || s == "/mnt" || s == "/volumes" || s == "/opt" {
				return FolderSpecific
			}
			return FolderSensitive
		}
	}
	return FolderSpecific
}
