package env

import "testing"

func TestRedact(t *testing.T) {
	const a, b = "0f8e4c2a-1b3d-4e5f-8a9b-0c1d2e3f4a5b", "9a8b7c6d-5e4f-4a3b-9c2d-1e0f9a8b7c6d"
	cases := map[string]string{
		"~/.claude/skills/synced/" + a + "_" + b + "/pdf/SKILL.md": "~/.claude/skills/synced/<id>/pdf/SKILL.md",
		`C:\Users\x\.claude\plugins\synced\` + a + `_` + b:         `C:\Users\x\.claude\plugins\synced\<id>`,
		"~/" + a + "/" + b + "/x":                                  "~/<id>/<id>/x",
		"bash \"~/x/" + a + "\" --go":                              "bash \"~/x/<id>\" --go",
		// Not a whole segment: left alone.
		"~/v" + a + "/x":       "~/v" + a + "/x",
		"~/" + a + "-old/x":    "~/" + a + "-old/x",
		"no path at all":       "no path at all",
		"~/.claude/skills/pdf": "~/.claude/skills/pdf",
	}
	for in, want := range cases {
		if got := Redact(in); got != want {
			t.Errorf("Redact(%q) = %q, want %q", in, got, want)
		}
	}
}
