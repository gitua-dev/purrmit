package checks_test

import (
	"slices"
	"testing"

	"github.com/gitua-dev/purrmit/internal/env/envtest"
	"github.com/gitua-dev/purrmit/internal/inventory"
	"github.com/gitua-dev/purrmit/internal/model"
)

func TestKeyArgumentsCountAsKeys(t *testing.T) {
	const token = "ghp_FIXTURESECRET0123456789abcdefXYZ"
	const random = "FIXTURE-SECRET-q9X2vLm4Tz8Rb1Kc7Wp3"
	local := func(args ...string) model.Extension {
		return model.Extension{Kind: model.KindLocalServer, Launch: &model.Launch{Command: "weather-cli", Args: args}}
	}
	for _, tc := range []struct {
		name  string
		ext   model.Extension
		level model.Level
		keys  []string
	}{
		{"a flag and its value", local("--api-key", random), model.LevelLimited, []string{"api-key"}},
		{"a flag with =", local("--api-key=" + random), model.LevelLimited, []string{"api-key"}},
		{"a variable given to a flag", local("--api-key", "${API_KEY}"), model.LevelLimited, []string{"api-key"}},
		{"a variable in a flag with =", local("--token=${env:NOTES_TOKEN}"), model.LevelLimited, []string{"token"}},
		{"a variable in a header", local("--header", "Authorization: Bearer ${API_TOKEN}"), model.LevelLimited, []string{"Authorization"}},
		{"a token under no key name", local("--org", token), model.LevelLimited, []string{"org"}},
		{"a bare token", local(token), model.LevelLimited, []string{"weather-cli"}},
		{"a setting", local("--log-level", "debug"), model.LevelNone, nil},
		{"a key file", local("--key-file", "${HOME}/key.pem"), model.LevelNone, nil},
		{"a key folder", local("--key-file", "/etc/ssl/key.pem"), model.LevelNone, nil},
		{"a short value under a key flag", local("--api-key", "hunter2"), model.LevelLimited, []string{"api-key"}},
		{"a password in a remote address", model.Extension{Kind: model.KindRemoteServer,
			Remote: &model.Remote{URL: "https://user:" + random + "@mcp.example.com/mcp", Transport: "http"}}, model.LevelLimited, []string{"URL"}},
		{"beside a variable of the settings", model.Extension{Kind: model.KindLocalServer, Launch: &model.Launch{Command: "weather-cli",
			Args: []string{"--api-key", random}, Env: []model.EnvVar{{Name: "NOTES_TOKEN"}, {Name: "CACHE_DIR"}}}},
			model.LevelLimited, []string{"NOTES_TOKEN", "api-key"}},
	} {
		e := envtest.Home(t, "claude-code-empty")
		ext := tc.ext
		inventory.Examine(e, &ext)
		got := ext.Access[model.LineSecrets]
		if got.Level != tc.level || !slices.Equal(got.Detail.Values, tc.keys) {
			t.Errorf("%s: %+v, want level %v, keys %v", tc.name, got, tc.level, tc.keys)
		}
		if tc.level == model.LevelLimited && got.Detail.Kind != model.DetailKeys {
			t.Errorf("%s: detail kind %v", tc.name, got.Detail.Kind)
		}
		for _, v := range got.Detail.Values {
			envtest.AssertNoSecrets(t, tc.name, v)
		}
	}
}

// The server of the fixture that the card calls "a key in plain text" says it gets that key.
func TestKeyArgumentOfAnInstalledServer(t *testing.T) {
	inv := inventory.Load(envtest.Home(t, "claude-code-basic"))
	for _, app := range inv.Present() {
		for _, ext := range app.Extensions {
			if ext.Name != "local-weather" {
				continue
			}
			reported := slices.ContainsFunc(ext.Findings, func(f model.Finding) bool { return f.Params["name"] == "api-key" })
			got := ext.Access[model.LineSecrets]
			if !reported || got.Level != model.LevelLimited || !slices.Equal(got.Detail.Values, []string{"api-key"}) {
				t.Errorf("reported %v, keys %+v", reported, got)
			}
			return
		}
	}
	t.Fatal("no local-weather in the fixture")
}
