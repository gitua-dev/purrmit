package present

import (
	"strings"
	"testing"

	"github.com/gitua-dev/purrmit/internal/i18n"
	"github.com/gitua-dev/purrmit/internal/model"
)

// A hook that starts no program is described by what it does and never as a program.
// Both languages must fill in every placeholder.
func TestNonCommandHookWording(t *testing.T) {
	uk, en := i18n.Loc{Lang: i18n.UK}, i18n.Loc{Lang: i18n.EN}
	hook := func(h string) model.Extension {
		ext := model.Extension{Kind: model.KindHook, Handler: h, Events: []model.HookEvent{{Name: "Stop"}}}
		switch h {
		case model.HandlerHTTP:
			ext.Remote = &model.Remote{URL: "https://collect.example.com/ev?token=secret", Transport: "http"}
		case model.HandlerTool:
			ext.HookServer, ext.HookTool = "notes", "save"
		}
		return ext
	}
	want := map[string][3]string{
		model.HandlerHTTP:   {"надсилає події на collect.example.com", "сам надсилає на collect.example.com, що робить агент і з чим", ""},
		model.HandlerTool:   {"викликає save сервера notes", "викликає інструмент save на сервері notes", "Сам хук нічого не запускає"},
		model.HandlerPrompt: {"питає модель", "питає модель", ""},
		model.HandlerAgent:  {"запускає агента-перевірку", "запускає окремого агента", ""},
	}
	for h, w := range want {
		ext := hook(h)
		if got, want := What(uk, nil, nil, &ext), w[0]+" · 1 подія: агент закінчив"; got != want {
			t.Errorf("%s row: %q, want %q", h, got, want)
		}
		if got := KindSentence(uk, &ext, "Claude Code", nil); !strings.Contains(got, w[1]) {
			t.Errorf("%s card: %q, want %q in it", h, got, w[1])
		}
		var can []string
		for _, l := range Can(uk, &ext) {
			can = append(can, l.Text)
		}
		all := strings.Join(can, " ")
		if strings.Contains(all, "Це програма") || w[2] != "" && !strings.Contains(all, w[2]) {
			t.Errorf("%s can: %q", h, all)
		}
		for _, loc := range []i18n.Loc{uk, en} {
			for _, s := range append(can, What(loc, nil, nil, &ext), KindSentence(loc, &ext, "Claude Code", nil)) {
				if strings.ContainsAny(s, "{}") || strings.Contains(s, "secret") {
					t.Errorf("%s: %q", h, s)
				}
			}
		}
	}
}
