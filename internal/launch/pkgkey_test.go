package launch

import (
	"testing"

	"github.com/gitua-dev/purrmit/internal/model"
)

// One package identity of a launch, for the lookups and the checked match alike.
func TestPackageIdentity(t *testing.T) {
	for _, tc := range []struct {
		cmd     string
		args    []string
		env     string
		source  string // "" when unresolved
		release Release
	}{
		{"npx", []string{"-y", "pdf-server@1.2.3"}, "", "npm:pdf-server@1.2.3", ReleaseExact},
		{"npx", []string{"-y", "@acme/pdf-server@v1.2.3"}, "", "npm:@acme/pdf-server@1.2.3", ReleaseExact},
		{"npx", []string{"-y", "pdf-server"}, "", "npm:pdf-server", ReleaseNewest},
		{"npx", []string{"-y", "pdf-server@latest"}, "", "npm:pdf-server", ReleaseNewest},
		{"npx", []string{"-y", "pdf-server@^1.0.0"}, "", "", ReleaseUnresolved},
		{"npx", []string{"-y", "pdf-server@next"}, "", "", ReleaseUnresolved},
		{"npx", []string{"--registry", "https://npm.example.test", "-y", "pdf-server@1.2.3"}, "", "", ReleaseUnresolved},
		{"npx", []string{"--registry=https://npm.example.test", "pdf-server@1.2.3"}, "", "", ReleaseUnresolved},
		{"npx", []string{"-y", "pdf-server@1.2.3"}, "NPM_CONFIG_REGISTRY", "", ReleaseUnresolved},
		{"npx", []string{"-y", "github:acme/pdf-server"}, "", "", ReleaseUnresolved},
		{"uvx", []string{"Mcp_Server.Fetch==0.6.2"}, "", "pypi:mcp-server-fetch@0.6.2", ReleaseExact},
		{"uvx", []string{"mcp-server-fetch"}, "", "pypi:mcp-server-fetch", ReleaseNewest},
		{"uvx", []string{"mcp-server-fetch>=0.6"}, "", "", ReleaseUnresolved},
		{"uvx", []string{"--index-url", "https://pypi.example.test/simple", "mcp-server-fetch==0.6.2"}, "", "", ReleaseUnresolved},
		{"uvx", []string{"-i", "https://pypi.example.test/simple", "mcp-server-fetch==0.6.2"}, "", "", ReleaseUnresolved},
		{"uvx", []string{"--index=https://pypi.example.test/simple", "mcp-server-fetch==0.6.2"}, "", "", ReleaseUnresolved},
		{"uvx", []string{"mcp-server-fetch==0.6.2"}, "UV_INDEX_URL", "", ReleaseUnresolved},
		{"pipx", []string{"run", "--pip-args=--index-url=https://x.test", "mcp-server-fetch==0.6.2"}, "", "", ReleaseUnresolved},
		{"uvx", []string{"--from", "git+https://example.test/x.git", "x"}, "", "", ReleaseUnresolved},
	} {
		l := &model.Launch{Command: tc.cmd, Args: tc.args}
		if tc.env != "" {
			l.Env = []model.EnvVar{{Name: tc.env}}
		}
		id, ok := PackageIdentity(l)
		if !ok || id.Release != tc.release || id.Source() != tc.source {
			t.Errorf("%s %v (env %q): %+v ok %v, source %q, want %q release %d", tc.cmd, tc.args, tc.env, id, ok, id.Source(), tc.source, tc.release)
		}
	}
	if _, ok := PackageIdentity(&model.Launch{Command: "docker", Args: []string{"run", "mcp/fetch"}}); ok {
		t.Error("a container is not an npm or PyPI package")
	}
	// The value of --registry is not the package.
	if info := Parse(&model.Launch{Command: "npx", Args: []string{"--registry", "https://npm.example.test", "pdf-server@1.2.3"}}); info.Package != "pdf-server" {
		t.Errorf("package %q", info.Package)
	}
}
