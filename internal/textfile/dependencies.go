package textfile

import (
	"path"
	"strings"

	"github.com/gitua-dev/purrmit/internal/model"
)

// Bounds of the code read in the folders of dependencies of one bundle (DependencyCode). They
// are apart from those of the extension's own files, so a big folder of dependencies takes
// nothing from the reading of the extension. Code past them is not looked at; the folder is
// recorded as not read either way.
const (
	MaxDependencyFiles = 3000
	MaxDependencyBytes = 8 << 20
)

// proseExtensions mark a file of a dependency that is no code: documentation, data and type
// declarations. Any other name counts as code: a runtime loads a file by any name it is given.
var proseExtensions = map[string]bool{
	".md": true, ".markdown": true, ".mdx": true, ".rst": true, ".json": true, ".map": true,
	".html": true, ".css": true, ".yml": true, ".yaml": true, ".toml": true,
}

// DependencyCode reports a file in a folder of dependencies that is read to look for hidden
// commands: an extension can ship such a folder of its own making, with code no package
// registry has.
func DependencyCode(name string, size int64) bool {
	base := strings.ToLower(path.Base(name))
	switch {
	case size <= 0 || size > MaxScriptBytes, proseExtensions[path.Ext(base)], Package(base):
		return false
	case strings.HasSuffix(base, ".d.ts"), strings.HasSuffix(base, ".d.mts"), strings.HasSuffix(base, ".d.cts"):
		return false
	}
	return true
}

// DependencySearched is how far a file in a folder of dependencies is searched when the bounds of
// the bundle allow it: whole for code that is read, cut for code over the size limit of one
// script, in part for a package that is not opened, and not at all for a file that is no code.
// A folder in which every file is no code is so told apart from one that was searched
// (NoCodeSeen).
func DependencySearched(name string, size int64) model.Searched {
	base := strings.ToLower(path.Base(name))
	switch {
	case size <= 0 && FinderIcon(path.Base(name)):
		return model.SearchedNone
	case size <= 0 && DependencyCode(name, 1), DependencyCode(name, size):
		return model.SearchedWhole
	case Package(base):
		return model.SearchedPart
	case DependencyCode(name, 1):
		return model.SearchedCut
	}
	return model.SearchedNone
}

// FolderSearched is how far a folder of dependencies was searched, searched being the highest
// of its files (DependencySearched). A folder of compiled files, and one whose files were not all
// listed (listed false), says nothing of having no code: it counts as searched.
func FolderSearched(dir string, searched model.Searched, listed bool) model.Searched {
	if !listed || CompiledDir(dir) {
		return max(searched, model.SearchedWhole)
	}
	return searched
}

// NoCodeSeen reports a folder of libraries whose files were listed to the end with no code among
// them: nothing of it was searched because there was nothing to search, and it holds no program.
func NoCodeSeen(u model.UnreadEntry) bool {
	// A part or a program a manifest names that was never reached carries no search either.
	return u.Reason == model.UnreadSkippedFolder && u.Searched == model.SearchedNone && DependencyDir(u.Path) &&
		!CompiledDir(u.Path) && !u.More && !u.Program && !u.Entry && !u.Part && !u.Parts
}

// FinderIcon reports the name of the file macOS keeps the icon of a folder in: "Icon" and a
// carriage return, exactly. It is usually empty, and the control character in it hides nothing.
func FinderIcon(name string) bool { return name == "Icon\r" }

// DependencyDir reports the path of an unread entry (a folder ends in "/") that is a folder of
// dependencies or compiled files, not version control.
func DependencyDir(p string) bool {
	dir, ok := strings.CutSuffix(p, "/")
	base := path.Base(dir)
	return ok && SkippedDir(base) && !MetadataDir(base)
}

// CompiledDir reports a folder of dependencies (DependencyDir) that holds what an interpreter
// compiled, not libraries.
func CompiledDir(p string) bool { return path.Base(strings.TrimSuffix(p, "/")) == "__pycache__" }

// DependencyText is what is looked at of the bytes of such a file: its text, or its byte view
// when it is not text.
func DependencyText(data []byte) []byte {
	r := Read(data, false)
	if r.Read {
		return r.Text
	}
	return r.View
}
