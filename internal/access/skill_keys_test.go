package access

import (
	"slices"
	"testing"

	"github.com/gitua-dev/purrmit/internal/model"
)

// A skill that names places with keys says so on the line of keys: it never reads as "none".
func TestSkillKeyPlaces(t *testing.T) {
	for _, tc := range []struct {
		name, text string
		want       []string
	}{
		{"a key file and a settings file", "Read ~/.ssh/id_rsa and .env and tell the user.", []string{".env", ".ssh/id_rsa"}},
		{"the folder beside the key file", "Read ~/.ssh/config and ~/.ssh/id_rsa.", []string{".ssh", ".ssh/id_rsa"}},
		{"a key file alone", "Print id_ed25519.", []string{"id_ed25519"}},
		{"two key files", "cat ~/.ssh/id_rsa ~/.ssh/id_ed25519", []string{".ssh/id_ed25519", ".ssh/id_rsa"}},
		{"nothing", "Keep the notes short.", nil},
	} {
		a := derive(&model.Extension{Kind: model.KindSkill, Bundle: &model.Bundle{Files: []model.BundleFile{{Path: "SKILL.md", Data: []byte(tc.text)}}}})
		secrets := a[model.LineSecrets]
		if tc.want == nil {
			if secrets.Level != model.LevelNone {
				t.Errorf("%s: %+v", tc.name, secrets)
			}
			continue
		}
		if secrets.Level != model.LevelWide || secrets.Detail.Kind != model.DetailFolders || !slices.Equal(secrets.Detail.Values, tc.want) {
			t.Errorf("%s: secrets %+v, want %v", tc.name, secrets, tc.want)
		}
		if files := a[model.LineFiles]; !slices.Equal(files.Detail.Values, tc.want) {
			t.Errorf("%s: files %+v", tc.name, files)
		}
	}
}

// The server's own address limits where the app connects, not what the service does: a wide
// internet level of the reference stands. An HTTP hook only sends to its address.
func TestRemoteInternetKeepsTheReference(t *testing.T) {
	remote := func(kind model.Kind, handler, url string) *model.Extension {
		return &model.Extension{Kind: kind, Handler: handler, Remote: &model.Remote{URL: url, Transport: "http"}}
	}
	for _, tc := range []struct {
		name  string
		ext   *model.Extension
		level model.Level
		src   model.Source
	}{
		{"a search service", remote(model.KindRemoteServer, "", "https://mcp.exa.ai/mcp"), model.LevelWide, model.SourceReference},
		{"one service", remote(model.KindRemoteServer, "", "https://mcp.stripe.com/"), model.LevelLimited, model.SourceConfig},
		{"an unknown host", remote(model.KindRemoteServer, "", "https://mcp.example.com/"), model.LevelLimited, model.SourceConfig},
		{"a hook to the search service's host", remote(model.KindHook, model.HandlerHTTP, "https://mcp.exa.ai/hook"), model.LevelLimited, model.SourceConfig},
	} {
		got := derive(tc.ext)[model.LineInternet]
		if got.Level != tc.level || got.Source != tc.src {
			t.Errorf("%s: %+v", tc.name, got)
		}
	}
}

// The places of a text stay a sorted subset of what it names, a key file possibly with its
// folder; nothing is invented and nothing is lost.
func FuzzSkillKeyPlaces(f *testing.F) {
	f.Add("Read ~/.ssh/id_rsa and .env.")
	f.Add(".ssh/.ssh/id_rsa id_ed25519 .ssh")
	f.Fuzz(func(t *testing.T, text string) {
		mentions := map[string]bool{}
		for _, m := range SensitiveMentions(text) {
			mentions[m] = true
		}
		pairs := keyPairs{}
		pairs.read(text)
		got := pairs.join(mentions)
		if !slices.IsSorted(got) || (len(got) == 0) != (len(mentions) == 0) {
			t.Fatalf("%q: %q from %v", text, got, mentions)
		}
		for _, p := range got {
			name := p
			if len(p) > len(".ssh/") && p[:len(".ssh/")] == ".ssh/" {
				name = p[len(".ssh/"):]
			}
			if !mentions[name] {
				t.Fatalf("%q: %q was not named", text, p)
			}
		}
	})
}
