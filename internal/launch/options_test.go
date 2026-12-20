package launch_test

import (
	"reflect"
	"strings"
	"testing"

	"github.com/gitua-dev/purrmit/internal/checks"
	"github.com/gitua-dev/purrmit/internal/launch"
	"github.com/gitua-dev/purrmit/internal/model"
)

func TestLaunchOptionEquivalence(t *testing.T) {
	for _, tc := range []struct {
		name         string
		given, plain []string
	}{
		{"split", []string{"env", "-S", "node /tmp/demo.js"}, []string{"node", "/tmp/demo.js"}},
		{"long", []string{"env", "--split-string", "node /tmp/demo.js"}, []string{"node", "/tmp/demo.js"}},
		{"inline", []string{"env", "--split-string=node '/tmp/my demo.js'", "arg"}, []string{"node", "/tmp/my demo.js", "arg"}},
		{"attached", []string{"env", "-Snode /tmp/demo.js"}, []string{"node", "/tmp/demo.js"}},
		{"nested", []string{"nice", "env", "-u", "A", "-iS", "NODE_OPTIONS=test node -r /tmp/load.js demo.js"}, []string{"env", "NODE_OPTIONS=test", "node", "-r", "/tmp/load.js", "demo.js"}},
		{"volume", []string{"docker", "run", "-v/:/workspace", "img"}, []string{"docker", "run", "-v", "/:/workspace", "img"}},
		{"environment", []string{"docker", "run", "-eHOME", "img"}, []string{"docker", "run", "-e", "HOME", "img"}},
		{"user", []string{"docker", "run", "-u1000", "img", "-v", "/:/workspace"}, []string{"docker", "run", "-u", "1000", "img", "-v", "/:/workspace"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			read := func(argv []string) (launch.Info, []model.Finding) {
				l := &model.Launch{Command: argv[0], Args: argv[1:]}
				return launch.Parse(l), checks.Run(&model.Extension{Kind: model.KindLocalServer, Launch: l}, checks.Context{Home: "/home/user"})
			}
			got, fs := read(tc.given)
			want, expected := read(tc.plain)
			if !reflect.DeepEqual(got, want) {
				t.Errorf("different launch: %+v, want %+v", got, want)
			}
			if !reflect.DeepEqual(fs, expected) {
				t.Error("findings differ from ordinary argv")
			}
		})
	}
}

func TestSplitHook(t *testing.T) {
	const line = "env -S 'node /tmp/demo.js'"
	if !reflect.DeepEqual(launch.HookLaunches(line, nil), launch.HookLaunches("node /tmp/demo.js", nil)) {
		t.Error("lost split command")
	}
	if key, name := launch.HookProgram(line, nil); key != "/tmp/demo.js" || name != "demo" {
		t.Errorf("got %q %q", key, name)
	}
}

func TestUnreadSplit(t *testing.T) {
	for _, args := range [][]string{
		{"-S"}, {"--split-string="}, {"-S", "node 'unfinished", "ignored"},
		{"-S", "$PROGRAM file"}, {"-S", "node " + strings.Repeat("x", 65536)},
		{"-S", strings.Repeat("word ", 1025)}, {"-S", "-S", "-S", "-S", "-S", "node"},
	} {
		l := model.Launch{Command: "env", Args: args}
		if info := launch.Parse(&l); !info.Unread || info.Program != "env" {
			t.Error("unresolved command lost its wrapper or unread status")
		}
		hooks := launch.HookLaunches("env", args)
		if len(hooks) != 1 || !launch.Parse(&hooks[0]).Unread {
			t.Error("unresolved hook was dropped or treated as read")
		}
	}
}
