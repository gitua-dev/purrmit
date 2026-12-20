package present

import (
	"strings"
	"testing"

	"github.com/gitua-dev/purrmit/internal/access"
	"github.com/gitua-dev/purrmit/internal/checks"
	"github.com/gitua-dev/purrmit/internal/env/envtest"
	"github.com/gitua-dev/purrmit/internal/model"
)

// pw is a password a person chose: it does not look random, so only the name in front of it or
// the place it stands in can tell that it is a key.
const pw = "FIXTURE-SECRET-hunter2"

// Every shape below once printed its key in clear on the card and in the plain list.
func TestLaunchLineMasksKeysByName(t *testing.T) {
	tests := []struct {
		name    string
		command string
		args    []string
		want    string
	}{
		{"a whole command line in the command field", "env BRAVE_API_KEY=" + pw + " npx -y @brave/brave-search-mcp-server", nil,
			`"env BRAVE_API_KEY=•••• npx -y @brave/brave-search-mcp-server"`},
		{"the command field and its arguments share the flag", "node s.js --token", []string{pw}, `"node s.js --token" ••••`},
		{"camelCase flag", "node", []string{"s.js", "--accessToken", pw}, "node s.js --accessToken ••••"},
		{"camelCase flag with a value", "node", []string{"s.js", "--apiKey=" + pw, "--clientSecret", pw}, "node s.js --apiKey=•••• --clientSecret ••••"},
		{"user and password after -u", "node", []string{"s.js", "-u", "admin:" + pw}, "node s.js -u admin:••••"},
		{"user and password after --user", "curl", []string{"--user", "admin:" + pw, "https://api.example/x"}, "curl --user admin:•••• https://api.example/x"},
		{"user and password with =", "wget", []string{"--user=admin:" + pw}, "wget --user=admin:••••"},
		{"user and password written after -u", "curl", []string{"-uadmin:" + pw}, "curl -uadmin:••••"},
		{"a connection string", "node", []string{"s.js", "Server=db;User Id=sa;Password=" + pw + ";"}, `node s.js "Server=db;User Id=sa;Password=••••;"`},
		{"a connection string without spaces", "node", []string{"s.js", "--conn", "Server=db;Uid=sa;Pwd=" + pw}, "node s.js --conn Server=db;Uid=sa;Pwd=••••"},
		{"a variable named like a password", "env", []string{"PGPASSWORD=" + pw, "psql"}, "env PGPASSWORD=•••• psql"},
		{"a header with no space", "npx", []string{"mcp-remote", "--header", "X-Api-Key:" + pw}, "npx mcp-remote --header X-Api-Key:••••"},
		{"a header as a flag value", "npx", []string{"mcp-remote", "--header=X-Api-Key:" + pw}, "npx mcp-remote --header=X-Api-Key:••••"},
		{"Authorization with the Token scheme", "npx", []string{"mcp-remote", "--header", "Authorization: Token " + pw}, `npx mcp-remote --header "Authorization: Token ••••"`},
		{"Authorization with a scheme nothing knows", "curl", []string{"-H", "Authorization: Custom " + pw}, `curl -H "Authorization: Custom ••••"`},
		{"Authorization with no scheme", "curl", []string{"-H", "Authorization: " + pw}, `curl -H "Authorization: ••••"`},
		{"Authorization with no space after the colon", "curl", []string{"-H", "Authorization:Token " + pw}, `curl -H "Authorization:Token ••••"`},
		{"sshpass with the password apart", "sshpass", []string{"-p", pw, "ssh", "host"}, "sshpass -p •••• ssh host"},
		{"sshpass with the password attached", "/usr/bin/sshpass", []string{"-p" + pw, "ssh", "host"}, "/usr/bin/sshpass -p•••• ssh host"},
		{"a key-named flag followed by a value that starts with -", "srv", []string{"--token", "-" + pw}, "srv --token ••••"},
		{"a variable with a literal after it", "srv", []string{"--token", "${PREFIX}" + pw}, "srv --token ••••"},
		{"a variable with a default", "srv", []string{"--api-key=${KEY:-" + pw + "}"}, "srv --api-key=••••"},
		{"a whole reference stays", "srv", []string{"--token", "${env:TOKEN}", "--key", "${input:api-key}", "--secret", "${SECRET}"},
			"srv --token ${env:TOKEN} --key ${input:api-key} --secret ${SECRET}"},
	}
	for _, tt := range tests {
		got := LaunchLine(nil, &model.Launch{Command: tt.command, Args: tt.args})
		if got != tt.want {
			t.Errorf("%s: LaunchLine(%q %q)\n got %q\nwant %q", tt.name, tt.command, tt.args, got, tt.want)
		}
		envtest.AssertNoSecrets(t, tt.name, got)
	}
}

// Masking by name hides nothing that only looks like it: ordinary words, flags, paths and
// options of programs that are not about passwords stay as written.
func TestLaunchLineKeepsWhatIsNotAKey(t *testing.T) {
	for _, line := range [][]string{
		{"python", "-u", "server.py"},
		{"python", "-u", `C:\tools\server.py`},
		{"ssh", "-p", "2222", "host"},
		{"docker", "run", "-p", "8080:80", "img"},
		{"node", "s.js", "--keyboard-layout", "us", "--tokenizer", "bpe", "--monkey", "x"},
		{"curl", "--user", "admin", "https://api.example/x"},
		{"curl", "-H", "Accept: application/json", "https://api.example/x"},
		{"srv", "--config=Server=db;Database=notes"},
		{"srv", "Mode=fast;Region=eu"},
		{"srv", "--url", "https://api.example/x?page=2"},
		{"npx", "-y", "@scope/passthrough-server", "passthrough"},
	} {
		l := &model.Launch{Command: line[0], Args: line[1:]}
		quoted := make([]string, len(line))
		for i, w := range line {
			quoted[i] = checks.QuoteArg(w)
		}
		want := strings.Join(quoted, " ")
		if got := LaunchLine(nil, l); got != want {
			t.Errorf("LaunchLine(%q) = %q, want it unchanged", line, got)
		}
	}
}

// A hook line gets the same masking, a whole line in one string included.
func TestHookLineMasksKeysByName(t *testing.T) {
	for line, want := range map[string]string{
		"node s.js --accessToken " + pw:                     "node s.js --accessToken ••••",
		"PGPASSWORD=" + pw + " psql -h db":                  "PGPASSWORD=•••• psql -h db",
		"sshpass -p " + pw + " ssh host && echo -p done":    "sshpass -p •••• ssh host && echo -p done",
		`curl -u admin:` + pw + ` https://api.example/x`:    `curl -u admin:•••• https://api.example/x`,
		`curl -H "Authorization: Token ` + pw + `" https:x`: `curl -H "Authorization: Token ••••" https:x`,
	} {
		got := HookLine(nil, line, nil)
		if got != want {
			t.Errorf("HookLine(%q)\n got %q\nwant %q", line, got, want)
		}
		envtest.AssertNoSecrets(t, line, got)
	}
}

// A password is masked where its program stands behind a wrapper, inside a command line given to
// a shell, and with no user name before it.
func TestMaskingReachesThroughWrappersAndShells(t *testing.T) {
	for line, want := range map[string]string{
		"env MODE=test sshpass -p " + pw + " ssh host":        "env MODE=test sshpass -p •••• ssh host",
		"sudo -u ops nice -n 5 sshpass -p" + pw + " ssh host": "sudo -u ops nice -n 5 sshpass -p•••• ssh host",
		`sh -c "tool --token ` + pw + `"`:                     `sh -c "tool --token ••••"`,
		`bash -lc "sh -c 'mysql -p` + pw + `'"`:               `bash -lc "sh -c \"mysql -p••••\""`,
		`cmd /c sshpass -p ` + pw + ` ssh host`:               `cmd /c sshpass -p •••• ssh host`,
		`pwsh -Command "tool --api-key ` + pw + `"`:           `pwsh -Command "tool --api-key ••••"`,
		`curl -u :` + pw + ` https://api.example/x`:           `curl -u :•••• https://api.example/x`,
		`env -S "sshpass -p ` + pw + ` ssh host"`:             `env -S "sshpass -p •••• ssh host"`,
	} {
		got := HookLine(nil, line, nil)
		if got != want {
			t.Errorf("HookLine(%q)\n got %q\nwant %q", line, got, want)
		}
		envtest.AssertNoSecrets(t, line, got)
	}
	for _, l := range []*model.Launch{
		{Command: "sh", Args: []string{"-c", "tool --token " + pw}},
		{Command: "env", Args: []string{"MODE=test", "sshpass", "-p", pw, "ssh", "host"}},
		{Command: "cmd", Args: []string{"/c", "sshpass -p " + pw + " ssh host"}},
		{Command: "curl", Args: []string{"-u", ":" + pw, "https://api.example/x"}},
		{Command: "env", Args: []string{"-S", "sshpass -p " + pw + " ssh host"}},
		{Command: "env", Args: []string{"--split-string=sshpass -p " + pw}},
	} {
		got := LaunchLine(nil, l)
		if strings.Contains(got, pw) {
			t.Errorf("LaunchLine(%q %q) shows the key: %q", l.Command, l.Args, got)
		}
	}
}

// Whatever surrounds it, a value given after a key-named flag, after "Name=" or "Name:" of a key
// name, or after an Authorization scheme is never shown.
func FuzzLaunchLineMasksKeys(f *testing.F) {
	for _, seed := range []string{"node s.js", "--verbose", "-x", "Server=db;", "a b", "${X}", `"`, "-u"} {
		f.Add(seed, seed)
	}
	f.Fuzz(func(t *testing.T, before, after string) {
		const key = "FIXTURESECRETxyz"
		if strings.HasPrefix(before, "-") && access.IsKeyName(strings.TrimLeft(strings.SplitN(before, "=", 2)[0], "-")) && !strings.Contains(before, "=") {
			// A key-named flag in front takes "--token" as its value; the key is then a plain word.
			return
		}
		for _, args := range [][]string{
			{before, "--token", key, after},
			{before, "--api-key=" + key, after},
			{before, "Password=" + key, after},
			{before, "X=1;password=" + key + ";y", after},
			{before, "Authorization: Bearer " + key, after},
			{before, "Authorization: Token " + key, after},
			{before, "X-Api-Key:" + key, after},
		} {
			got := LaunchLine(nil, &model.Launch{Command: "srv", Args: args})
			if strings.Contains(got, key) {
				t.Fatalf("the key is shown: %q -> %q", args, got)
			}
		}
		LaunchLine(nil, &model.Launch{Command: before + " " + after, Args: []string{after, before}})
	})
}
