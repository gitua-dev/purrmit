package textfile

import "testing"

func TestDependencyCode(t *testing.T) {
	for name, want := range map[string]bool{
		"node_modules/a/index.js": true, "node_modules/a/lib/x.CJS": true, "venv/lib/a.py": true,
		// A runtime loads a file by any name it is given.
		"node_modules/a/grammar.dat": true, "node_modules/a/cli": true, "node_modules/a/notes.txt": true,
		"node_modules/a/README.md": false, "node_modules/a/package.json": false, "node_modules/a/index.js.map": false,
		"node_modules/a/index.d.ts": false, "node_modules/a/x.zip": false,
	} {
		if got := DependencyCode(name, 10); got != want {
			t.Errorf("DependencyCode(%q) = %v, want %v", name, got, want)
		}
	}
	if DependencyCode("a.js", 0) || DependencyCode("a.js", MaxScriptBytes+1) {
		t.Error("an empty file or one over the size limit is read")
	}
}
