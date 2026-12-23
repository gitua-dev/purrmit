package knowledge

import (
	"reflect"
	"strings"
	"testing"

	"github.com/gitua-dev/purrmit/internal/launch"
	"github.com/gitua-dev/purrmit/internal/model"
)

// TestSchema validates every reference file.
func TestSchema(t *testing.T) {
	seenID := map[string]bool{}
	seenMatch := map[string]string{}
	for _, e := range All() {
		if err := e.Validate(); err != nil {
			t.Errorf("%s: %v", e.ID, err)
		}
		if seenID[e.ID] {
			t.Errorf("duplicate id %q", e.ID)
		}
		seenID[e.ID] = true
		for kind, names := range map[string][]string{"npm": e.Match.Npm, "pypi": e.Match.PyPI, "docker": e.Match.Docker, "host": e.Match.Hosts} {
			for _, n := range names {
				key := kind + ":" + strings.ToLower(n)
				if other, dup := seenMatch[key]; dup {
					t.Errorf("%s and %s both match %s", other, e.ID, key)
				}
				seenMatch[key] = e.ID
			}
		}
		for _, text := range []string{e.Does.UK, e.Does.EN} {
			if !strings.HasSuffix(text, ".") || strings.Contains(strings.ToLower(text), "безпечн") || strings.Contains(strings.ToLower(text), "safe") {
				t.Errorf("%s: the description is one sentence ending with a full stop and never says \"safe\": %q", e.ID, text)
			}
		}
	}
	if len(All()) == 0 {
		t.Fatal("no reference entries")
	}
}

func TestLookup(t *testing.T) {
	local := func(command string, args ...string) *model.Extension {
		return &model.Extension{Kind: model.KindLocalServer, Launch: &model.Launch{Command: command, Args: args}}
	}
	tests := []struct {
		ext  *model.Extension
		want string
	}{
		{local("npx", "-y", "@modelcontextprotocol/server-filesystem@2025.1.1", "/x"), "filesystem"},
		{local("npx", "@ModelContextProtocol/Server-Filesystem", "/x"), "filesystem"},
		{local("docker", "run", "-i", "--rm", "mcp/filesystem", "/projects"), "filesystem"},
		{local("uvx", "mcp-server-fetch"), "fetch"},
		{local("uvx", "mcp-server-git", "--repository", "/r"), "git"},
		{local("npx", "mcp-server-fetch"), ""},
		{local("node", "server.js"), ""},
		{&model.Extension{Kind: model.KindSkill}, ""},
		{nil, ""},
	}
	for _, tt := range tests {
		got := ""
		if e := Lookup(tt.ext); e != nil {
			got = e.ID
		}
		if got != tt.want {
			t.Errorf("Lookup(%+v) = %q, want %q", tt.ext, got, tt.want)
		}
	}
}

func TestFolders(t *testing.T) {
	fs := LookupPackage(launch.Info{Registry: launch.RegistryNpm, Package: "@modelcontextprotocol/server-filesystem"})
	got := fs.Folders(launch.Info{Rest: []string{"/Users/oleh", "--verbose", "~/Notes"}})
	if !reflect.DeepEqual(got, []string{"/Users/oleh", "~/Notes"}) {
		t.Errorf("filesystem folders = %v", got)
	}
	git := LookupPackage(launch.Info{Registry: launch.RegistryPyPI, Package: "mcp-server-git"})
	got = git.Folders(launch.Info{Rest: []string{"--repository", "/r", "other", "--repository=/s", "-r"}})
	if !reflect.DeepEqual(got, []string{"/r", "/s"}) {
		t.Errorf("git folders = %v", got)
	}
	// The value of a key-named flag is never a folder, whatever it looks like.
	got = fs.Folders(launch.Info{Rest: []string{"/w", "--api-key", "/tmp/FIXTURE-SECRET-0073", "--token", "v", "/x"}})
	if !reflect.DeepEqual(got, []string{"/w", "/x"}) {
		t.Errorf("folders past key-named flags = %v", got)
	}
}

// A name is the product's name alone; that a server is no longer maintained is a flag.
func TestArchivedIsAFlag(t *testing.T) {
	for _, e := range All() {
		if strings.ContainsAny(e.Name, "()") {
			t.Errorf("%s: name %q holds more than the name", e.ID, e.Name)
		}
		if e.Archived != strings.Contains(e.Source, "/servers-archived/") {
			t.Errorf("%s: archived = %v", e.ID, e.Archived)
		}
	}
}
