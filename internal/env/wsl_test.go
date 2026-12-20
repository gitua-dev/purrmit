package env_test

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/gitua-dev/purrmit/internal/env/envtest"
)

func TestIsWSL(t *testing.T) {
	t.Run("a plain Linux machine is not WSL", func(t *testing.T) {
		e := envtest.Home(t, "empty")
		if e.IsWSL() {
			t.Error("no marker, yet IsWSL is true")
		}
		if views := e.WindowsViews(); views != nil {
			t.Errorf("views outside WSL: %v", views)
		}
	})
	t.Run("the distro variable", func(t *testing.T) {
		e := envtest.Home(t, "empty", envtest.Var("WSL_DISTRO_NAME", "Ubuntu"))
		if !e.IsWSL() {
			t.Error("WSL_DISTRO_NAME is set, yet IsWSL is false")
		}
	})
	t.Run("proc version naming Microsoft", func(t *testing.T) {
		e := envtest.Home(t, "empty")
		envtest.Sysroot(t, e, "wsl")
		if !e.IsWSL() {
			t.Error("/proc/version names Microsoft, yet IsWSL is false")
		}
	})
	t.Run("proc version of a normal kernel", func(t *testing.T) {
		e := envtest.Home(t, "empty")
		proc := filepath.Join(e.SysRoot, "proc")
		if err := os.MkdirAll(proc, 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(proc, "version"), []byte("Linux version 6.8.0-generic (buildd@lcy02) #1 SMP\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		if e.IsWSL() {
			t.Error("a normal kernel string counted as WSL")
		}
	})
	t.Run("only a Linux environment can be WSL", func(t *testing.T) {
		for _, goos := range []string{"windows", "darwin"} {
			e := envtest.Home(t, "empty", envtest.OS(goos), envtest.Var("WSL_DISTRO_NAME", "Ubuntu"))
			if e.IsWSL() {
				t.Errorf("%s counted as WSL", goos)
			}
		}
	})
}

func TestWindowsViews(t *testing.T) {
	e := envtest.Home(t, "empty", envtest.Var("CLAUDE_CONFIG_DIR", "{home}/elsewhere"))
	envtest.Sysroot(t, e, "wsl")
	views := e.WindowsViews()
	if len(views) != 1 {
		t.Fatalf("views = %d, want 1 (Public and Default are skipped)", len(views))
	}
	v := views[0]
	wantHome := filepath.Join(e.SysRoot, "mnt", "c", "Users", "oleh-fixture")
	if v.OS != "windows" || v.Home != wantHome || !v.IsWindowsView() {
		t.Errorf("view: os %q, home %q, is view %v", v.OS, v.Home, v.IsWindowsView())
	}
	if v.Cwd != "" {
		t.Errorf("a Windows view has no working directory, got %q", v.Cwd)
	}
	if v.Getenv("CLAUDE_CONFIG_DIR") != "" {
		t.Error("a relocation variable of the Linux side leaked into the Windows view")
	}
	if _, ok := v.Expand("{cwd}/.cursor/mcp.json"); ok {
		t.Error("{cwd} must not resolve in a Windows view")
	}
	if p, _ := v.Expand("{appdata}/devin"); p != filepath.Join(wantHome, "AppData", "Roaming", "devin") {
		t.Errorf("{appdata} in the view = %q", p)
	}
	if v.IsWSL() || len(v.WindowsViews()) != 0 {
		t.Error("a view must not start another scan")
	}
	if e.IsWindowsView() {
		t.Error("the Linux side is not a Windows view")
	}
}

func TestUserNames(t *testing.T) {
	e := envtest.HomeNamed(t, "empty", "linus")
	if got := e.UserNames(); len(got) != 1 || got[0] != "linus" {
		t.Errorf("names = %v", got)
	}
	envtest.Sysroot(t, e, "wsl")
	got := e.UserNames()
	if len(got) != 2 || got[0] != "linus" || got[1] != "oleh-fixture" {
		t.Errorf("names inside WSL = %v", got)
	}
}

func TestArch(t *testing.T) {
	if got := envtest.Home(t, "empty").Arch(); got != runtime.GOARCH {
		t.Errorf("arch = %q", got)
	}
}
