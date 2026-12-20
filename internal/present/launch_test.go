package present

import (
	"strings"
	"testing"

	"github.com/gitua-dev/purrmit/internal/env"
	"github.com/gitua-dev/purrmit/internal/env/envtest"
	"github.com/gitua-dev/purrmit/internal/model"
)

func TestLaunchLine(t *testing.T) {
	tests := []struct {
		command string
		args    []string
		want    string
	}{
		{"npx", []string{"@modelcontextprotocol/server-filesystem", "/Users/oleh"}, "npx @modelcontextprotocol/server-filesystem /Users/oleh"},
		{"npx", []string{"-y", "pkg", "--token", "FIXTURE-SECRET-1"}, "npx -y pkg --token ••••"},
		{"srv", []string{"--api-key=FIXTURE-SECRET-2", "--port=8080"}, "srv --api-key=•••• --port=8080"},
		{"srv", []string{"--api-key", "${MY_KEY}", "--password=${PW}"}, "srv --api-key ${MY_KEY} --password=${PW}"},
		// The word after a key-named flag is its value, even when it starts with "-".
		{"srv", []string{"--token", "--verbose", "x"}, "srv --token •••• x"},
		{"env", []string{"GITHUB_TOKEN=FIXTURE-SECRET-3", "LOG_LEVEL=debug", "node", "s.js"}, "env GITHUB_TOKEN=•••• LOG_LEVEL=debug node s.js"},
		{"srv", []string{"https://user:FIXTURE-SECRET-4@db.example/x?token=FIXTURE-SECRET-5&page=2"}, "srv https://user:••••@db.example/x?token=••••&page=2"},
		{"srv", []string{"https://api.example.com/mcp?page=2"}, "srv https://api.example.com/mcp?page=2"},
		{"/path with space/bin", []string{"C:\\Users\\Олег\\My Notes", ""}, `"/path with space/bin" "C:\Users\Олег\My Notes" ""`},
		{"docker", []string{"run", "-e", "API_KEY", "-v", "/home/oleh:/data", "img"}, "docker run -e API_KEY -v /home/oleh:/data img"},
		// A container image with a version tag or a digest names what runs: it is shown.
		{"docker", []string{"run", "-i", "--rm", "ghcr.io/github/github-mcp-server:v0.20.1"}, "docker run -i --rm ghcr.io/github/github-mcp-server:v0.20.1"},
		{"docker", []string{"run", "mcp/server-everything:2026.1.14", "tool:latest"}, "docker run mcp/server-everything:2026.1.14 tool:latest"},
		{"docker", []string{"run", "reg.example/team/tool@sha256:" + strings.Repeat("0a1b2c3d", 8)}, "docker run reg.example/team/tool@sha256:" + strings.Repeat("0a1b2c3d", 8)},
		// The parts before the image name are still looked at, and a look-alike is still masked.
		{"docker", []string{"run", "reg.example/Zx9Kq2Lm8Rt4Vw6Yb1Nc3Hd5Jf7Gs0Pa/tool:v1.2.3"}, "docker run reg.example/••••/tool:v1.2.3"},
		{"srv", []string{"Zx9Kq2Lm8Rt4Vw6Yb1Nc3Hd5Jf7Gs0Pa:v1.2.3"}, "srv ••••"},
		{"srv", []string{"admin:Zx9Kq2Lm8Rt4Vw6Yb1Nc3Hd5Jf7Gs0Pa"}, "srv ••••"},
		// Names of packages with a version, however long, are names; a key given as a plain
		// argument or inside a path is a key.
		{"npx", []string{"-y", "@modelcontextprotocol/server-filesystem@2025.8.21", "mcp-server-sqlite-npx"}, "npx -y @modelcontextprotocol/server-filesystem@2025.8.21 mcp-server-sqlite-npx"},
		{"node", []string{`C:\Users\oleh\AppData\Roaming\npm\node_modules\my-own-mcp-server-for-notes\dist\index.js`}, `node C:\Users\oleh\AppData\Roaming\npm\node_modules\my-own-mcp-server-for-notes\dist\index.js`},
		{"node", []string{"/opt/MyVeryLongProjectFolderName/server.js"}, "node /opt/MyVeryLongProjectFolderName/server.js"},
		{"srv", []string{"Zx9Kq2Lm8Rt4Vw6Yb1Nc3Hd5Jf7Gs0Pa", "run"}, "srv •••• run"},
		{"srv", []string{"9f86d081884c7d659a2feaa0c55ad015a3bf4f1b"}, "srv ••••"},
		{"srv", []string{`C:\keys\Zx9Kq2Lm8Rt4Vw6Yb1Nc3Hd5Jf7Gs0Pa\run.cmd`}, `srv C:\keys\••••\run.cmd`},
		{"srv", []string{"sk-ant-api03-FIXTURE-SECRET-6"}, "srv ••••"},
		// A header passed as one argument, and a value after "=" of a flag that is not named
		// like a key.
		{"npx", []string{"mcp-remote", "https://mcp.example/sse", "--header", "Authorization: Bearer Zx9Kq2Lm8Rt4Vw6Yb1Nc3Hd5Jf7Gs0Pa"}, `npx mcp-remote https://mcp.example/sse --header "Authorization: Bearer ••••"`},
		{"npx", []string{"mcp-remote", "--header", "Authorization: Bearer ${TOKEN}", "--header", "X-Api-Key: short1"}, `npx mcp-remote --header "Authorization: Bearer ${TOKEN}" --header "X-Api-Key: ••••"`},
		{"srv", []string{"--header", "Accept: application/json", "--note", "token support added"}, `srv --header "Accept: application/json" --note "token support added"`},
		{"srv", []string{"--url=https://user:FIXTURE-SECRET-8@db.example/x", "--dir=/srv/data"}, "srv --url=https://user:••••@db.example/x --dir=/srv/data"},
		{"srv", []string{"MODE=fast", "BLOB=sk-ant-api03-FIXTURE-SECRET-9"}, "srv MODE=fast BLOB=••••"},
	}
	for _, tt := range tests {
		got := LaunchLine(nil, &model.Launch{Command: tt.command, Args: tt.args})
		if got != tt.want {
			t.Errorf("LaunchLine(%s %q) = %q, want %q", tt.command, tt.args, got, tt.want)
		}
	}
	if LaunchLine(nil, nil) != "" || Address(nil) != "" {
		t.Error("nil must give an empty line")
	}
	r := &model.Remote{URL: "https://user:FIXTURE-SECRET-6@notes.example/mcp?api_key=FIXTURE-SECRET-7"}
	if got := Address(r); got != "https://user:••••@notes.example/mcp?api_key=••••" {
		t.Errorf("Address = %q", got)
	}
	if got := Address(&model.Remote{URL: "${API_BASE_URL:-https://api.example.com}/mcp"}); got != "${API_BASE_URL:-https://api.example.com}/mcp" {
		t.Errorf("a templated address stays as written: %q", got)
	}
}

// Masking never depends on the address being a valid URL: every case below came back unchanged,
// key included, when the function gave up on text it could not parse.
func TestAddressMasksWhatItCannotParse(t *testing.T) {
	secret := envtest.SecretMarker + "-0123456789abcdef"
	for in, want := range map[string]string{
		"${BASE}/mcp?token=" + secret:                          "${BASE}/mcp?token=••••",
		"https://user:" + secret + "@${HOST}/mcp":              "https://user:••••@${HOST}/mcp",
		"user:" + secret + "@host.example/mcp":                 "user:••••@host.example/mcp",
		"https://mcp.example.com/s/ghp_" + secret + "/mcp":     "https://mcp.example.com/s/••••/mcp",
		"https://mcp.example.com/mcp#access_token=" + secret:   "https://mcp.example.com/mcp#access_token=••••",
		"https://mcp.example.com/mcp?x=ghp_" + secret + "&a=1": "https://mcp.example.com/mcp?x=••••&a=1",
		"http://[::1/mcp?api_key=" + secret:                    "http://[::1/mcp?api_key=••••",
		"https://mcp.example.com/mcp?token=${TOKEN}":           "https://mcp.example.com/mcp?token=${TOKEN}",
		"https://mcp.example.com/v1/mcp?page=2#top":            "https://mcp.example.com/v1/mcp?page=2#top",
		"": "",
	} {
		got := Address(&model.Remote{URL: in})
		if got != want {
			t.Errorf("Address(%q) = %q, want %q", in, got, want)
		}
		envtest.AssertNoSecrets(t, "address", got)
	}
}

func FuzzAddress(f *testing.F) {
	f.Add("https://user:pw@host/p?token=x#f", "x")
	f.Add("${BASE}/mcp?key=", "y")
	f.Fuzz(func(t *testing.T, prefix, name string) {
		// A key-named query value never survives, whatever surrounds it.
		secret := envtest.SecretMarker + "0123456789"
		if strings.ContainsAny(prefix, "?#") || strings.ContainsAny(name, "&=#?") {
			return
		}
		got := Address(&model.Remote{URL: prefix + "?" + name + "&api_key=" + secret})
		if strings.Contains(got, secret) {
			t.Errorf("secret survived in %q", got)
		}
	})
}

// A launch line never exposes the full home path or the user's name. This includes a
// hook command that uses a Windows home path.
func TestLaunchLineShortensHome(t *testing.T) {
	e := env.New(env.Options{OS: "windows", Home: `C:\Users\ostap-fixture`})
	l := &model.Launch{Command: `C:\WINDOWS\System32\cmd.exe`, Args: []string{"/d", "/c", `C:\Users\ostap-fixture\.acme\hooks\hook.exe`, "claude"}}
	got := LaunchLine(e, l)
	if strings.Contains(got, "ostap-fixture") || !strings.Contains(got, `~\.acme\hooks\hook.exe`) {
		t.Errorf("launch line: %s", got)
	}
}

// A hook's command is a line for a shell: it is shown as written, and every word of it is masked
// like an argument, including variables set in front of a program.
func TestHookLine(t *testing.T) {
	tests := []struct {
		command string
		args    []string
		want    string
	}{
		// Nothing to hide: exactly as written, quotes and operators included.
		{`cmd.exe /d /s /c call "%APPDATA%/agent-hub/client/bin/1.0.23/agent-hub.cmd" hook claude --event Stop`, nil,
			`cmd.exe /d /s /c call "%APPDATA%/agent-hub/client/bin/1.0.23/agent-hub.cmd" hook claude --event Stop`},
		{`GIT_TERMINAL_PROMPT=0 GIT_ASKPASS=echo git -C "$HOME/.claude/shared" pull --ff-only -q origin 2>&1 || true`, nil,
			`GIT_TERMINAL_PROMPT=0 GIT_ASKPASS=echo git -C "$HOME/.claude/shared" pull --ff-only -q origin 2>&1 || true`},
		{`  node   'my hook.js'  `, nil, `node   'my hook.js'`},
		// A variable set in front of the program, a flag, an address.
		{`API_TOKEN=FIXTURE-SECRET-1 node ~/tools/notify.js --api-key FIXTURE-SECRET-2 --url https://user:FIXTURE-SECRET-3@hooks.example/x?token=FIXTURE-SECRET-4`, nil,
			`API_TOKEN=•••• node ~/tools/notify.js --api-key •••• --url https://user:••••@hooks.example/x?token=••••`},
		{`env GITHUB_TOKEN="FIXTURE-SECRET-5" LOG_LEVEL=debug node s.js`, nil, `env GITHUB_TOKEN=•••• LOG_LEVEL=debug node s.js`},
		{`API_TOKEN=${MY_TOKEN} node s.js --token "$TOKEN_FROM_ENV"`, nil, `API_TOKEN=${MY_TOKEN} node s.js --token "$TOKEN_FROM_ENV"`},
		{`tool --password %DB_PASSWORD% --key $env:API_KEY --secret $1x`, nil, `tool --password %DB_PASSWORD% --key $env:API_KEY --secret ••••`},
		// A header in quotes; the next command of the line starts afresh.
		{`curl -s -H "Authorization: Bearer Zx9Kq2Lm8Rt4Vw6Yb1Nc3Hd5Jf7Gs0Pa" https://api.example/ping && REPORT_KEY=FIXTURE-SECRET-6 report --quiet`, nil,
			`curl -s -H "Authorization: Bearer ••••" https://api.example/ping && REPORT_KEY=•••• report --quiet`},
		{`tool --token; echo done`, nil, `tool --token; echo done`},
		{`tool --token | other FIXTURE`, nil, `tool --token | other FIXTURE`},
		// A key as a plain word, and one in the handler's own list of arguments.
		{`notify sk-ant-api03-FIXTURE-SECRET-7 now`, nil, `notify •••• now`},
		{`/opt/tool/hook`, []string{"--token", "FIXTURE-SECRET-8", "two words"}, `/opt/tool/hook --token •••• "two words"`},
		{``, nil, ``},
	}
	for _, tt := range tests {
		if got := HookLine(nil, tt.command, tt.args); got != tt.want {
			t.Errorf("HookLine(%q, %q)\n got %q\nwant %q", tt.command, tt.args, got, tt.want)
		}
	}
}

// Whatever the line of a hook, wording it does not fail, and a key that follows a flag named
// like one is never shown.
func FuzzHookLine(f *testing.F) {
	for _, seed := range []string{`A=1 node "my hook.js" | tee x`, `"не закрито`, "\xd0 --token", `curl -H "Authorization: Bearer x" y`, `\"`} {
		f.Add(seed)
	}
	f.Fuzz(func(t *testing.T, line string) {
		HookLine(nil, line, []string{"--flag", line})
		const key = "sk-ant-api03-FIXTURESECRETFIXTURESECRET"
		if got := HookLine(nil, line+" ; tool --api-key "+key, nil); strings.Contains(got, key) {
			t.Fatalf("the key is shown: %q", got)
		}
	})
}
