package actions

import (
	"testing"

	"github.com/gitua-dev/purrmit/internal/env"
)

// A home-relative path such as "~/Notes" expands using the home's separator for installs
// and narrowing.
func TestExpandFolderUsesTheHomesSeparator(t *testing.T) {
	for _, tc := range []struct{ goos, home, typed, want string }{
		{"windows", `C:\Temp\pm5\home`, "~/Notes", `C:\Temp\pm5\home\Notes`},
		{"windows", `C:\Temp\pm5\home`, "~/My Notes/sub", `C:\Temp\pm5\home\My Notes\sub`},
		{"windows", `C:\Temp\pm5\home`, `~\Notes`, `C:\Temp\pm5\home\Notes`},
		{"windows", `C:\Temp\pm5\home`, "~", `C:\Temp\pm5\home`},
		{"windows", "/home/u", "~/Notes", "/home/u/Notes"},
		{"linux", "/home/u", "~/Notes", "/home/u/Notes"},
		{"windows", `C:\Temp\pm5\home`, `D:/data`, `D:/data`},
	} {
		e := &env.Env{OS: tc.goos, Home: tc.home}
		if got := expandFolder(e, tc.typed); got != tc.want {
			t.Errorf("%s %q: %q, want %q", tc.goos, tc.typed, got, tc.want)
		}
	}
}
