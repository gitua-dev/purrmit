package verdict

import (
	"testing"
	"time"

	"github.com/gitua-dev/purrmit/internal/checks"
	"github.com/gitua-dev/purrmit/internal/model"
	"github.com/gitua-dev/purrmit/internal/store"
)

// A package range, tag or alternate registry cannot match a check of a public release.
func TestCheckedNeedsTheSameRelease(t *testing.T) {
	checkedAt := day0.Add(23 * time.Hour)
	for _, tc := range []struct {
		name string
		args []string
		env  []model.EnvVar
	}{
		{"range", []string{"-y", "pdf-server@^1.0.0"}, nil},
		{"tag", []string{"-y", "pdf-server@next"}, nil},
		{"another registry", []string{"--registry", "https://npm.example.test", "-y", "pdf-server@1.0.0"}, nil},
		{"registry from the environment", []string{"-y", "pdf-server@1.0.0"}, []model.EnvVar{{Name: "npm_config_registry"}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e := baseline(t)
			remember(t, e, checkedPackage(checkedAt, "npm", "pdf-server", "1.0.0", true))
			ext := withLaunch(server("claude-code", "pdf-server"), "npx", tc.args...)
			ext.Launch.Env = tc.env
			apps := world(ext)
			Open(e).Judge(apps)
			if j := apps[0].Extensions[0].Judgement; !j.Checked.IsZero() || reasonIDs(j) != model.ReasonNew {
				t.Fatalf("judgement = %+v, want new and not checked", j)
			}
		})
	}
	t.Run("PyPI from another index", func(t *testing.T) {
		e := baseline(t)
		remember(t, e, checkedPackage(checkedAt, "PyPI", "mcp-server-fetch", "0.6.2", false))
		apps := world(withLaunch(server("claude-code", "fetch"), "uvx", "--index-url", "https://pypi.example.test/simple", "mcp-server-fetch==0.6.2"))
		Open(e).Judge(apps)
		if j := apps[0].Extensions[0].Judgement; !j.Checked.IsZero() {
			t.Fatalf("judgement = %+v, want not checked", j)
		}
	})
}

// Files match only when both readings were complete. An unread file (too big, binary,
// a link) may be what differs.
func TestCheckedFilesNeedCompleteReadings(t *testing.T) {
	pdf := skill("claude-code", "pdf", "---\nname: pdf\n---\nRead PDF files.\n")
	for _, tc := range []struct {
		name               string
		checkedPartial     bool
		installedTruncated bool
		installedSkipped   bool
		want               bool
	}{
		{"both complete", false, false, false, true},
		{"the check was partial", true, false, false, false},
		{"the installed copy was cut short", false, true, false, false},
		{"the installed copy has an unread file", false, false, true, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e := baseline(t)
			checked := pdf
			checked.Bundle = &model.Bundle{Files: pdf.Bundle.Files}
			remember(t, e, store.CheckedItem{At: day0.Add(23 * time.Hour), Kind: model.KindSkill.Code(),
				Source: store.CheckedDigest("local:/x/pdf"), Fingerprint: Fingerprint(nil, &checked), Partial: tc.checkedPartial})
			installed := pdf
			installed.Bundle = &model.Bundle{Files: pdf.Bundle.Files, Truncated: tc.installedTruncated, Skipped: tc.installedSkipped}
			apps := world(installed)
			Open(e).Judge(apps)
			if got := !apps[0].Extensions[0].Judgement.Checked.IsZero(); got != tc.want {
				t.Fatalf("checked = %v, want %v", got, tc.want)
			}
		})
	}
}

// The newest check of the same release decides. A later bad check
// cancels an earlier good one; a later good one (the package fixed) counts again.
func TestCheckedNewestCheckDecides(t *testing.T) {
	for _, tc := range []struct {
		name  string
		order []model.Verdict
		want  bool
	}{
		{"good, then bad", []model.Verdict{model.VerdictOK, model.VerdictBad}, false},
		{"bad, then good", []model.Verdict{model.VerdictBad, model.VerdictOK}, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e := baseline(t)
			for i, v := range tc.order {
				c := checkedPackage(day0.Add(time.Duration(20+i)*time.Hour), "npm", "pdf-server", "1.0.0", false)
				c.Verdict = v.Code()
				remember(t, e, c)
			}
			apps := world(server("claude-code", "pdf-server"))
			Open(e).Judge(apps)
			if got := !apps[0].Extensions[0].Judgement.Checked.IsZero(); got != tc.want {
				t.Fatalf("checked = %v, want %v", got, tc.want)
			}
		})
	}
}

// The check notice belongs to the session that recognized the item. A later
// launch at the same time (or with the clock turned back) says nothing.
func TestCheckedNoticeOnceAtTheSameTime(t *testing.T) {
	e := baseline(t)
	remember(t, e, checkedPackage(day0, "npm", "pdf-server", "1.0.0", false))
	apps := world(server("claude-code", "pdf-server"))
	Open(e).Judge(apps)
	if apps[0].Extensions[0].Judgement.Checked.IsZero() {
		t.Fatal("the first launch must say it")
	}
	for _, when := range []time.Time{e.Now(), e.Now().Add(-time.Hour)} {
		at(e, when)
		apps = world(server("claude-code", "pdf-server"))
		Open(e).Judge(apps)
		if j := apps[0].Extensions[0].Judgement; !j.Checked.IsZero() {
			t.Fatalf("a later launch at %v says it again: %+v", when, j)
		}
	}
}

// The first scan has nothing new, so a checked item there
// says nothing either (the notice only replaces "new").
func TestCheckedSilentOnTheFirstScan(t *testing.T) {
	e := testEnv(t)
	remember(t, e, checkedPackage(day0.Add(-time.Hour), "npm", "pdf-server", "1.0.0", false))
	apps := world(server("claude-code", "pdf-server"))
	Open(e).Judge(apps)
	if j := apps[0].Extensions[0].Judgement; !j.Checked.IsZero() || len(j.Reasons) != 0 {
		t.Fatalf("first scan: %+v, want silent", j)
	}
}

// An answer to "the release is fresh" holds for the same release regardless of how many
// hours old the message says it is; a new release asks again. The same set of advisories in
// another order is the same finding.
func TestFreshReleaseAnswerOutlivesTheClock(t *testing.T) {
	published := day0.Add(19 * time.Hour)
	order := []checks.Advisory{{ID: "GHSA-b"}, {ID: "GHSA-a"}}
	fresh := func(now time.Time, release time.Time) []model.Finding {
		return checks.RegistryFindings(checks.RegistryFacts{Published: &release, Now: now, Vulnerable: order})
	}
	e := baseline(t)
	apps := world(server("claude-code", "pdf-server", fresh(e.Now(), published)...))
	s := Open(e)
	s.Judge(apps)
	if err := s.Answer(apps, []Ref{{App: 0, Ext: 0}}, store.AnswerKeep); err != nil {
		t.Fatal(err)
	}

	at(e, e.Now().Add(time.Hour))
	order = []checks.Advisory{{ID: "GHSA-a"}, {ID: "GHSA-b"}} // the lists answer in no fixed order
	apps = world(server("claude-code", "pdf-server", fresh(e.Now(), published)...))
	Open(e).Judge(apps)
	if j := apps[0].Extensions[0].Judgement; j.Verdict != model.VerdictOK || len(j.Reasons) != 0 || len(j.Settled) != 2 {
		t.Fatalf("an hour later: %+v, want both settled by the answer", j)
	}

	apps = world(server("claude-code", "pdf-server", fresh(e.Now(), published.Add(2*time.Hour))...))
	Open(e).Judge(apps)
	if j := apps[0].Extensions[0].Judgement; j.Verdict != model.VerdictLook {
		t.Fatalf("a new release: %+v, want it to ask", j)
	}
}
