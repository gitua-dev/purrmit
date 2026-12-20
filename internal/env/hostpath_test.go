package env_test

import (
	"errors"
	"io/fs"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/gitua-dev/purrmit/internal/env/envtest"
)

func TestHostPath(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("on Windows a drive path is already a path of this system")
	}
	linux := envtest.Home(t, "empty")
	envtest.Sysroot(t, linux, "wsl")
	views := linux.WindowsViews()
	if len(views) != 1 {
		t.Fatalf("views = %d", len(views))
	}
	view := views[0]
	c := filepath.Join(linux.SysRoot, "mnt", "c")
	for in, want := range map[string]string{
		`C:\Users\oleh\proj`:          filepath.Join(c, "Users", "oleh", "proj"),
		`c:/Program Files/App/x.json`: filepath.Join(c, "Program Files", "App", "x.json"),
		`D:\data\..\work`:             filepath.Join(linux.SysRoot, "mnt", "d", "work"),
		"/mnt/c/Users/oleh":           "/mnt/c/Users/oleh",
		`relative\path`:               `relative\path`,
		"C:":                          "C:",
		"":                            "",
	} {
		if got := view.HostPath(in); got != want {
			t.Errorf("view.HostPath(%q) = %q, want %q", in, got, want)
		}
	}
	// A Linux Env has no drives: the text is left alone.
	if got := linux.HostPath(`C:\Users\oleh`); got != `C:\Users\oleh` {
		t.Errorf("linux.HostPath changed a path: %q", got)
	}
	// A path template with a literal drive resolves to the mounted drive.
	if p, ok := view.Expand("{env:ProgramFiles}/App/x.json || C:/Program Files/App/x.json"); !ok || p != filepath.Join(c, "Program Files", "App", "x.json") {
		t.Errorf("template with a drive = %q, %v", p, ok)
	}
}

// A view has no working folder, so a relative path names nothing there: it must not be read from
// the folder the process runs in.
func TestRelativePathWithoutWorkingFolder(t *testing.T) {
	linux := envtest.Home(t, "empty")
	envtest.Sysroot(t, linux, "wsl")
	view := linux.WindowsViews()[0]
	if _, err := view.ReadFile("go.mod"); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("ReadFile of a relative path in a view: %v, want not-exist", err)
	}
	if view.Exists("go.mod") || view.Exists(".") {
		t.Error("a relative path exists in a view")
	}
}
