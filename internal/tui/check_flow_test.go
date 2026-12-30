package tui_test

import (
	"bytes"
	"context"
	"io"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/exp/teatest/v2"

	"github.com/gitua-dev/purrmit/internal/check"
	"github.com/gitua-dev/purrmit/internal/demo"
	"github.com/gitua-dev/purrmit/internal/env/envtest"
	"github.com/gitua-dev/purrmit/internal/i18n"
	"github.com/gitua-dev/purrmit/internal/model"
	"github.com/gitua-dev/purrmit/internal/tui"
)

// How the check of a link behaves: its choices, Esc, a late result, the list of several
// skills, the states that could not finish, the demo.

func checkCaseNamed(t *testing.T, name string) checkCase {
	t.Helper()
	for _, c := range checkCases {
		if c.name == name {
			return c
		}
	}
	t.Fatalf("no check case %q", name)
	return checkCase{}
}

// Enter opens the check on the trimmed text; a result starts with its verdict on the
// first frame, even when it is taller than the window; "На головну" and Esc go to Overview with the
// field emptied, "Перевірити інше посилання" to the empty field, "Показати всі знахідки" to every
// finding and back.
func TestCheckResultChoices(t *testing.T) {
	for _, name := range []string{"result-ok", "result-look", "result-bad", "result-missing"} {
		for _, size := range sizes {
			m := runCheckCase(t, checkCaseNamed(t, name), size[0], size[1], nil)
			lines := strings.Split(plain(m), "\n")
			if !strings.ContainsAny(lines[2], "✓▲✗") {
				t.Errorf("%s %v: the verdict is not on the first line of the page:\n%s", name, size, plain(m))
			}
			if !strings.Contains(plain(m), "› "+i18n.Loc{Lang: i18n.UK}.T(i18n.CheckToHome)) {
				t.Errorf("%s: the cursor is not on «На головну»:\n%s", name, plain(m))
			}
		}
	}

	m := runCheckCase(t, checkCaseNamed(t, "result-ok"), 100, 30, nil)
	press(m, "enter")
	if m.Screen() != "home" || m.Section() != 1 || m.Field() != "" {
		t.Errorf("«На головну»: screen %q, section %d, field %q", m.Screen(), m.Section(), m.Field())
	}
	m = runCheckCase(t, checkCaseNamed(t, "result-ok"), 100, 30, nil)
	press(m, "esc")
	if m.Screen() != "home" || m.Field() != "" {
		t.Errorf("Esc on a result: screen %q, field %q", m.Screen(), m.Field())
	}
	m = runCheckCase(t, checkCaseNamed(t, "result-ok"), 100, 30, nil)
	press(m, "down", "enter")
	if m.Screen() != "link" || m.Field() != "" || !m.Typing() {
		t.Errorf("«Перевірити інше посилання»: screen %q, field %q, typing %v", m.Screen(), m.Field(), m.Typing())
	}

	m = runCheckCase(t, checkCaseNamed(t, "result-bad"), 100, 30, nil)
	press(m, "down", "enter")
	wantScreen(t, m, "check:all")
	if f := plain(m); !strings.Contains(f, "ignore previous instructions") || !strings.Contains(f, "УСІ ЗНАХІДКИ") {
		t.Errorf("every finding with what it quotes:\n%s", f)
	}
	press(m, "esc")
	wantScreen(t, m, "check:result")
}

// A check that could not finish shows its lines and "Спробувати ще" / "Назад" where trying
// again can help, "Назад" alone otherwise; "Назад" and Esc go back to the field with the link.
func TestCheckFailureChoices(t *testing.T) {
	c := checkCaseNamed(t, "no-connection")
	m := runCheckCase(t, c, 100, 30, nil)
	f := plain(m)
	if !strings.Contains(f, "› Спробувати ще") || !strings.Contains(f, "  Назад") {
		t.Errorf("no connection: the choices:\n%s", f)
	}
	// "Спробувати ще" runs the check again: a new progress.
	cmd := m.Send(key("enter"))
	wantScreen(t, m, "check:running")
	drive(m, cmd, 100)
	wantScreen(t, m, "check:failed")
	press(m, "down", "enter")
	if m.Screen() != "link" || m.Field() != c.link || !m.Typing() {
		t.Errorf("«Назад»: screen %q, field %q", m.Screen(), m.Field())
	}

	for _, name := range []string{"rate-limited", "not-found"} {
		m := runCheckCase(t, checkCaseNamed(t, name), 100, 30, nil)
		f := plain(m)
		if strings.Contains(f, "Спробувати ще") || !strings.Contains(f, "› Назад") {
			t.Errorf("%s: only «Назад»:\n%s", name, f)
		}
		press(m, "esc")
		if m.Screen() != "link" || m.Field() != checkCaseNamed(t, name).link {
			t.Errorf("%s: Esc: screen %q, field %q", name, m.Screen(), m.Field())
		}
	}
	if f := plain(runCheckCase(t, checkCaseNamed(t, "rate-limited"), 100, 30, nil)); !strings.Contains(f, "14:32") {
		t.Errorf("the reset time:\n%s", f)
	}
}

// A check whose seam says it was cancelled, without Esc, is never drawn: it goes back to the field.
func TestCheckCancelledIsNeverDrawn(t *testing.T) {
	in := secondLaunch(demoInput())
	in.Check = func(context.Context, string, bool, func(check.Step)) (*check.Report, error) {
		return nil, &check.Failure{State: check.StateCancelled}
	}
	m := start(t, in, 100, 30)
	enterLink(m, "github.com/acme/x", 10)
	if m.Screen() != "link" || m.Field() != "github.com/acme/x" || strings.Contains(plain(m), "скасовано") {
		t.Errorf("screen %q:\n%s", m.Screen(), plain(m))
	}
}

// Several skills: the list, "/" filters, Enter checks the chosen one (progress again), Esc
// goes back to the field. A name used twice is said with the failure's own words.
func TestCheckSeveral(t *testing.T) {
	c := checkCaseNamed(t, "several-filtered")
	wd := newWorld(t, "2026-12-06T10:00:00Z")
	c.setup(wd)
	files := map[string]string{
		"skills/pdf-forms/SKILL.md": "---\nname: pdf-forms\n---\nx\n", "skills/pdf-merge/SKILL.md": "---\nname: pdf-merge\n---\nx\n",
		"skills/docx/SKILL.md": "---\nname: docx\n---\nx\n", "skills/notes/SKILL.md": "---\nname: notes\n---\nx\n",
	}
	wd.rt.Add("https://codeload.github.com/acme/skills/tar.gz/"+checkSHA, 200, envtest.Codeload(t, "skills", checkSHA, checkSHA, files))
	var texts []string
	in := secondLaunch(demoInput())
	in.Env = wd.env
	in.Check = func(ctx context.Context, text string, lookups bool, progress func(check.Step)) (*check.Report, error) {
		texts = append(texts, text)
		return wd.run(ctx, text, lookups, progress)
	}
	m := start(t, in, 100, 30)
	enterLink(m, c.link, 100)
	wantScreen(t, m, "check:several")
	if f := plain(m); !strings.Contains(f, "У цьому репозиторії 4 скіли. Перевір один із них:") || strings.Count(f, "github.com/acme/skills/tree/") != 4 {
		t.Fatalf("the list:\n%s", f)
	}
	press(m, "/", "merge")
	if f := plain(m); strings.Contains(f, "pdf-forms") || !strings.Contains(f, "pdf-merge") {
		t.Errorf("the filter:\n%s", f)
	}
	cmd := m.Send(key("enter"))
	wantScreen(t, m, "check:running")
	drive(m, cmd, 100)
	wantScreen(t, m, "check:result")
	if len(texts) != 2 || texts[1] != "github.com/acme/skills/tree/"+checkSHA+"/skills/pdf-merge" {
		t.Errorf("checked: %q", texts)
	}
	if f := plain(m); !strings.Contains(f, "/skills/pdf-merge") || !strings.Contains(f, "Це скіл: ") {
		t.Errorf("the result of the chosen skill:\n%s", f)
	}

	m = start(t, in, 100, 30)
	enterLink(m, c.link, 100)
	press(m, "/", "x", "esc", "esc")
	wantScreen(t, m, "check:several")
	press(m, "esc")
	if m.Screen() != "link" || m.Field() != c.link {
		t.Errorf("Esc: screen %q, field %q", m.Screen(), m.Field())
	}

	// skills.sh names one skill, and the repository holds two of that name.
	wd = newWorld(t, "2026-12-06T10:00:00Z")
	wd.skillRepo("acme", "skills", wd.env.Now(), map[string]string{"a/pdf/SKILL.md": "---\nname: pdf\n---\nx\n", "b/pdf/SKILL.md": "---\nname: pdf\n---\ny\n"})
	in.Check = wd.run
	m = start(t, in, 100, 30)
	enterLink(m, "skills.sh/acme/skills/pdf", 100)
	wantScreen(t, m, "check:several")
	if f := plain(m); !strings.Contains(f, "кілька скілів з назвою pdf") {
		t.Errorf("the same name:\n%s", f)
	}
}

// The three stages: "готово" once a later one started (a skipped one too), "…" while one
// runs, nothing before; with lookups off the third says the lists are not asked.
func TestCheckProgressLines(t *testing.T) {
	skip := func(ctx context.Context, _ string, _ bool, progress func(check.Step)) (*check.Report, error) {
		progress(check.StepDownload)
		progress(check.StepFacts)
		<-ctx.Done()
		return nil, ctx.Err()
	}
	in := secondLaunch(demoInput())
	in.Check = skip
	m := start(t, in, 100, 30)
	enterLink(m, "  github.com/acme/x  ", 0)
	f := plain(m)
	if !strings.Contains(f, "Перевірка github.com/acme/x\n") || strings.Contains(f, "готово") {
		t.Errorf("before any stage:\n%s", f)
	}
	press(m, "esc")
	m = start(t, in, 100, 30)
	enterLink(m, "github.com/acme/x", 2)
	f = plain(m)
	for _, want := range []string{"Завантаження файлів ", "Читання без запуску ", "Онлайн-перевірка в реєстрах і базах загроз     …", "Esc скасувати"} {
		if !strings.Contains(f, want) {
			t.Errorf("no %q:\n%s", want, f)
		}
	}
	press(m, "esc")
}

// While a check runs, a digit does not leave it running unseen; a click on the menu leaves it, and
// the check is cancelled at once.
func TestCheckLeftByAClickIsCancelled(t *testing.T) {
	started := make(chan context.Context, 1)
	in := secondLaunch(demoInput())
	in.Check = func(ctx context.Context, _ string, _ bool, progress func(check.Step)) (*check.Report, error) {
		started <- ctx
		<-ctx.Done()
		return nil, ctx.Err()
	}
	m := start(t, in, 134, 40)
	press(m, "3")
	m.Send(tea.PasteMsg{Content: "github.com/acme/x"})
	cmd := m.Send(key("enter"))
	go func() {
		if cmd != nil {
			cmd()
		}
	}()
	var seen context.Context
	select {
	case seen = <-started:
	case <-time.After(3 * time.Second):
		t.Fatal("the check did not start")
	}
	press(m, "2", "/")
	wantScreen(t, m, "check:running")
	m.Send(tea.MouseClickMsg{X: 3, Y: tui.MenuRow(1), Button: tea.MouseLeft})
	wantScreen(t, m, "home")
	if seen.Err() == nil {
		t.Error("the check left by a click still runs")
	}
}

// An input without the check (an older input): Enter leaves the link in the field and opens
// nothing.
func TestCheckWithoutSeam(t *testing.T) {
	in := secondLaunch(demoInput())
	in.Check = nil
	m := start(t, in, 100, 30)
	enterLink(m, "github.com/acme/x", 10)
	if m.Screen() != "link" || m.Depth() != 1 || m.Field() != "github.com/acme/x" {
		t.Errorf("screen %q depth %d field %q", m.Screen(), m.Depth(), m.Field())
	}
}

// sink collects what the program writes, for checks of what was drawn and what never was.
// Positive waits read the screen the bytes paint (replayed on a virtual terminal of the test's
// size): the renderer sends only the cells that changed since its last frame, and which frame it
// last drew depends on timing, so a text on screen need not appear whole in the byte stream.
type sink struct {
	mu   sync.Mutex
	b    bytes.Buffer
	t    *testing.T
	w, h int
}

func watch(t *testing.T, r io.Reader, w, h int) *sink {
	s := &sink{t: t, w: w, h: h}
	done := make(chan struct{})
	t.Cleanup(func() { close(done) })
	go func() {
		buf := make([]byte, 8192)
		for {
			select {
			case <-done:
				return
			default:
			}
			n, _ := r.Read(buf)
			if n == 0 {
				time.Sleep(2 * time.Millisecond)
				continue
			}
			s.mu.Lock()
			s.b.Write(buf[:n])
			s.mu.Unlock()
		}
	}()
	return s
}

func (s *sink) len() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.Len()
}

// has reports whether a text was ever written whole or is on the screen now: the check of what
// must never be drawn.
func (s *sink) has(text string) bool {
	return bytes.Contains(s.bytes(), []byte(text)) || strings.Contains(s.screen(), text)
}

func (s *sink) bytes() []byte {
	s.mu.Lock()
	defer s.mu.Unlock()
	return bytes.Clone(s.b.Bytes())
}

func (s *sink) screen() string {
	v := newVT(s.t, s.w, s.h)
	v.write(s.bytes())
	return v.text()
}

// wait waits until the screen shows a text in a frame drawn after the mark (a length of the
// stream from len; 0 for any frame).
func (s *sink) wait(t *testing.T, text string, from int) {
	t.Helper()
	var last string
	for deadline := time.Now().Add(10 * time.Second); time.Now().Before(deadline); time.Sleep(10 * time.Millisecond) {
		if s.len() > from {
			if last = s.screen(); strings.Contains(last, text) {
				return
			}
		}
	}
	t.Fatalf("never drawn: %q; the screen:\n%s", text, last)
}

func madeUpReport(name string) *check.Report {
	return &check.Report{
		Address: "github.com/acme/" + name, Lists: check.ListsNotApplicable, FilesRead: 1,
		Ext: model.Extension{Kind: model.KindSkill, Name: name, Judgement: model.Judgement{Verdict: model.VerdictOK}},
	}
}

// Esc mid-check cancels its context at once and goes back to the
// field with the link in it; the result that arrives after that is never drawn; a second Enter
// starts a fresh check, and the late result of the first one does not draw over it either.
func TestCheckEscCancelsAndDropsTheLateResult(t *testing.T) {
	cancelled := make(chan struct{})
	lateFirst := make(chan struct{})
	releaseSecond := make(chan struct{})
	var calls atomic.Int32
	var mu sync.Mutex
	var texts []string
	var remembered []string // what the interface took, the only checks remembered
	in := secondLaunch(demoInput())
	in.Remember = func(r *check.Report) {
		mu.Lock()
		remembered = append(remembered, r.Ext.Name)
		mu.Unlock()
	}
	in.Check = func(ctx context.Context, text string, _ bool, progress func(check.Step)) (*check.Report, error) {
		mu.Lock()
		texts = append(texts, text)
		mu.Unlock()
		progress(check.StepDownload)
		if calls.Add(1) == 1 {
			<-ctx.Done()
			close(cancelled)
			<-lateFirst
			return madeUpReport("first-late"), nil
		}
		<-releaseSecond
		return madeUpReport("second-result"), nil
	}
	tm := teatest.NewTestModel(t, tui.New(in), teatest.WithInitialTermSize(100, 30))
	out := watch(t, tm.Output(), 100, 30)
	out.wait(t, "Є погане", 0)
	tm.Send(key("3"))
	tm.Send(tea.PasteMsg{Content: "github.com/acme/first"})
	tm.Send(key("enter"))
	out.wait(t, "Завантаження файлів", 0)

	mark := out.len()
	tm.Send(key("esc"))
	select {
	case <-cancelled:
	case <-time.After(3 * time.Second):
		t.Fatal("Esc did not cancel the check")
	}
	out.wait(t, "Enter перевірити", mark)

	mark = out.len()
	tm.Send(key("enter"))
	out.wait(t, "Завантаження файлів", mark)
	// The first check answers now, late: nothing of it is drawn over the second one.
	close(lateFirst)
	time.Sleep(300 * time.Millisecond)
	if out.has("first-late") {
		t.Error("the late result of a cancelled check was drawn")
	}
	close(releaseSecond)
	out.wait(t, "second-result", mark)
	tm.Send(key("q"))
	tm.WaitFinished(t, teatest.WithFinalTimeout(3*time.Second))
	final, ok := tm.FinalModel(t).(*tui.Model)
	if !ok {
		t.Fatal("final model")
	}
	if final.Screen() != "check:result" || strings.Contains(plain(final), "first-late") || !strings.Contains(plain(final), "second-result") {
		t.Errorf("screen %q:\n%s", final.Screen(), plain(final))
	}
	mu.Lock()
	defer mu.Unlock()
	if len(texts) != 2 || texts[1] != "github.com/acme/first" {
		t.Errorf("the second check is of the link left in the field: %q", texts)
	}
	if strings.Join(remembered, ",") != "second-result" {
		t.Errorf("remembered %q, want only the result on screen", remembered)
	}
}

// In the demo the made-up links give a clean package, a fresh release, a skill with hidden text, a
// project, the list of several skills and "no connection"; the field shows them.
func TestCheckDemo(t *testing.T) {
	in := secondLaunch(demoInput())
	in.Check = demo.Checker(demo.Env(), 0)
	m := start(t, in, 100, 30)
	press(m, "3")
	for _, l := range demo.Links {
		if !strings.Contains(plain(m), l) {
			t.Errorf("the demo link %s is not shown:\n%s", l, plain(m))
		}
	}
	for _, tc := range []struct {
		link, screen, first string
	}{
		{demo.LinkOK, "check:result", "✓ Поганого не знайдено."},
		{demo.LinkLook, "check:result", "▲ Поганого не знайдено, але є на що глянути."},
		{demo.LinkBad, "check:result", "✗ Не став це: знайдено погане."},
		{demo.LinkProject, "check:result", "▲ Не відкривай і не встановлюй, поки не прочитаєш знахідки."},
		{demo.LinkSeveral, "check:several", "У цьому репозиторії 4 скіли."},
		{demo.LinkOffline, "check:failed", "Немає з'єднання з pypi.org."},
		{"github.com/nobody/nothing", "check:failed", "Це демо: тут працюють лише посилання зі списку."},
		{"/home/me/shop", "check:failed", "Це демо: тут працюють лише посилання зі списку."},
	} {
		m := start(t, in, 100, 30)
		enterLink(m, tc.link, 100)
		if m.Screen() != tc.screen || !strings.Contains(strings.Split(plain(m), "\n")[2], tc.first) {
			t.Errorf("%s: screen %q:\n%s", tc.link, m.Screen(), plain(m))
		}
	}
	// The fresh release names its version and what the install script runs; the skill names the hidden text.
	m = start(t, in, 100, 30)
	enterLink(m, demo.LinkLook, 100)
	if f := plain(m); !strings.Contains(f, "Цій версії 5 годин") || !strings.Contains(f, "get.notes.example") {
		t.Errorf("result worth a look:\n%s", f)
	}
}

// Help names the check of a link and still says no verdict means "safe".
func TestHelpNamesTheCheck(t *testing.T) {
	for _, lang := range []i18n.Lang{i18n.UK, i18n.EN} {
		in := secondLaunch(demoInput())
		in.Locale = map[i18n.Lang]string{i18n.UK: localeUK, i18n.EN: localeEN}[lang]
		m := start(t, in, 100, 60)
		press(m, "?")
		f := strings.Join(strings.Fields(plain(m)), " ")
		loc := i18n.Loc{Lang: lang}
		for _, want := range []string{loc.T(i18n.HelpCheck), loc.T(i18n.HelpNoVerdict)} {
			if !strings.Contains(f, strings.Join(strings.Fields(want), " ")) {
				t.Errorf("%v: help lacks %q", lang, want)
			}
		}
	}
}
