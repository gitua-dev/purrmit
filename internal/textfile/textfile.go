// Package textfile holds the rules that decide which files of an extension are read, for a
// folder on this computer (internal/inventory) and for a downloaded archive (internal/fetch)
// alike: which folders are not read, what counts as a text file and how its text is decoded,
// what a shell would run of the bytes of a file (its byte view), which unread entry is a
// program or inert, what git keeps in a folder of version control, and which files a text of
// the extension runs.
package textfile

import (
	"bytes"
	"io/fs"
	"path"
	"strings"
)

const (
	// MaxBundleBytes bounds the regular-file bytes of a link check.
	MaxBundleBytes = 50 << 20
	// MaxBundleEntries bounds the number of entries of a link check.
	MaxBundleEntries = 5000
	// MaxImageBytes bounds an image over the per-file reading limit that is still read whole to
	// parse it (Inert), and MaxImageTotal all of them in one bundle: photos and screenshots are
	// often bigger than a text. A bigger one is a file read only in part.
	MaxImageBytes = 16 << 20
	MaxImageTotal = 64 << 20
	// MaxScriptBytes bounds one text read whole (a folder on this computer or an archive), a
	// script and any other text alike: a table of data next to the code that reads it is often
	// over a megabyte, as a bundled script is.
	MaxScriptBytes = 4 << 20
	// MaxOtherBytes bounds what is looked at of a file that is neither a script by its name nor
	// text (LongText).
	MaxOtherBytes = 1 << 20
)

// skippedDirs are not read as files of the extension: dependencies and version-control data are
// not the extension's own text. "dist" and "build" are read: the compiled folder is the code that
// runs; the limits on the number and the size of files are the guard against a big one.
var skippedDirs = map[string]bool{".git": true, "node_modules": true, ".venv": true, "venv": true, "__pycache__": true}

// SkippedDir reports a folder name that is not read as files of the extension.
func SkippedDir(name string) bool { return skippedDirs[name] }

// metadataDirs are the skipped folders of version control. In a folder on this computer such a
// folder is read by git's layout (GitFile): its text files for the command rules, its data by
// the parse of its layout (GitDataValid), and anything else as a file not read. In a downloaded archive it is never legitimate
// (git and the registries do not pack it) and counts as any folder not read. The other skipped
// folders hold code that may run (dependencies, an interpreter's compiled files): skipping one
// leaves the reading incomplete.
var metadataDirs = map[string]bool{".git": true}

// MetadataDir reports a folder of version control.
func MetadataDir(name string) bool { return metadataDirs[name] }

// InSkippedDir reports a path (forward slashes) that lies inside a folder that is never read.
func InSkippedDir(rel string) bool {
	_, ok := SkippedFolder(rel)
	return ok
}

// SkippedFolder returns the outermost folder of a path (forward slashes) that is never read,
// as a path from the same root ("a/node_modules" for "a/node_modules/x/y.js").
func SkippedFolder(rel string) (string, bool) {
	parts := strings.Split(rel, "/")
	for i, p := range parts[:len(parts)-1] {
		if skippedDirs[p] {
			return strings.Join(parts[:i+1], "/"), true
		}
	}
	return "", false
}

// programExtensions mark an entry as a program or a script by its name alone: scripts and
// source a runtime starts directly, and compiled programs and libraries.
var programExtensions = map[string]bool{
	".sh": true, ".bash": true, ".zsh": true, ".fish": true, ".ps1": true, ".psm1": true, ".bat": true, ".cmd": true,
	".py": true, ".js": true, ".mjs": true, ".cjs": true, ".ts": true, ".rb": true, ".pl": true,
	".php": true, ".lua": true, ".swift": true, ".go": true, ".rs": true, ".java": true,
	".exe": true, ".dll": true, ".so": true, ".dylib": true, ".bin": true, ".jar": true,
	// Compiled scripts and modules a runtime loads, and the scripts that Windows starts by their name.
	".pyc": true, ".pyo": true, ".pyz": true, ".pyw": true, ".wasm": true, ".node": true, ".phar": true,
	".class": true, ".vbs": true, ".vbe": true, ".wsf": true, ".jse": true, ".hta": true, ".com": true,
	".scr": true, ".cpl": true, ".msc": true, ".lnk": true,
}

// packageExtensions mark a file as a package purrmit does not open: an archive, or something an
// app or a package manager installs (a Claude Desktop extension, a wheel, an editor extension,
// an installer). What is inside is unknown, and it can bring a program.
var packageExtensions = map[string]bool{
	".mcpb": true, ".dxt": true, ".zip": true, ".tar": true, ".tgz": true, ".tbz2": true, ".txz": true,
	".7z": true, ".rar": true, ".whl": true, ".egg": true, ".vsix": true,
	".nupkg": true, ".gem": true, ".crx": true, ".xpi": true, ".war": true, ".apk": true,
	".msi": true, ".dmg": true, ".pkg": true, ".deb": true, ".rpm": true, ".appimage": true,
}

// compressedExtensions mark a file compressed as one stream ("data.json.gz"): data purrmit does
// not read and no package, unless the name before the extension is that of an archive
// ("release.tar.gz").
var compressedExtensions = map[string]bool{".gz": true, ".bz2": true, ".xz": true, ".zst": true}

// Package reports a file (forward slashes; not a folder) that is a package purrmit does not open,
// by the extension of its name. Every package is also a Program.
func Package(name string) bool {
	if strings.HasSuffix(name, "/") {
		return false
	}
	base := strings.ToLower(path.Base(name))
	ext := path.Ext(base)
	if compressedExtensions[ext] {
		return packageExtensions[path.Ext(strings.TrimSuffix(base, ext))]
	}
	return packageExtensions[ext]
}

// programMagic are the first bytes of executable files: ELF, Windows PE, Mach-O (both byte
// orders, 32 and 64 bits, and universal).
var programMagic = [][]byte{
	[]byte("\x7fELF"), []byte("MZ"),
	{0xFE, 0xED, 0xFA, 0xCE}, {0xFE, 0xED, 0xFA, 0xCF}, {0xCE, 0xFA, 0xED, 0xFE}, {0xCF, 0xFA, 0xED, 0xFE},
	{0xCA, 0xFE, 0xBA, 0xBE},
}

// Program reports an entry that is a program or a script: by the extension of its name, by the
// executable bit of a name without an extension, or by its first bytes ("#!" or the header of
// an executable) when they are known. head may be nil. It is the one rule for a file that was
// read and for one that was not, in a folder on this computer and in an archive alike.
func Program(name string, mode fs.FileMode, head []byte) bool {
	base := path.Base(name)
	ext := strings.ToLower(path.Ext(base))
	switch {
	case programExtensions[ext], Package(name):
		return true
	case (ext == "" || ext == base) && mode&0o111 != 0:
		return true
	case bytes.HasPrefix(head, []byte("#!")):
		return true
	}
	for _, m := range programMagic {
		if bytes.HasPrefix(head, m) {
			return true
		}
	}
	return false
}
