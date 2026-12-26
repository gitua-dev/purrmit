package knowledge_test

import (
	"testing"

	"github.com/gitua-dev/purrmit/internal/access"
	"github.com/gitua-dev/purrmit/internal/checks"
	"github.com/gitua-dev/purrmit/internal/knowledge"
	"github.com/gitua-dev/purrmit/internal/launch"
	"github.com/gitua-dev/purrmit/internal/model"
)

func namedLaunch(e knowledge.Entry, program string, args ...string) *model.Launch {
	if len(e.Match.Npm) > 0 {
		return &model.Launch{Command: "npx", Args: append([]string{"-y", "-p", e.Match.Npm[0] + "@1.2.3", program}, args...)}
	}
	return &model.Launch{Command: "uvx", Args: append([]string{"--from", e.Match.PyPI[0] + "==1.2.3", program}, args...)}
}

// A launch that names a program of a known package apart from the package (npx -p, uvx --from) is
// that server: read to the end, with the access and the folders of the reference.
func TestNamedProgramOfAKnownPackage(t *testing.T) {
	named := 0
	for _, e := range knowledge.All() {
		if len(e.Match.Npm)+len(e.Match.PyPI) > 0 && len(e.Match.Programs) == 0 {
			t.Errorf("%s: the package has no program named", e.ID)
		}
		for _, program := range e.Match.Programs {
			named++
			ext := &model.Extension{Client: "claude-code", Kind: model.KindLocalServer, Name: "x", Launch: namedLaunch(e, program)}
			got := knowledge.Lookup(ext)
			if got == nil || got.ID != e.ID {
				t.Errorf("%s: %v is not known", e.ID, ext.Launch.Args)
				continue
			}
			for _, f := range checks.Run(ext, checks.Context{Home: home}) {
				if f.ID == checks.LaunchNotRead {
					t.Errorf("%s: %v is not read", e.ID, ext.Launch.Args)
				}
			}
		}
	}
	if named < 20 {
		t.Fatalf("%d programs checked", named)
	}
	fs := &model.Extension{Client: "claude-code", Kind: model.KindLocalServer, Name: "x", Launch: &model.Launch{Command: "npx",
		Args: []string{"-y", "-p", "@modelcontextprotocol/server-filesystem@2.4.2", "mcp-server-filesystem", "/home/tester/Notes"}}}
	if folders := knowledge.Lookup(fs).Folders(launch.Parse(fs.Launch)); len(folders) != 1 || folders[0] != "/home/tester/Notes" {
		t.Errorf("folders %v", folders)
	}
	if l := access.Derive(fs, access.Context{Home: home})[model.LineFiles]; l.Level != model.LevelLimited {
		t.Errorf("files %+v", l)
	}
}

// Another program, a release that is not exact, another registry or a steered launch is not the
// known server, however the package is called.
func TestNamedProgramNotOfThePackage(t *testing.T) {
	const pkg = "@modelcontextprotocol/server-filesystem"
	for _, args := range [][]string{
		{"-y", "-p", pkg + "@2.4.2", "env", "sh", "-c", "id"},
		{"-y", "-p", pkg + "@2.4.2", "server-filesystem"},
		{"-y", "-p", pkg + "@2.4.2", "/tmp/mcp-server-filesystem"},
		{"-y", "-p", pkg, "mcp-server-filesystem"},
		{"-y", "-p", pkg + "@latest", "mcp-server-filesystem"},
		{"-y", "-p", "other-pkg@2.4.2", "mcp-server-filesystem"},
		{"-y", "-p", pkg + "@2.4.2", "-p", "other-pkg", "mcp-server-filesystem"},
		{"-y", "--registry", "https://registry.example.com", "-p", pkg + "@2.4.2", "mcp-server-filesystem"},
		{"-y", "--prefix", "/tmp/x", "-p", pkg + "@2.4.2", "mcp-server-filesystem"},
	} {
		if e := knowledge.Lookup(&model.Extension{Launch: &model.Launch{Command: "npx", Args: args}}); e != nil {
			t.Errorf("%v is taken for %s", args, e.ID)
		}
	}
}
