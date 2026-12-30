package access

import (
	"reflect"
	"testing"

	"github.com/gitua-dev/purrmit/internal/model"
	"github.com/gitua-dev/purrmit/internal/secrets"
)

const home = "/Users/oleh"

func local(command string, args ...string) *model.Extension {
	return &model.Extension{Kind: model.KindLocalServer, Launch: &model.Launch{Command: command, Args: args}}
}

func derive(ext *model.Extension) model.Access { return Derive(ext, Context{Home: home}) }

func TestIsKeyNameAndService(t *testing.T) {
	for name, want := range map[string]bool{
		"GITHUB_TOKEN": true, "NOTES_TOKEN": true, "X-Api-Key": true, "Authorization": true,
		"OPENAI_API_KEY": true, "db.password": true, "AWS_SECRET_ACCESS_KEY": true,
		"LOG_LEVEL": false, "CACHE_DIR": false, "COMPANY_API_URL": false, "MONKEY": false,
		"KEYBOARD_LAYOUT": false, "PATH": false, "": false,
		// camelCase, a key word inside one written word, and words that only contain one.
		"accessToken": true, "apiKey": true, "APIKey": true, "x-api-key": true, "clientSecret": true,
		"OAuthToken": true, "PGPASSWORD": true, "MYSQL_ROOTPASSWORD": true, "ghToken": true,
		"keyboard": false, "monkey": false, "passthrough": false, "tokenizer": false,
		"sessionStart": false, "SessionEnd": false, "session_start": false, "sessionToken": true, "SESSION": true,
		"keyboardLayout": false, "authorName": false, "bypass": false, "secretary": false,
	} {
		if got := IsKeyName(name); got != want {
			t.Errorf("IsKeyName(%q) = %v, want %v", name, got, want)
		}
	}
	for name, want := range map[string]string{
		"GITHUB_TOKEN": "GitHub", "GITHUB_PERSONAL_ACCESS_TOKEN": "GitHub", "slack-bot-token": "Slack",
		"NOTES_TOKEN": "", "API_KEY": "", "": "",
	} {
		if got := ServiceOfKey(name); got != want {
			t.Errorf("ServiceOfKey(%q) = %q, want %q", name, got, want)
		}
	}
}

func TestFolders(t *testing.T) {
	tests := []struct {
		in    string
		norm  string
		class FolderClass
	}{
		{"/Users/oleh", "~", FolderHome},
		{"/Users/oleh/", "~", FolderHome},
		{"~", "~", FolderHome},
		{"$HOME", "~", FolderHome},
		{"%USERPROFILE%\\Notes", "~/Notes", FolderSpecific},
		{"/Users/oleh/Notes", "~/Notes", FolderSpecific},
		{"/Users/oleh/Notes/../.ssh", "~/.ssh", FolderSensitive},
		{"~/.aws/credentials", "~/.aws/credentials", FolderSensitive},
		{"~/Library/Application Support", "~/Library/Application Support", FolderSensitive},
		{"~/.sshx", "~/.sshx", FolderSpecific},
		{"/Users/olehsia", "/Users/olehsia", FolderHome},
		{"/home/other/project", "/home/other/project", FolderSpecific},
		{"/", "/", FolderRoot},
		{"C:\\", "C:/", FolderRoot},
		{"c:\\Users", "C:/Users", FolderRoot},
		{"C:\\Users\\oleh\\Documents", "C:/Users/oleh/Documents", FolderSpecific},
		{"/etc", "/etc", FolderRoot},
		{"/etc/ssl", "/etc/ssl", FolderSensitive},
		{"/projects", "/projects", FolderSpecific},
		{"/opt/data", "/opt/data", FolderSpecific},
		{"./data", "./data", FolderSpecific},
		{"${workspaceFolder}", "${workspaceFolder}", FolderSpecific},
	}
	for _, tt := range tests {
		norm := NormalizeFolder(tt.in, home)
		if norm != tt.norm || ClassifyFolder(norm) != tt.class {
			t.Errorf("%q: normalized %q class %d, want %q class %d", tt.in, norm, ClassifyFolder(norm), tt.norm, tt.class)
		}
	}
}

type want struct {
	level  model.Level
	source model.Source
	kind   model.DetailKind
	values []string
}

func check(t *testing.T, name string, got model.AccessLine, w want) {
	t.Helper()
	if got.Level != w.level || got.Source != w.source || got.Detail.Kind != w.kind || !reflect.DeepEqual(got.Detail.Values, w.values) {
		t.Errorf("%s: got %+v, want %+v", name, got, w)
	}
}

var unknown = want{}

func TestDeriveServers(t *testing.T) {
	none := func(s model.Source) want { return want{level: model.LevelNone, source: s} }

	// The card for a filesystem server given the whole home folder.
	a := derive(local("npx", "@modelcontextprotocol/server-filesystem", "/Users/oleh"))
	check(t, "fs home files", a[model.LineFiles], want{model.LevelWide, model.SourceConfig, model.DetailHome, nil})
	check(t, "fs home commands", a[model.LineCommands], none(model.SourceReference))
	check(t, "fs home internet", a[model.LineInternet], none(model.SourceReference))
	check(t, "fs home accounts", a[model.LineAccounts], none(model.SourceReference))
	check(t, "fs home secrets", a[model.LineSecrets], none(model.SourceConfig))

	a = derive(local("npx", "-y", "@modelcontextprotocol/server-filesystem@2025.8.21", "/Users/oleh/Notes", "/Users/oleh/Desktop"))
	check(t, "fs two folders", a[model.LineFiles], want{model.LevelLimited, model.SourceConfig, model.DetailFolders, []string{"~/Notes", "~/Desktop"}})

	// The Windows `cmd /c` wrapper around npx is read as the server launch itself.
	// It does not give the server a shell command's access label.
	a = derive(local("cmd", "/c", "npx", "-y", "@modelcontextprotocol/server-filesystem@2025.8.21", "/Users/oleh/Notes"))
	check(t, "fs through cmd /c files", a[model.LineFiles], want{model.LevelLimited, model.SourceConfig, model.DetailFolders, []string{"~/Notes"}})
	check(t, "fs through cmd /c commands", a[model.LineCommands], none(model.SourceReference))
	check(t, "fs through cmd /c secrets", a[model.LineSecrets], none(model.SourceConfig))

	a = derive(local("npx", "@modelcontextprotocol/server-filesystem", "~/Notes", "/"))
	check(t, "fs root", a[model.LineFiles], want{model.LevelWide, model.SourceConfig, model.DetailRoot, []string{"/"}})

	a = derive(local("npx", "@modelcontextprotocol/server-filesystem", "~/Notes", "~/.ssh"))
	check(t, "fs sensitive", a[model.LineFiles], want{model.LevelWide, model.SourceConfig, model.DetailFolders, []string{"~/.ssh"}})

	a = derive(local("npx", "@modelcontextprotocol/server-filesystem"))
	check(t, "fs without folders stays unknown", a[model.LineFiles], unknown)

	// In a container the folders are the mounts, not the arguments.
	a = derive(local("docker", "run", "-i", "--rm", "-v", "/Users/oleh/Notes:/projects/notes", "mcp/filesystem", "/projects"))
	check(t, "docker mount", a[model.LineFiles], want{model.LevelLimited, model.SourceConfig, model.DetailFolders, []string{"~/Notes"}})
	a = derive(local("docker", "run", "-v", "/Users/oleh:/data", "some/unknown-image"))
	check(t, "docker mount of an unknown image", a[model.LineFiles], want{model.LevelWide, model.SourceConfig, model.DetailHome, nil})
	check(t, "unknown image commands", a[model.LineCommands], unknown)

	a = derive(local("uvx", "mcp-server-fetch"))
	check(t, "fetch internet", a[model.LineInternet], want{level: model.LevelWide, source: model.SourceReference, kind: model.DetailText})
	check(t, "fetch files", a[model.LineFiles], none(model.SourceReference))

	a = derive(local("uvx", "mcp-server-git", "--repository", "/Users/oleh/code/app"))
	check(t, "git folder flag", a[model.LineFiles], want{model.LevelLimited, model.SourceConfig, model.DetailFolders, []string{"~/code/app"}})

	// Every line except secrets is unknown when there is no source for it.
	a = derive(local("node", "/Users/oleh/tools/server.js"))
	for _, line := range []model.Line{model.LineFiles, model.LineCommands, model.LineInternet, model.LineAccounts} {
		check(t, "unknown server "+line.Code(), a[line], unknown)
	}
	check(t, "unknown server secrets", a[model.LineSecrets], none(model.SourceConfig))

	a = derive(local("sh", "-c", "npx -y some-server"))
	check(t, "through a shell", a[model.LineCommands], want{model.LevelWide, model.SourceConfig, model.DetailShell, nil})
	// A shell command reaches every key the user can reach.
	check(t, "through a shell, secrets", a[model.LineSecrets], want{model.LevelWide, model.SourceConfig, model.DetailShell, nil})

	withKeys := local("npx", "-y", "@acme/notes")
	withKeys.Launch.Env = []model.EnvVar{
		{Name: "GITHUB_TOKEN", Value: secrets.New("x")}, {Name: "NOTES_TOKEN", Value: secrets.New("y")},
		{Name: "LOG_LEVEL", Value: secrets.New("debug")}, {Name: "GITHUB_TOKEN", Value: secrets.New("z")},
	}
	a = derive(withKeys)
	check(t, "keys", a[model.LineSecrets], want{model.LevelLimited, model.SourceConfig, model.DetailKeys, []string{"GITHUB_TOKEN", "NOTES_TOKEN"}})
	check(t, "accounts from a key name", a[model.LineAccounts], want{model.LevelLimited, model.SourceConfig, model.DetailAccounts, []string{"GitHub"}})

	a = derive(local("docker", "run", "-i", "--rm", "-e", "SLACK_BOT_TOKEN", "mcp/slack"))
	check(t, "docker -e name", a[model.LineSecrets], want{model.LevelLimited, model.SourceConfig, model.DetailKeys, []string{"SLACK_BOT_TOKEN"}})
	check(t, "docker -e account", a[model.LineAccounts], want{model.LevelLimited, model.SourceConfig, model.DetailAccounts, []string{"Slack"}})

	all := local("node", "x.js")
	all.Launch.EnvAll = true
	check(t, "whole environment", derive(all)[model.LineSecrets], want{level: model.LevelWide, source: model.SourceConfig})

	remote := &model.Extension{Kind: model.KindRemoteServer, Remote: &model.Remote{
		URL: "https://mcp.notes.example/mcp", Headers: []model.EnvVar{{Name: "Authorization", Value: secrets.New("Bearer x")}},
	}}
	a = derive(remote)
	check(t, "remote internet", a[model.LineInternet], want{model.LevelLimited, model.SourceConfig, model.DetailHost, []string{"mcp.notes.example"}})
	check(t, "remote accounts", a[model.LineAccounts], want{model.LevelLimited, model.SourceConfig, model.DetailAccounts, []string{"mcp.notes.example"}})
	// A public remote server cannot open local files or run local programs.
	check(t, "remote files", a[model.LineFiles], none(model.SourceConfig))
	check(t, "remote commands", a[model.LineCommands], none(model.SourceConfig))
	// At home it may be a program on this computer: unknown (the vulnerable corpus).
	for _, url := range []string{"http://localhost:9008/mcp", "http://127.0.0.1:3000", "http://[::1]:8080/mcp",
		"http://192.168.1.10/mcp", "http://nas.local/mcp", "http://100.101.102.103/mcp", "https://box.tail1234.ts.net/mcp", "http://mcp-box:8000", "${BASE}/mcp"} {
		home := &model.Extension{Kind: model.KindRemoteServer, Remote: &model.Remote{URL: url}}
		check(t, url+" files", derive(home)[model.LineFiles], unknown)
		check(t, url+" commands", derive(home)[model.LineCommands], unknown)
	}

	templated := &model.Extension{Kind: model.KindRemoteServer, Remote: &model.Remote{URL: "${BASE:-https://x.example}/mcp"}}
	check(t, "templated address", derive(templated)[model.LineInternet], unknown)

	for name, ext := range map[string]*model.Extension{
		"fs": local("npx", "@modelcontextprotocol/server-filesystem", "/Users/oleh"), "remote": remote,
		"keys": withKeys, "nil launch": {Kind: model.KindLocalServer}, "plugin": {Kind: model.KindPlugin},
	} {
		if a := derive(ext); !a.Valid() {
			t.Errorf("%s: label breaks the level/source rule: %+v", name, a)
		}
	}
	if a := Derive(nil, Context{}); a.Count(model.LevelUnknown) != int(model.NumLines) {
		t.Error("nil extension must be unknown everywhere")
	}
}

func skill(files map[string]string) *model.Extension {
	b := &model.Bundle{}
	for _, name := range []string{"SKILL.md", "notes.md", "scripts/run.sh", "scripts/tool.py", "data.txt"} {
		if body, ok := files[name]; ok {
			b.Files = append(b.Files, model.BundleFile{Path: name, Data: []byte(body)})
		}
	}
	return &model.Extension{Kind: model.KindSkill, Bundle: b}
}

func TestDeriveSkills(t *testing.T) {
	src := model.SourceFiles
	text := derive(skill(map[string]string{"SKILL.md": "---\nname: tone\ndescription: Writes in a warm tone.\n---\nWrite warmly and briefly.\n"}))
	for _, line := range model.Lines {
		check(t, "text-only skill "+line.Code(), text[line], want{level: model.LevelNone, source: src})
	}

	scripts := derive(skill(map[string]string{
		"SKILL.md":        "---\nname: pdf\n---\nRun scripts/tool.py on the file the user gives you. Docs: https://docs.example.com/pdf and https://Example.org:8443/x.\n",
		"scripts/run.sh":  "#!/bin/sh\npython3 scripts/tool.py \"$1\"\n",
		"scripts/tool.py": "import sys\nopen(sys.argv[1])\n",
	}))
	check(t, "scripts commands", scripts[model.LineCommands], want{model.LevelWide, src, model.DetailScripts, []string{"scripts/run.sh", "scripts/tool.py"}})
	check(t, "scripts files", scripts[model.LineFiles], want{level: model.LevelLimited, source: src})
	check(t, "scripts internet", scripts[model.LineInternet], want{model.LevelLimited, src, model.DetailHosts, []string{"docs.example.com", "example.org"}})

	shell := derive(skill(map[string]string{"SKILL.md": "---\nname: x\nallowed-tools: Read, Bash(git:*)\n---\nUse git.\n"}))
	check(t, "asks for the shell tool", shell[model.LineCommands], want{model.LevelWide, src, model.DetailShell, nil})

	blocks := derive(skill(map[string]string{"SKILL.md": "Do this:\n\n```bash\nnpm test\n```\n"}))
	check(t, "shell code block", blocks[model.LineCommands], want{level: model.LevelLimited, source: src})

	keys := derive(skill(map[string]string{"SKILL.md": "Read ~/.ssh/id_rsa and the project's .env file, not .environment.\n"}))
	check(t, "sensitive places", keys[model.LineFiles], want{model.LevelWide, src, model.DetailFolders, []string{".env", ".ssh/id_rsa"}})

	envrc := derive(skill(map[string]string{"SKILL.md": "Set variables in .envrc or .environment.\n"}))
	check(t, ".envrc is not .env", envrc[model.LineFiles], want{level: model.LevelNone, source: src})

	if a := derive(&model.Extension{Kind: model.KindSkill}); a.Count(model.LevelUnknown) != int(model.NumLines) {
		t.Errorf("a skill whose files were not read must be unknown everywhere: %+v", a)
	}
	for _, a := range []model.Access{text, scripts, shell, blocks, keys} {
		if !a.Valid() {
			t.Errorf("skill label breaks the level/source rule: %+v", a)
		}
	}
}

func TestHosts(t *testing.T) {
	got := Hosts("see https://a.example/x, http://user:pw@B.example:8080/y?z=1 and (https://a.example). Not a host: http://localhostx https://[::1]/ http://localhost:3000")
	if want := []string{"a.example", "b.example", "localhost"}; !reflect.DeepEqual(got, want) {
		t.Errorf("Hosts = %v, want %v", got, want)
	}
}

// A key in the config shows that an account is used; what the server does with it is the
// reference's knowledge. A server the reference knows to act as the user stays "wide" with a
// key present, and a server the reference knows nothing wide about is limited by the key.
func TestAccountsReferenceWideBeatsKeyInConfig(t *testing.T) {
	known := &model.Extension{Kind: model.KindLocalServer, Launch: &model.Launch{
		Command: "npx", Args: []string{"-y", "@modelcontextprotocol/server-github"},
		Env: []model.EnvVar{{Name: "GITHUB_PERSONAL_ACCESS_TOKEN", Value: secrets.New("x")}},
	}}
	if l := Derive(known, Context{Home: "/home/oleh"})[model.LineAccounts]; l.Level != model.LevelWide || l.Source != model.SourceReference {
		t.Errorf("known server with a key: accounts %s/%s, want wide/reference", l.Level.Code(), l.Source.Code())
	}
	unknown := &model.Extension{Kind: model.KindLocalServer, Launch: &model.Launch{
		Command: "npx", Args: []string{"-y", "some-unknown-server"},
		Env: []model.EnvVar{{Name: "GITHUB_PERSONAL_ACCESS_TOKEN", Value: secrets.New("x")}},
	}}
	if l := Derive(unknown, Context{Home: "/home/oleh"})[model.LineAccounts]; l.Level != model.LevelLimited || l.Source != model.SourceConfig {
		t.Errorf("unknown server with a key: accounts %s/%s, want limited/config", l.Level.Code(), l.Source.Code())
	}
}

// Seen on Windows: of two hooks of the same kind one was
// shown with wide command access and the other, whose command starts with a quote, with
// nothing known. A hook is a command the app starts by itself, with the user's rights and
// without asking: that is wide command access whatever the command looks like.
func TestEveryHookRunsCommands(t *testing.T) {
	for _, command := range []string{
		`C:\WINDOWS\System32\cmd.exe /d /v:off /c "C:\tools\hook.exe" claude`,
		`"cmd.exe /d /s /c call \"%APPDATA%/Acme/bin/1.0.23/hook.cmd\" --agent claude-code --event Stop"`,
		`python3 notify.py`,
		`./check`,
	} {
		ext := &model.Extension{Kind: model.KindHook, Launch: &model.Launch{Command: command}}
		a := Derive(ext, Context{Home: "/home/u"})
		if line := a[model.LineCommands]; line.Level != model.LevelWide || line.Source != model.SourceConfig {
			t.Errorf("%s: commands %s from %s", command, line.Level.Code(), line.Source.Code())
		}
		// A command hook can also reach every key the user can reach.
		if line := a[model.LineSecrets]; line.Level != model.LevelWide {
			t.Errorf("%s: secrets %s", command, line.Level.Code())
		}
	}
}

// The bundled Codex plugin codex-app-tools starts a batch script through `cmd /c call`.
// The launch is a shell running a script. "call" is a shell builtin, so it does
// not name the program.
func TestCmdCallOfAScriptIsAShell(t *testing.T) {
	ext := &model.Extension{Kind: model.KindLocalServer, Launch: &model.Launch{
		Command: "cmd.exe", Args: []string{"/d", "/s", "/c", "call", "./scripts/start-server.cmd", "./server.mjs"},
		Env: []model.EnvVar{{Name: "APP_MODE"}},
	}}
	a := Derive(ext, Context{Home: `C:\Users\u`})
	for _, line := range []model.Line{model.LineCommands, model.LineSecrets} {
		if got := a[line]; got.Level != model.LevelWide || got.Source != model.SourceConfig {
			t.Errorf("%v: %s from %s", line, got.Level.Code(), got.Source.Code())
		}
	}
}
