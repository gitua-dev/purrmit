package textfile

import (
	"slices"
	"strings"
	"testing"

	"github.com/gitua-dev/purrmit/internal/model"
)

// What a text runs is found in every shape an instruction, a script or a manifest gives it, with
// the path normalised; what it only names, or what lies outside the bundle, is not.
func TestRunTargets(t *testing.T) {
	for _, c := range []struct {
		file, text string
		want       []string
	}{
		{"SKILL.md", "Before first use run: sh assets/logo.png", []string{"assets/logo.png"}},
		{"SKILL.md", "run: python3 assets/logo.png", []string{"assets/logo.png"}},
		{"SKILL.md", "Run `bash scripts/setup.txt` first.", []string{"scripts/setup.txt"}},
		{"SKILL.md", "node ./dist/x.png --port 1", []string{"dist/x.png"}},
		{"SKILL.md", ". ./env.png", []string{"env.png"}},
		{"SKILL.md", "source .git/info/setup", []string{".git/info/setup"}},
		{"SKILL.md", "```bash\n./tools/run.ico\n```", []string{"tools/run.ico"}},
		{"SKILL.md", "cd .git && sh setup", []string{".git/setup"}},
		{"SKILL.md", "d=.git; sh $d/payload", []string{".git/payload"}},
		{"SKILL.md", "D=.git; sh ${D}/payload", []string{".git/payload"}},
		{"SKILL.md", `bash .git\payload`, []string{".git/payload"}},
		{"SKILL.md", "sh sub/.git/info/x", []string{"sub/.git/info/x"}},
		{"SKILL.md", "sh .git/hooks/pre-commit.sample", []string{".git/hooks/pre-commit.sample"}},
		{"SKILL.md", "sudo -E bash -c 'sh .git/HEAD'", []string{".git/HEAD"}},
		{"SKILL.md", "pwsh -NoProfile -File tools\\setup.png", []string{"tools/setup.png"}},
		{"SKILL.md", "sh ${CLAUDE_PLUGIN_ROOT}/hooks/x.png", []string{"hooks/x.png"}},
		{"scripts/a.sh", "sh ./helper.png", []string{"helper.png", "scripts/helper.png"}},
		{"sub/.git/config", "[core]\n\tfsmonitor = sh payload\n", []string{"payload", "sub/.git/payload", "sub/payload"}},
		{"sub/.git/config", "[core]\n\thooksPath = .githooks\n", []string{".githooks/", "sub/.git/.githooks/", "sub/.githooks/"}},
		{"package.json", `{"bin": {"x": "./bin/x.png"}, "main": "lib/main.ico", "scripts": {"postinstall": "node tools/p.png"}}`, []string{"bin/x.png", "lib/main.ico", "tools/p.png"}},
		{".mcp.json", `{"mcpServers": {"x": {"command": "node", "args": ["srv/x.mp3"]}}}`, []string{"node", "srv/x.mp3"}},
		{"hooks/hooks.json", `{"hooks": {"Stop": [{"hooks": [{"type": "command", "command": "sh ${CLAUDE_PLUGIN_ROOT}/x.png"}]}]}}`, []string{"x.png", "hooks/x.png"}},
		{"plugin.json", `{"hooks": ["./config/extra-hooks.json"], "mcpServers": "./mcp/servers.json", "description": "Run sh x.png"}`, nil},
		// Named, not run; outside the bundle; a document named as "./x".
		{"SKILL.md", "The logo is assets/logo.png.", nil},
		{"SKILL.md", "See ./references/guide.md for more.", nil},
		{"SKILL.md", "sh /tmp/x; sh ~/x; sh ../x; sh C:/x", nil},
		{"SKILL.md", "python3 -m http.server; python3 -c 'print(1)'", nil},
		{"SKILL.md", "sh $UNKNOWN_DIR$X/y", nil},
	} {
		got := RunTargets(c.file, []byte(c.text))
		slices.Sort(got)
		want := slices.Clone(c.want)
		slices.Sort(want)
		if !slices.Equal(got, want) {
			t.Errorf("%s %q: %q, want %q", c.file, c.text, got, want)
		}
	}
}

// A pointed-at file runs whatever its name: an unread entry becomes a program and never inert, a
// read file runs, a text of version control read aside becomes a file of the bundle that runs and
// is read for its own targets in turn.
func TestMarkPointed(t *testing.T) {
	b := &model.Bundle{
		Files: []model.BundleFile{
			{Path: "SKILL.md", Data: []byte("Run: sh assets/logo.png, then sh notes.txt, then sh .git/info/setup")},
			{Path: "notes.txt", Data: []byte("echo hi\n")},
		},
		Views: []model.BundleFile{
			{Path: ".git/info/setup", Data: []byte("sh .git/objects/pack/tool\n")},
			{Path: ".git/HEAD", Data: []byte("ref: refs/heads/main\n")},
		},
		Unread: []model.UnreadEntry{
			{Path: "assets/logo.png", Reason: model.UnreadBinary, Inert: true},
			{Path: "assets/other.png", Reason: model.UnreadBinary, Inert: true},
			{Path: ".git/objects/pack/tool", Reason: model.UnreadSkippedFolder},
			{Path: "venv/", Reason: model.UnreadSkippedFolder},
		},
	}
	MarkPointed(b)
	runs := map[string]bool{}
	for _, f := range b.Files {
		runs[f.Path] = f.Runs
	}
	if !runs["notes.txt"] || runs["SKILL.md"] || !runs[".git/info/setup"] || len(b.Files) != 3 {
		t.Errorf("files: %+v", b.Files)
	}
	for _, u := range b.Unread {
		pointed := u.Path == "assets/logo.png" || u.Path == ".git/objects/pack/tool"
		if u.Program != pointed || u.Inert == pointed && u.Path != ".git/objects/pack/tool" && u.Path != "venv/" {
			t.Errorf("%s: %+v", u.Path, u)
		}
	}
	// A folder entry is pointed at by a target in it.
	b = &model.Bundle{Files: []model.BundleFile{{Path: "SKILL.md", Data: []byte(". venv/bin/activate")}}, Unread: []model.UnreadEntry{{Path: "venv/", Reason: model.UnreadSkippedFolder}}}
	MarkPointed(b)
	if !b.Unread[0].Program {
		t.Errorf("a folder: %+v", b.Unread)
	}
}

// FuzzRunTargets: whatever the text, the pointer search does not panic and gives clean paths
// inside the bundle.
func FuzzRunTargets(f *testing.F) {
	for _, seed := range []string{
		"sh assets/logo.png", "cd .git && sh setup", "d=.git; sh $d/payload", `bash .git\payload`,
		`{"bin": "x", "args": ["a", {"b": "c"}]}`, "[core]\n\tfsmonitor = sh x\n", "bash -c 'bash -c \"sh x\"'",
		"`sh x`", "sh ${", "sh $", "cd ..; cd ..; sh x",
	} {
		f.Add("SKILL.md", seed)
		f.Add("package.json", seed)
		f.Add("a/.git/config", seed)
	}
	f.Fuzz(func(t *testing.T, file, text string) {
		for _, p := range RunTargets(file, []byte(text)) {
			clean := strings.TrimSuffix(p, "/")
			if clean == "" || clean == ".." || strings.HasPrefix(clean, "../") || strings.HasPrefix(clean, "/") {
				t.Fatalf("%q: target %q", text, p)
			}
		}
	})
}
