package present

import (
	"slices"
	"strings"
	"time"

	"github.com/gitua-dev/purrmit/internal/clients"
	"github.com/gitua-dev/purrmit/internal/i18n"
	"github.com/gitua-dev/purrmit/internal/model"
	"github.com/gitua-dev/purrmit/internal/verdict"
)

// What Overview, a card and the plain list say of states beside the three verdicts.

// ExtensionCount words a count of extensions; part: not all that lists them could be read, so
// zero is not known to be none ("розширення невідомі") and any other count is not all there is.
func ExtensionCount(loc i18n.Loc, n int, part bool) string {
	switch {
	case part && n == 0:
		return loc.T(i18n.ExtensionsUnknown)
	case part:
		return loc.T(i18n.ExtensionsPart, i18n.Args{"extensions": Extensions(loc, n)})
	}
	return Extensions(loc, n)
}

// AppCount is the count of extensions of an app.
func AppCount(loc i18n.Loc, app *clients.AppResult) string {
	return ExtensionCount(loc, TopLevelCount(app), verdict.ListPart(app))
}

// AppRowCount is AppCount for a row of a list of apps, where none reads as words.
func AppRowCount(loc i18n.Loc, app *clients.AppResult) string {
	if TopLevelCount(app) == 0 && !verdict.ListPart(app) {
		return loc.T(i18n.HomeNoExtensions)
	}
	return AppCount(loc, app)
}

// ListPart reports that not all extensions of the apps are known.
func ListPart(apps []clients.AppResult) bool {
	return slices.ContainsFunc(apps, func(a clients.AppResult) bool { return a.Present && verdict.ListPart(&a) })
}

// Greeting is the first sentence of the first launch: how much was found, or why that is not
// known. verdict.Things counts the extensions; apps are the ones present.
func Greeting(loc i18n.Loc, apps []clients.AppResult) string {
	total, part := verdict.Things(apps), ListPart(apps)
	switch {
	case total == 0 && part:
		var names []string
		for i := range apps {
			if verdict.ListPart(&apps[i]) {
				names = append(names, apps[i].Spec.Name)
			}
		}
		if len(apps) == 1 {
			return loc.T(i18n.GreetUnread)
		}
		return loc.T(i18n.GreetUnreadApps, i18n.Args{"found": Apps(loc, len(apps)), "apps": strings.Join(names, ", ")})
	case total == 0:
		return loc.N(i18n.GreetNoExtensions, len(apps))
	}
	msg := i18n.GreetFound
	if part {
		msg = i18n.GreetFoundPart
	}
	return loc.T(msg, i18n.Args{"extensions": Extensions(loc, total), "apps": loc.N(i18n.CountInApps, len(apps))})
}

// OffBadLine is the line on bad things that are off; "" when there are none.
func OffBadLine(loc i18n.Loc, apps []clients.AppResult) string {
	n := verdict.OffBad(apps)
	if n == 0 {
		return ""
	}
	return loc.T(i18n.HomeOffBad, i18n.Args{"n": n})
}

// Status is what the badge of a card and of its preview says: the verdict, or that the thing is
// off, which stands in place of "fine".
type Status struct {
	Verdict model.Verdict
	Off     bool
}

// StatusOf is the status of a judged extension.
func StatusOf(j model.Judgement) Status {
	return Status{Verdict: max(j.Verdict, model.VerdictOK), Off: j.Off}
}

// StatusMark is the symbol of a status: the one of the verdict, or "○" ("[o]") for off.
func StatusMark(s Status, ascii bool) string {
	switch {
	case s.Off && ascii:
		return "[o]"
	case s.Off:
		return "○"
	}
	return Mark(s.Verdict, ascii)
}

// StatusWord is the word of a status.
func StatusWord(loc i18n.Loc, s Status) string {
	if s.Off {
		return loc.T(i18n.StatusOff)
	}
	return CardVerdict(loc, s.Verdict)
}

// VerdictLine is one sentence under the badge; Quiet ones are drawn dim. Mark is the verdict whose
// symbol leads the sentence, VerdictNone for a sentence without one.
type VerdictLine struct {
	Text  string
	Quiet bool
	Mark  model.Verdict
}

// VerdictLines are the sentences under the badge of a card and of its preview, from this one
// function: every open reason with the next step; for something off what to weigh before it is
// turned on; for something confirmed what is already known about it; else that nothing bad was
// found. next is the next step, NextNone where a trail says it.
func VerdictLines(loc i18n.Loc, app *clients.AppResult, ext *model.Extension, now time.Time, next NextStep) []VerdictLine {
	j := ext.Judgement
	v := max(j.Verdict, model.VerdictOK)
	reasons, settled := verdict.Behind(app, ext)
	var out []VerdictLine
	add := func(text string, quiet bool) {
		// The parts of a plugin may each have the same thing to say.
		if text != "" && !slices.ContainsFunc(out, func(l VerdictLine) bool { return l.Text == text }) {
			out = append(out, VerdictLine{Text: text, Quiet: quiet})
		}
	}
	// short is the first sentence of each reason: what it is, without why it matters.
	short := func(list []model.Reason) {
		for _, r := range list {
			if lines := Reason(loc, r, app.Spec.Name, now).Lines; len(lines) > 0 {
				add(lines[0], true)
			}
		}
	}
	if ext.Kind == model.KindSetting {
		// A switch of the app is told, never judged: neither "nothing bad" nor a next step.
		add(SettingFact(loc, ext, app.Spec.Name), false)
		add(SettingScope(loc), true)
		return out
	}
	switch {
	case v > model.VerdictOK:
		for _, r := range reasons {
			for i, l := range Reason(loc, r, app.Spec.Name, now).Lines {
				add(l, i > 0)
			}
		}
		switch {
		case j.Kept:
			add(KeptLine(loc, j.Answered, now), true)
		default:
			add(Next(loc, v, next), false)
		}
	case j.Off && len(reasons) > 0:
		// The badge says "off", so each reason carries its own verdict.
		add(loc.T(i18n.CardOff), false)
		short(reasons)
		short(settled)
		marks := append(slices.Clone(reasons), settled...)
		for i := range out[1:] {
			line := &out[i+1]
			line.Quiet = false
			for _, r := range marks {
				if lines := Reason(loc, r, app.Spec.Name, now).Lines; len(lines) > 0 && lines[0] == line.Text {
					line.Mark = max(line.Mark, r.Verdict)
				}
			}
		}
	case len(settled) > 0:
		add(loc.T(i18n.CardConfirmedKnown, i18n.Args{"date": Day(loc, answeredAt(app, ext), now)}), false)
		short(settled)
	default:
		add(FineWhy(loc, app, ext), false)
		if !j.Answered.IsZero() {
			add(Confirmed(loc, j.Answered, now), true)
		}
	}
	if !j.Checked.IsZero() {
		add(CheckedLine(loc, j.Checked, now), true)
	}
	return out
}

// answeredAt is when the user last answered about an extension or, for a plugin, about one of its
// parts.
func answeredAt(app *clients.AppResult, ext *model.Extension) time.Time {
	at := ext.Judgement.Answered
	for i := range app.Extensions {
		if part := &app.Extensions[i]; ext.Kind == model.KindPlugin && part.Parent == ext.ID && part.Judgement.Answered.After(at) {
			at = part.Judgement.Answered
		}
	}
	return at
}

// StateTail is the state of an extension at the end of a row; "" when it is on. bad: it is off and
// something bad was found in it, which its row must not hide.
func StateTail(loc i18n.Loc, ext *model.Extension, bad bool) string {
	state := stateTail(loc, ext)
	if !bad {
		return state
	}
	if state == "" {
		state = State(loc, model.StateDisabled)
	}
	return loc.T(i18n.StateOffBad, i18n.Args{"state": state})
}

func stateTail(loc i18n.Loc, ext *model.Extension) string {
	switch ext.State {
	case model.StateDisabledByPurrmit:
		return loc.T(i18n.StateDisabledByUs)
	case model.StateEnabled, model.StateUnknown:
		return ""
	}
	return State(loc, ext.State)
}
