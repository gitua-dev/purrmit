package envtest

import (
	"bytes"
	"io/fs"
	"os"
	"path/filepath"
	"testing"
)

// homeToken stands for the sandbox home inside fixture files. Some configs name absolute paths
// (the project folders of ~/.claude.json, the install paths of a plugin); a fixture cannot know
// where the temporary home will be, so it writes {home}/... and Home fills it in.
const homeToken = "{home}"

// maxTokenFile bounds the files looked at; fixtures are small.
const maxTokenFile = 1 << 20

// expandHomeToken replaces {home} with the sandbox home (forward slashes) in every small file
// under it.
func expandHomeToken(tb testing.TB, home string) {
	tb.Helper()
	token := []byte(homeToken)
	value := []byte(filepath.ToSlash(home))
	err := filepath.WalkDir(home, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		info, err := d.Info()
		if err != nil || !info.Mode().IsRegular() || info.Size() > maxTokenFile {
			return err
		}
		data, err := os.ReadFile(path)
		if err != nil || !bytes.Contains(data, token) {
			return err
		}
		return os.WriteFile(path, bytes.ReplaceAll(data, token, value), 0o600)
	})
	if err != nil {
		tb.Fatalf("envtest: expanding %s in fixtures: %v", homeToken, err)
	}
}
