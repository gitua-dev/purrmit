package present

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/gitua-dev/purrmit/internal/access"
	"github.com/gitua-dev/purrmit/internal/check"
	"github.com/gitua-dev/purrmit/internal/checks"
	"github.com/gitua-dev/purrmit/internal/env/envtest"
	"github.com/gitua-dev/purrmit/internal/i18n"
	"github.com/gitua-dev/purrmit/internal/model"
)

func TestCheckListsOffWording(t *testing.T) {
	r := &check.Report{Lists: check.ListsOff}
	for _, tc := range []struct {
		loc         i18n.Loc
		label       string
		status, how string
	}{
		{uk, "Списки", "онлайн-перевірка вимкнена", "Щоб увімкнути онлайн-перевірку, відкрий Налаштування › Онлайн-перевірка пакетів."},
		{en, "Lists", "the online check is off", "To turn the online check on, open Settings › Online check of packages."},
	} {
		rows := CheckRows(tc.loc, r, time.Time{})
		i := slices.IndexFunc(rows, func(row CheckRow) bool { return row.Label == tc.label })
		if i < 0 || rows[i].Verdict != model.VerdictNone || !slices.Equal(rows[i].Lines, []string{tc.status, tc.how}) {
			t.Errorf("%v: rows %+v", tc.loc, rows)
		}
	}
}

func TestRemovedPackageListsOffWording(t *testing.T) {
	f := &check.Failure{State: check.StateRemoved, Registry: "npm"}
	for _, tc := range []struct {
		loc  i18n.Loc
		hint string
	}{
		{uk, "Онлайн-перевірка вимкнена. Увімкни її й повтори перевірку, щоб з'ясувати, чи цей пакет є в базах шкідливих."},
		{en, "List lookups are off. Turn them on and run the check again to see whether public lists name this package as malicious."},
	} {
		for _, placeholder := range []bool{false, true} {
			f.Placeholder, f.ListsOff = placeholder, false
			base := CheckFailure(tc.loc, f, time.Time{})
			f.ListsOff = true
			withHint := CheckFailure(tc.loc, f, time.Time{})
			if len(base) != 1 || !slices.Equal(withHint, []string{base[0], tc.hint}) {
				t.Errorf("%v placeholder=%t: %q / %q", tc.loc, placeholder, base, withHint)
			}
		}
	}
}

func TestLocalSkillCheckTitle(t *testing.T) {
	e := envtest.Home(t, "claude-code-relocated")
	r, err := check.Run(t.Context(), e, "~/cfg/skills/summarize-changes", check.Options{})
	if err != nil {
		t.Fatal(err)
	}
	// This real fixture has no name. Its folder is the fallback.
	if got := CheckWhat(uk, r)[0]; !strings.HasPrefix(got, "summarize-changes ·") {
		t.Errorf("fallback: %q", got)
	}
	// TestLocalFolder in internal/check covers extracting a different title from disk.
	r.SkillTitle = "summarize"
	for _, tc := range []struct {
		loc    i18n.Loc
		prefix string
	}{
		{uk, "summarize (папка summarize-changes) ·"},
		{en, "summarize (folder summarize-changes) ·"},
	} {
		if got := CheckWhat(tc.loc, r)[0]; !strings.HasPrefix(got, tc.prefix) {
			t.Errorf("%v: %q", tc.loc, got)
		}
	}
}

func TestPackageFilesAndRuntime(t *testing.T) {
	r := &check.Report{Package: &check.Package{LooksLikeServer: true}, FilesRead: 15, Ext: model.Extension{Kind: model.KindLocalServer}}
	for _, tc := range []struct {
		loc                            i18n.Loc
		read, cut, runtime, oldRuntime string
	}{
		{uk, "Прочитав 15 файлів пакета.", "Досягнуто ліміту читання.", "під час роботи", "не бачу її коду"},
		{en, "Read 15 files from the package.", "Reached the read limit.", "Without running the program", "cannot see its code"},
	} {
		r.Truncated = false
		verdict := CheckVerdict(tc.loc, r)
		what := strings.Join(CheckWhat(tc.loc, r), " ")
		r.Truncated = true
		cut := CheckVerdict(tc.loc, r)
		if !strings.Contains(verdict, tc.read) || !strings.Contains(cut, tc.cut) ||
			!strings.Contains(what, tc.runtime) || strings.Contains(what, tc.oldRuntime) {
			t.Errorf("%v: %q / %q / %q", tc.loc, verdict, cut, what)
		}
	}
}

func TestPackageReleaseAge(t *testing.T) {
	for _, tc := range []struct {
		hours  int
		uk, en string
	}{
		{1, "1 година", "1 hour"},
		{23, "23 години", "23 hours"},
		{71, "71 година", "71 hours"},
		{72, "3 дні", "3 days"},
		{240, "10 днів", "10 days"},
	} {
		d := time.Duration(tc.hours) * time.Hour
		if a, b := AgeOf(uk, d), AgeOf(en, d); a != tc.uk || b != tc.en {
			t.Errorf("%d hours: %q / %q", tc.hours, a, b)
		}
	}
}

func TestNonCommandHookEvents(t *testing.T) {
	for _, handler := range []string{model.HandlerHTTP, model.HandlerTool, model.HandlerPrompt, model.HandlerAgent} {
		ext := model.Extension{
			Kind: model.KindHook, Handler: handler, Remote: &model.Remote{URL: "https://example.org"},
			HookTool: "lookup", HookServer: "notes",
		}
		for _, loc := range []i18n.Loc{uk, en} {
			ext.Events = nil
			action := What(loc, nil, nil, &ext)
			ext.Events = []model.HookEvent{{Name: "PreToolUse"}, {Name: "PostToolUse"}}
			want := action + " · " + HookEvents(loc, ext.Events)
			if got := What(loc, nil, nil, &ext); action == "" || got != want {
				t.Errorf("%s %v: got %q, want %q", handler, loc, got, want)
			}
		}
	}
}

func TestHTTPHookCardLines(t *testing.T) {
	for _, tc := range []struct {
		url   string
		local bool
	}{
		{"http://localhost:8787/post", true}, {"http://192.168.1.1/post", true},
		{"https://hooks.example.com/post", false}, {"https://${HOOK_HOST}/post", false},
	} {
		ext := model.Extension{Kind: model.KindHook, Handler: model.HandlerHTTP, Remote: &model.Remote{URL: tc.url}}
		ext.Access = access.Derive(&ext, access.Context{})
		if tc.local && ext.Access[model.LineFiles].Level != model.LevelUnknown {
			t.Errorf("%s: local file access settled", tc.url)
		}
		for _, item := range []struct {
			loc                      i18n.Loc
			sends, internet, unknown string
		}{
			{uk, "Надсилає", "Інтернет", "невідомо"}, {en, "Sends to", "Internet", "unknown"},
		} {
			if got := CardLineName(item.loc, &ext, model.LineInternet); tc.local && got != item.sends || !tc.local && got != item.internet {
				t.Errorf("%s %v: %q", tc.url, item.loc, got)
			}
			if tc.local && (!slices.Contains(KnownLines(&ext), model.LineFiles) ||
				CardLineLevel(item.loc, &ext, model.LineFiles) != item.unknown) {
				t.Errorf("%s %v: no unknown files row", tc.url, item.loc)
			}
		}
	}
}

func TestUkrainianHookWords(t *testing.T) {
	if got := GroupTitle(uk, GroupHooks, 2); got != "Хуки · 2" {
		t.Errorf("group title: %q", got)
	}
	if got := GroupName(uk, GroupHooks); got != "Хуки" {
		t.Errorf("group name: %q", got)
	}
	if got := Kind(uk, model.KindHook); got != "хук" {
		t.Errorf("kind: %q", got)
	}
	for n, want := range map[int]string{1: "1 хук", 2: "2 хуки", 5: "5 хуків", 11: "11 хуків", 21: "21 хук"} {
		parts := make([]model.Extension, n)
		for i := range parts {
			parts[i].Kind = model.KindHook
		}
		if got := PluginContents(uk, parts); got != want {
			t.Errorf("count %d: %q", n, got)
		}
	}
	if got := EventWord(uk, model.HookEvent{Name: "Interrupt"}); got != "переривання роботи агента" {
		t.Errorf("interrupt: %q", got)
	}
}

func TestUnreadHookTrail(t *testing.T) {
	e := envtest.Home(t, "claude-code-basic")
	rec := &model.Extension{Kind: model.KindHook, Handler: model.HandlerUnread, Name: "Stop"}
	reason := model.Reason{Finding: &model.Finding{ID: checks.HookNotRead}}
	for _, tc := range []struct {
		loc  i18n.Loc
		line string
	}{
		{uk, "Тип хука: custom"}, {en, "Hook type: custom"},
	} {
		rec.Events = []model.HookEvent{{Name: "Stop"}}
		get := func() []TrailStep {
			return Trail(tc.loc, e, rec, []string{e.Home + "/settings.json"}, reason, model.VerdictLook)
		}
		seen := func(step TrailStep) bool { return step.Kind == TrailSeen }
		if slices.ContainsFunc(get(), seen) {
			t.Error("an event name was taken for a missing handler type")
		}
		rec.Events[0].Target = "\x1b[31mcustom\x1b[0m"
		trail := get()
		i := slices.IndexFunc(trail, seen)
		if i < 0 || !slices.Equal(trail[i].Lines, []string{tc.line}) {
			t.Errorf("%v: %+v", tc.loc, trail)
		}
	}
}
