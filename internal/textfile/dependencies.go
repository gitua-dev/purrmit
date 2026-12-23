package textfile

import (
	"path"
	"strings"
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

// DependencyText is what is looked at of the bytes of such a file: its text, or its byte view
// when it is not text.
func DependencyText(data []byte) []byte {
	r := Read(data, false)
	if r.Read {
		return r.Text
	}
	return r.View
}
