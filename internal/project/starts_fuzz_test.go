package project

import (
	"testing"

	"github.com/gitua-dev/purrmit/internal/model"
)

// Whatever stands in the files, reading them ends and gives every part a command or a file.
func FuzzStarts(f *testing.F) {
	f.Add(`{"tasks":[{"label":"a","dependsOn":["a","b",{"type":"npm"}],"command":{"value":["x"]},"args":[1,"$(pwd)"],"windows":{"command":"b"},"runOptions":{"runOn":"folderOpen"}}]}`, "packages:\n - '{a,b}/**'\n")
	f.Add(`{"initializeCommand":{"a":["sh","-c","x"]},"mounts":["source=${localEnv:HOME}/.ssh"],"runArgs":["-v"],"scripts":{"install":"node -e \"1\""},"workspaces":["{*","!a"]}`, "packages: [")
	f.Fuzz(func(t *testing.T, doc, yaml string) {
		b := &model.Bundle{}
		for _, at := range []string{tasksFile, "a.code-workspace", ".devcontainer.json", ".devcontainer/x/devcontainer.json", "package.json", "a/package.json", ".pnpmfile.cjs"} {
			b.Files = append(b.Files, model.BundleFile{Path: at, Data: []byte(doc)})
		}
		for _, at := range []string{workspaceFile, ".yarnrc.yml", "binding.gyp"} {
			b.Files = append(b.Files, model.BundleFile{Path: at, Data: []byte(yaml)})
		}
		p := Read(Input{Bundle: b})
		for i := range p.Parts {
			part := &p.Parts[i]
			if part.Stage == InAgent || len(part.Ext.Events) == 0 {
				t.Fatalf("%+v", part)
			}
			PlainLine(part.Written.Command, part.Written.Args, 0)
		}
	})
}
