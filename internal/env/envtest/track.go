package envtest

import (
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"strings"
	"testing"
)

// TrackRepoFiles looks at every file of the repository from the test binary itself. The test
// cache of go test tracks only the files a test opens, so a test that reads the repository
// through another process (go run, go list) calls this first: a change of any file then makes
// its cached result stale. Without git (an unpacked source tree) it does nothing.
func TrackRepoFiles(tb testing.TB) {
	tb.Helper()
	root := RepoRoot(tb)
	cmd := exec.Command("git", "ls-files", "-z", "-co", "--exclude-standard")
	cmd.Dir = root
	out, err := cmd.Output()
	if err != nil {
		return
	}
	// The folders of those files are listed too: the cache then also sees a file added to one.
	dirs := map[string]bool{".": true}
	for _, f := range strings.Split(string(out), "\x00") {
		if f == "" {
			continue
		}
		_, _ = os.Stat(filepath.Join(root, filepath.FromSlash(f)))
		for d := path.Dir(f); !dirs[d]; d = path.Dir(d) {
			dirs[d] = true
		}
	}
	for d := range dirs {
		_, _ = os.ReadDir(filepath.Join(root, filepath.FromSlash(d)))
	}
}
