package launch

import (
	"testing"

	"github.com/gitua-dev/purrmit/internal/model"
)

// An option with its value as the next word is not read as the package; a config file of
// its own is another source: what steers the source or the runtime.
func TestParseValueOptionsAndSteering(t *testing.T) {
	for _, tc := range []struct {
		l       model.Launch
		pkg     string
		other   bool
		steered bool
	}{
		{model.Launch{Command: "npx", Args: []string{"--userconfig", "/x/.npmrc", "-y", "pkg@1.0.0"}}, "pkg", true, true},
		{model.Launch{Command: "npx", Args: []string{"--cache", "/tmp/c", "-y", "pkg@1.0.0"}}, "pkg", false, true},
		{model.Launch{Command: "npx", Args: []string{"-y", "pkg@1.0.0", "--registry", "x"}}, "pkg", false, false},
		{model.Launch{Command: "uvx", Args: []string{"--with-requirements", "r.txt", "tool==1.0.0"}}, "tool", false, true},
		{model.Launch{Command: "uvx", Args: []string{"--python", "3.12", "tool==1.0.0"}}, "tool", false, true},
		{model.Launch{Command: "uvx", Args: []string{"tool==1.0.0", "--with", "x"}}, "tool", false, false},
		{model.Launch{Command: "npx", Args: []string{"-y", "pkg@1.0.0"}, Env: []model.EnvVar{{Name: "Path"}}}, "pkg", false, true},
		{model.Launch{Command: "npx", Args: []string{"-y", "pkg@1.0.0"}, Env: []model.EnvVar{{Name: "API_KEY"}}}, "pkg", false, false},
		{model.Launch{Command: "cmd", Args: []string{"/c", "npx", "--userconfig", "c", "-y", "pkg@1.0.0"}}, "pkg", true, true},
	} {
		info := Parse(&tc.l)
		if info.Package != tc.pkg || info.OtherSource != tc.other || Steered(&tc.l) != tc.steered {
			t.Errorf("%v: package %q other %v steered %v", tc.l, info.Package, info.OtherSource, Steered(&tc.l))
		}
	}
}

// What cmd.exe passes through as it is.
func TestCmdVerbatim(t *testing.T) {
	for arg, want := range map[string]bool{
		`C:\Users\Олена\My Notes`: true, `C:\R&D`: false, `100%`: false, `a^b`: false, `x|y`: false,
		`a<b`: false, `Hi!`: false, `say "x"`: false, `(old)`: false, "a\nb": false, "a\tb": false,
	} {
		if CmdVerbatim(arg) != want {
			t.Errorf("%q: %v", arg, !want)
		}
	}
}
