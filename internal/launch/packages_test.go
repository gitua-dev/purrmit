package launch

import (
	"testing"

	"github.com/gitua-dev/purrmit/internal/model"
	"github.com/gitua-dev/purrmit/internal/secrets"
)

func sources(ext *model.Extension) []string {
	out := []string{}
	for _, l := range Packages(ext) {
		info := Parse(&l)
		id, _ := info.PackageIdentity()
		s := id.Source()
		if s == "" {
			s = "?" + id.PublicName()
		}
		out = append(out, s)
	}
	return out
}

// A package is found however a server or a hook comes to start it.
func TestPackagesBehindAShell(t *testing.T) {
	const pkg = "npm:some-pkg@1.0.0"
	hook := func(lines ...string) *model.Extension {
		ext := &model.Extension{Kind: model.KindHook, Launch: &model.Launch{Command: lines[0]}}
		for _, l := range lines {
			ext.Events = append(ext.Events, model.HookEvent{Command: l})
		}
		return ext
	}
	server := func(command string, args ...string) *model.Extension {
		return &model.Extension{Kind: model.KindLocalServer, Launch: &model.Launch{Command: command, Args: args}}
	}
	for name, tc := range map[string]struct {
		ext  *model.Extension
		want []string
	}{
		"server":              {server("npx", "-y", "some-pkg@1.0.0"), []string{pkg}},
		"server in sh":        {server("sh", "-c", "cd /tmp && npx -y some-pkg@1.0.0"), []string{pkg}},
		"server in cmd":       {server("cmd", "/c", "npx", "-y", "some-pkg@1.0.0"), []string{pkg}},
		"hook line":           {hook("npx -y some-pkg@1.0.0"), []string{pkg}},
		"hook, second":        {hook("echo ok && npx -y some-pkg@1.0.0 | cat"), []string{pkg}},
		"hook, nested":        {hook(`bash -c "npx -y some-pkg@1.0.0"`), []string{pkg}},
		"hook, two events":    {hook("npx -y some-pkg@1.0.0", "uvx other-tool==2.0"), []string{pkg, "pypi:other-tool@2.0"}},
		"hook, same twice":    {hook("npx -y some-pkg@1.0.0", "npx -y some-pkg@1.0.0"), []string{pkg}},
		"registry before it":  {hook("npm_config_registry=https://npm.example.org npx -y some-pkg@1.0.0"), []string{"?some-pkg"}},
		"registry exported":   {hook("export npm_config_registry=https://npm.example.org; npx -y some-pkg@1.0.0"), []string{"?some-pkg"}},
		"no package":          {hook("node hook.js"), []string{}},
		"a hook with no line": {&model.Extension{Kind: model.KindHook, Events: []model.HookEvent{{Target: "https://example.org"}}}, []string{}},
	} {
		if got := sources(tc.ext); len(got) != len(tc.want) {
			t.Errorf("%s: %v, want %v", name, got, tc.want)
		} else {
			for i := range got {
				if got[i] != tc.want[i] {
					t.Errorf("%s: %v, want %v", name, got, tc.want)
				}
			}
		}
	}
	// The registry a server is given holds inside its shell.
	ext := server("sh", "-c", "npx -y some-pkg@1.0.0")
	ext.Launch.Env = []model.EnvVar{{Name: "NPM_CONFIG_REGISTRY", Value: secrets.New("https://npm.example.org")}}
	if got := sources(ext); len(got) != 1 || got[0] != "?some-pkg" {
		t.Errorf("inherited registry: %v", got)
	}
}

// npm takes its own options after the package too, up to "--"; npx hands them to the program.
func TestRegistryAfterThePackage(t *testing.T) {
	const reg = "https://npm.example.org"
	for _, tc := range []struct {
		command string
		args    []string
		other   bool
	}{
		{"npm", []string{"exec", "p@1.0.0", "--registry=" + reg}, true},
		{"npm", []string{"exec", "p@1.0.0", "--registry", reg}, true},
		{"npm", []string{"exec", "@a/p@1.0.0", "--@a:registry=" + reg}, true},
		{"npm", []string{"exec", "p@1.0.0", "--userconfig", "x"}, true},
		{"npm", []string{"exec", "--registry", reg, "p@1.0.0"}, true},
		{"npm", []string{"exec", "p@1.0.0", "--", "--registry=" + reg}, false},
		{"npm", []string{"exec", "--", "p@1.0.0", "--registry=" + reg}, false},
		{"npx", []string{"p@1.0.0", "--registry=" + reg}, false},
		{"npm", []string{"exec", "p@1.0.0"}, false},
	} {
		if info := Parse(&model.Launch{Command: tc.command, Args: tc.args}); info.OtherSource != tc.other || info.Package == "" {
			t.Errorf("%s %v: other source %v, package %q", tc.command, tc.args, info.OtherSource, info.Package)
		}
	}
}
