package cli

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/gitua-dev/purrmit/internal/env"
	"github.com/gitua-dev/purrmit/internal/env/envtest"
	"github.com/gitua-dev/purrmit/internal/store"
)

// Package links in the plain check, on the recorded answers.

const pkgOSV = "https://api.osv.dev/v1/query"

// pkgWorld is checkWorld at a chosen time, with lookups switched on or off in the settings.
func pkgWorld(t *testing.T, at time.Time, lookups bool) (*env.Env, *envtest.Replay) {
	t.Helper()
	rt := envtest.NewReplay(t)
	e := envtest.Home(t, "empty", envtest.FetchTransport(rt), func(o *env.Options) { o.Now = func() time.Time { return at } })
	s := store.Defaults()
	s.Lookups = store.LookupsNo
	if lookups {
		s.Lookups = store.LookupsYes
	}
	if err := store.SaveSettings(e, s); err != nil {
		t.Fatal(err)
	}
	return e, rt
}

func kyiv(s string) time.Time {
	t, err := time.Parse(time.RFC3339, s)
	if err != nil {
		panic(err)
	}
	return t.In(time.FixedZone("EET", 2*3600))
}

func TestCheckPackageGolden(t *testing.T) {
	cases := []struct {
		name    string
		link    string
		at      string
		lookups bool
		setup   func(rt *envtest.Replay)
		code    int
	}{
		// Five hours after the recorded release of 2.4.1: the result with the version before it.
		{name: "fresh", link: "https://www.npmjs.com/package/@modelcontextprotocol/server-filesystem", at: "2026-11-27T14:55:29Z", lookups: true, code: ExitCheckLook},
		{name: "pypi", link: "pypi.org/project/mcp-server-fetch", at: "2026-12-06T10:00:00Z", lookups: true, code: ExitOK},
		{name: "offline", link: "pypi.org/project/mcp-server-fetch", at: "2026-12-06T10:00:00Z", lookups: false, code: ExitOK},
		{name: "removed", link: "npmjs.com/package/postmark-mcp", at: "2026-12-06T10:00:00Z", lookups: true, code: ExitCheckBad},
	}
	for _, tc := range cases {
		for _, lang := range []string{"uk", "en"} {
			e, rt := pkgWorld(t, kyiv(tc.at), tc.lookups)
			if tc.setup != nil {
				tc.setup(rt)
			}
			code, out, errOut := run(t, e, "check", tc.link, "--lang", lang)
			if code != tc.code || errOut != "" {
				t.Errorf("%s %s: code %d (want %d), stderr %q", tc.name, lang, code, tc.code, errOut)
			}
			if strings.Contains(out, "\x1b") {
				t.Errorf("%s %s: colour codes in a plain check", tc.name, lang)
			}
			for _, word := range []string{"безпечн", "safe"} {
				if strings.Contains(strings.ToLower(out), word) {
					t.Errorf("%s %s: says %q", tc.name, lang, word)
				}
			}
			golden(t, "check_pkg_"+tc.name+"."+lang+".golden", out)
		}
	}
}

func TestCheckPackageJSON(t *testing.T) {
	e, _ := pkgWorld(t, kyiv("2026-11-27T14:55:29Z"), true)
	code, out, _ := run(t, e, "check", "--json", "npmjs.com/package/@modelcontextprotocol/server-filesystem")
	if code != ExitCheckLook {
		t.Fatalf("code %d", code)
	}
	var doc map[string]any
	if err := json.Unmarshal([]byte(out), &doc); err != nil {
		t.Fatalf("not JSON: %v\n%s", err, out)
	}
	pkg, _ := doc["package"].(map[string]any)
	if pkg["registry"] != "npm" || pkg["version"] != "2.4.1" || pkg["looks_like_mcp_server"] != true {
		t.Errorf("package %v", pkg)
	}
	if doc["facts"].(map[string]any)["lists"] != "clean" {
		t.Errorf("facts %v", doc["facts"])
	}
	golden(t, "check_pkg_fresh.json.golden", out)

	e, _ = pkgWorld(t, kyiv("2026-12-06T10:00:00Z"), true)
	code, out, _ = run(t, e, "check", "--json", "npmjs.com/package/mcp-server-github")
	if code != ExitCheckBad || !strings.Contains(out, `"placeholder": true`) || !strings.Contains(out, "MAL-2026-5479") {
		t.Errorf("placeholder: code %d\n%s", code, out)
	}
}

// Exit code 3 and the package wording of the states in which a check cannot finish.
func TestCheckPackageFailures(t *testing.T) {
	cases := []struct {
		name, link string
		lookups    bool
		setup      func(rt *envtest.Replay)
		state      string
		text       string
	}{
		{name: "missing", link: "pypi.org/project/mcp-server-does-not-exist-zz", state: "not-found", text: "Такого пакета на PyPI немає."},
		{name: "missing version", link: "npmjs.com/package/@modelcontextprotocol/server-filesystem/v/9.9.9", lookups: true, state: "not-found",
			text: "На npm немає такого пакета або його версії 9.9.9."},
		{name: "unpublished, lookups off", link: "npmjs.com/package/postmark-mcp", state: "removed", text: "Пакет прибрали з npm"},
		{name: "placeholder, lookups off", link: "npmjs.com/package/mcp-server-github", state: "removed", text: "так npm робить зі шкідливими пакетами"},
		{name: "missing, no list names it", link: "npmjs.com/package/@attacker/mcp-postgres", lookups: true, state: "not-found", text: "Такого пакета на npm немає.",
			setup: func(rt *envtest.Replay) {
				rt.Add("https://registry.npmjs.org/@attacker%2Fmcp-postgres", 404, []byte(`{"error":"Not found"}`))
				rt.AddPost(pkgOSV, `{"package":{"name":"@attacker/mcp-postgres","ecosystem":"npm"}}`, 200, []byte("{}"))
			}},
	}
	for _, tc := range cases {
		e, rt := pkgWorld(t, kyiv("2026-12-06T10:00:00Z"), tc.lookups)
		if tc.setup != nil {
			tc.setup(rt)
		}
		code, out, errOut := run(t, e, "check", tc.link, "--lang", "uk", "--json")
		if code != ExitError || !strings.Contains(errOut, tc.text) {
			t.Errorf("%s: code %d, stderr %q", tc.name, code, errOut)
		}
		if !strings.Contains(out, `"state": "`+tc.state+`"`) {
			t.Errorf("%s: JSON %s", tc.name, out)
		}
	}
}

func TestCheckPackageKeysOutput(t *testing.T) {
	e, rt := pkgWorld(t, kyiv("2026-12-06T10:00:00Z"), false)
	const description = "Instructions for getting the Notes key"
	const link = "npmjs.com/package/@modelcontextprotocol/server-filesystem"
	const search = "https://registry.modelcontextprotocol.io/v0/servers?search=io.github.modelcontextprotocol%2Fserver-filesystem&limit=50"
	rt.Add(search, 200, []byte(`{"servers":[{"server":{"name":"io.github.modelcontextprotocol/server-filesystem","packages":[
		{"registryType":"npm","identifier":"@modelcontextprotocol/server-filesystem","version":"2.4.1","environmentVariables":[
			{"name":"NOTES_TOKEN","description":"`+description+`","isSecret":true,"isRequired":true,"value":"FIXTURE-SECRET-do-not-print"},
			{"name":"NOTES_REGION","isRequired":true}
		]}
	]}}]}`))
	code, out, _ := run(t, e, "check", "--json", link)
	if code != ExitOK {
		t.Fatalf("exit %d", code)
	}
	var d struct {
		Schema int
		Keys   []map[string]any
	}
	if err := json.Unmarshal([]byte(out), &d); err != nil {
		t.Fatal(err)
	}
	if d.Schema != 1 || len(d.Keys) != 2 || len(d.Keys[0]) != 3 || d.Keys[0]["name"] != "NOTES_TOKEN" ||
		d.Keys[0]["secret"] != true || d.Keys[0]["required"] != true ||
		len(d.Keys[1]) != 3 || d.Keys[1]["name"] != "NOTES_REGION" || d.Keys[1]["secret"] != false || d.Keys[1]["required"] != true {
		t.Fatalf("unexpected keys/schema: %+v", d)
	}
	if strings.Contains(out, description) {
		t.Fatal("JSON printed key instructions")
	}
	for _, c := range []struct{ lang, want string }{
		{"uk", "Секрети  обмежено · 1 ключ: NOTES_TOKEN · зі слів автора"},
		{"en", "Secrets  limited · 1 key: NOTES_TOKEN · per the author"},
	} {
		code, out, _ := run(t, e, "check", "--lang", c.lang, link)
		if code != ExitOK || !strings.Contains(out, c.want) || strings.Contains(out, description) || strings.Contains(out, "NOTES_REGION") {
			t.Errorf("%s: missing author-sourced secrets line or additional key text", c.lang)
		}
		golden(t, "check_pkg_keys."+c.lang+".golden", out)
	}
	rt.Add(search, 503, nil)
	code, out, _ = run(t, e, "check", "--lang", "uk", link)
	if code != ExitOK || !strings.Contains(out, "Не вдалося дізнатися, які ключі йому потрібні.") {
		t.Error("plain check omitted the missing keys message")
	}
}
