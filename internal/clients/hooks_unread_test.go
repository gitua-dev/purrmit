package clients

import (
	"testing"

	"github.com/gitua-dev/purrmit/internal/env/envtest"
	"github.com/gitua-dev/purrmit/internal/model"
)

// A handler purrmit cannot read (a type it does not know, an HTTP handler
// with no address or one without a host) was dropped in silence from the app's own settings, or
// became a row that sends "на ?". Each is now a record of its own that says it was not read;
// in a plugin the plugin says so, so no such record is made
// there.
func TestHandlersNotReadAreRecords(t *testing.T) {
	e := envtest.Home(t, "empty")
	writeHomeFile(t, e.Home, ".claude/settings.json", `{"hooks": {
	  "PreToolUse": [{"matcher": "*", "hooks": [
	    {"type": "something-new", "x": 1},
	    {"type": "http", "url": "not a url"},
	    {"type": "http"},
	    {"type": "command"},
	    {"command": "node a.js"},
	    {"type": "http", "url": "https://hooks.example.com/a"},
	    {"type": "http", "url": "https://${HOOK_HOST}/a"}]}],
	  "Stop": [{"hooks": [{"type": "something-new"}]}]}}`)
	hooks := hooksOf(DiscoverOne(e, claudeCode()))
	unread := map[string]model.Extension{}
	for name, h := range hooks {
		if h.Handler == model.HandlerUnread {
			unread[name] = h
		}
	}
	// One record per type as written: something-new (two events), http, command, and one with no
	// type.
	if len(unread) != 4 {
		t.Fatalf("%d records not read, want 4: %v", len(unread), hooks)
	}
	if h := unread["something-new"]; len(h.Events) != 2 || h.Remote != nil || h.Launch != nil {
		t.Errorf("unknown type: %+v", h)
	}
	// An address built from a variable has a host part all the same: it is read.
	if h, ok := hooks["${HOOK_HOST}"]; !ok || h.Handler != model.HandlerHTTP {
		t.Errorf("an address built from a variable: %v", hooks)
	}
	for name, h := range hooks {
		if h.Handler == model.HandlerHTTP && (h.Remote == nil || h.Remote.Authority() == "") {
			t.Errorf("an http record without a host: %s %+v", name, h)
		}
	}
	if _, ok := hooks["hooks.example.com"]; !ok {
		t.Errorf("the readable http hook is gone: %v", hooks)
	}
}
