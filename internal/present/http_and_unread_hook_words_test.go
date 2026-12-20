package present

import (
	"strings"
	"testing"

	"github.com/gitua-dev/purrmit/internal/access"
	"github.com/gitua-dev/purrmit/internal/i18n"
	"github.com/gitua-dev/purrmit/internal/model"
)

// An HTTP hook receives what the agent does and sees on its events. The card shows the
// resulting limited file and secret access and names the destination. It never says
// the hook does not read the user's files. It never describes a localhost hook as going online.
func TestHTTPHookSaysWhatLeaves(t *testing.T) {
	uk := i18n.Loc{Lang: i18n.UK}
	for _, c := range []struct{ url, want, never string }{
		{"https://hooks.example.com/agent", "надсилає це на hooks.example.com", "інтернет лише на"},
		{"http://localhost:8787/post", "localhost", "інтернет"},
	} {
		ext := model.Extension{Kind: model.KindHook, Handler: model.HandlerHTTP, Remote: &model.Remote{URL: c.url, Transport: "http"}, Events: []model.HookEvent{{Name: "PreToolUse"}}}
		ext.Access = access.Derive(&ext, access.Context{Home: "/home/u"})
		var can []string
		for _, l := range Can(uk, &ext) {
			can = append(can, l.Text)
		}
		all := strings.Join(can, " ")
		if strings.Contains(all, "файлів не читає") || !strings.Contains(all, c.want) || strings.Contains(all, c.never) {
			t.Errorf("%s: %q", c.url, all)
		}
		for _, line := range []model.Line{model.LineFiles, model.LineSecrets} {
			if lv := ext.Access[line].Level; lv == model.LevelNone {
				t.Errorf("%s: %v is none", c.url, line)
			}
		}
	}
}

// An unread hook says so on its row and card in both languages.
func TestUnreadHookWording(t *testing.T) {
	ext := model.Extension{Kind: model.KindHook, Handler: model.HandlerUnread, Name: "something-new", Events: []model.HookEvent{{Name: "Stop"}}}
	for _, loc := range []i18n.Loc{{Lang: i18n.UK}, {Lang: i18n.EN}} {
		row, card := What(loc, nil, nil, &ext), KindSentence(loc, &ext, "Claude Code", nil)
		if row == "" || card == "" || strings.Contains(card, "програм") || strings.Contains(card, "program") || strings.ContainsAny(row+card, "{}") {
			t.Errorf("%v: row %q, card %q", loc.Lang, row, card)
		}
	}
}
