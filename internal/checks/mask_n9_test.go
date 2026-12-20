package checks

import (
	"strings"
	"testing"

	"github.com/gitua-dev/purrmit/internal/access"
	"github.com/gitua-dev/purrmit/internal/env/envtest"
	"github.com/gitua-dev/purrmit/internal/model"
)

// A value given for a key is masked to its end, whatever it holds (a comma, a semicolon, an
// ampersand, a space, a line break) and however the key is named before it: a header with any
// scheme, a bare key word, a PowerShell scope, a value that starts with "-", a value over
// several lines, a label in Markdown, a table row, an XML element, a subscript.
func TestKeyValuesAreMaskedToTheirEnd(t *testing.T) {
	const v = "FIXTURE-SECRET-n9k001z"
	for _, line := range []string{
		`tool --config {"token":"a,` + v + `"}`,
		`tool --config '{"token":"a;` + v + `"}'`,
		`tool --config '{"token":"a&` + v + `"}'`,
		`tool --conn "Password=p,` + v + `;"`,
		`curl -H "Authorization: Api-Key ` + v + `" https://x.example`,
		`curl -H "X-Api-Key: a ` + v + `" https://x.example`,
		`$env:API_KEY = '-` + v + `'; tool`,
		`setx API_KEY -` + v,
		`$env:API_KEY += '` + v + `'`,
		`$global:API_KEY='` + v + `'`,
		`$script:API_KEY = '` + v + `'`,
		"export API_KEY=\"one\n" + v + "\"",
		"$env:API_KEY = @'\n" + v + "\n'@",
		"tool --token `\n" + v,
		`aws configure set aws_secret_access_key ` + v,
		`git config user.password ` + v,
		`tool password ` + v,
		`mariadb -uroot -p` + v + ` shop -e 'select 1'`,
		`rar x -p` + v + ` a.rar`,
	} {
		envtest.AssertNoSecrets(t, "hook line "+line, MaskHookLine(line, nil))
		envtest.AssertNoSecrets(t, "text "+line, MaskText(line))
		envtest.AssertNoSecrets(t, "role of "+line, HookLineHidesKey(line, nil))
	}
	for _, text := range []string{
		"Authorization: Splunk " + v,
		"**Token:** " + v,
		"password: two " + v,
		"Cookie: theme=dark; sid=" + v,
		"Bearer " + v,
		"| token | " + v + " |",
		"machine api.example.com login me password " + v,
		"<password>" + v + "</password>",
		"'token' => '" + v + "'",
		`os.environ["API_KEY"] = "` + v + `"`,
	} {
		envtest.AssertNoSecrets(t, "text "+text, MaskText(text))
	}
}

// The finding about a key names the option or the variable, never a piece of the value written
// straight after a short option.
func TestKeyFindingNeverNamesTheValue(t *testing.T) {
	for line, want := range map[string]string{
		"mariadb -uroot -pShop-Secret-9305 shop -e 'select 1'": "p",
		"rar x -pMyToken42 a.rar":                              "p",
		"tool -Token FIXTURE-SECRET-n9k002z":                   "Token",
		"tool -ApiKey FIXTURE-SECRET-n9k003z":                  "ApiKey",
	} {
		got := HookLineHidesKey(line, nil)
		if got != want {
			t.Errorf("%q: role %q, want %q", line, got, want)
		}
		if shown := MaskHookLine(line, nil); strings.Contains(shown, "Shop-Secret") || strings.Contains(shown, "MyToken42") || strings.Contains(shown, "n9k00") {
			t.Errorf("%q shown as %q", line, shown)
		}
	}
}

// A key pair masked inside an argument is a key written in plain text, as on the line itself.
func TestKeyPairInsideAnArgumentIsAFinding(t *testing.T) {
	l := model.Launch{Command: "tool", Args: []string{"--config", `{"token":"one FIXTURE-SECRET-n9k004z"}`}}
	found := false
	for _, f := range Run(&model.Extension{Kind: model.KindLocalServer, Launch: &l}, Context{}) {
		if f.ID == SecretPlaintext {
			found = true
			envtest.AssertNoSecrets(t, "finding", f.Params[ParamName])
		}
	}
	if !found {
		t.Error("a key pair inside an argument raised no finding")
	}
}

// Plain lines stay as they are.
func TestPlainLinesStayAfterTheKeyRules(t *testing.T) {
	for _, line := range []string{
		`node "my hook.js" --quiet`,
		`echo "done: all fine"`,
		`npm run lint -- --fix`,
		`docker run -p 8080:80 nginx`,
		`git config user.name me`,
		`printf 'don''t stop'`,
		`env npm_config_loglevel=silent npx -y some-srv@1.0.0`,
	} {
		if got := MaskHookLine(line, nil); got != line {
			t.Errorf("%s changed to %s", line, got)
		}
	}
}

// A value shown beside a launch (a folder, a script) that comes from a word the masker hides in
// its place on the line is masked too; a file named after a key is masked by its parts.
func TestDerivedValuesAreMasked(t *testing.T) {
	const v = "FIXTURE-SECRET-n9k005z"
	ext := &model.Extension{Kind: model.KindLocalServer, Launch: &model.Launch{
		Command: "npx", Args: []string{"-y", "@modelcontextprotocol/server-filesystem", "-u", "me:/tmp/" + v, "/home/me/notes"},
	}}
	ext.Access = access.Derive(ext, access.Context{Home: "/home/me"})
	MaskDerived(ext)
	for _, al := range ext.Access {
		for _, value := range al.Detail.Values {
			envtest.AssertNoSecrets(t, "a value of an access line", value)
		}
	}
	envtest.AssertNoSecrets(t, "a script", MaskValue("scripts/token="+v+".sh"))
	if got := MaskValue("/home/me/notes"); got != "/home/me/notes" {
		t.Errorf("a plain folder shown as %q", got)
	}
}

// The masker reads text anyone may have written: it never panics, never adds a line, and keeps
// a line without a key word or a quote as it is.
func FuzzMaskText(f *testing.F) {
	for _, s := range []string{"export API_KEY=\"one\ntwo\"", "$env:K = @'\nx\n'@", "| token | v |", "<password>v</password>", "tool --token `\nv", "a 'b\nc"} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, s string) {
		got := MaskText(s)
		if strings.Count(got, "\n") > strings.Count(s, "\n") {
			t.Errorf("lines added: %q -> %q", s, got)
		}
		MaskHookLine(s, nil)
		HookLineHidesKey(s, nil)
	})
}
