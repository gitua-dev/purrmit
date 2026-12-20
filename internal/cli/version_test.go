package cli

import "testing"

func TestResolveVersion(t *testing.T) {
	for _, tc := range []struct{ stamped, module, want string }{
		{"0.1.0", "v0.1.0", "0.1.0"}, // the release build: the stamp wins
		{"0.1.0-rc.1+8f0736a", "(devel)", "0.1.0-rc.1+8f0736a"},
		{"dev", "v0.1.0", "0.1.0"}, // go install …@v0.1.0
		{"dev", "v0.0.0-20261208120000-abcdef123456", "0.0.0-20261208120000-abcdef123456"},
		{"dev", "(devel)", "dev"}, // go build in a checkout without VCS stamping
		{"dev", "", "dev"},
	} {
		if got := resolveVersion(tc.stamped, tc.module); got != tc.want {
			t.Errorf("resolveVersion(%q, %q) = %q, want %q", tc.stamped, tc.module, got, tc.want)
		}
	}
}
