package present

import (
	"path"
	"slices"
	"strings"

	"github.com/gitua-dev/purrmit/internal/checks"
	"github.com/gitua-dev/purrmit/internal/clients"
	"github.com/gitua-dev/purrmit/internal/env"
	"github.com/gitua-dev/purrmit/internal/i18n"
	"github.com/gitua-dev/purrmit/internal/model"
	"github.com/gitua-dev/purrmit/internal/sanitize"
	"github.com/gitua-dev/purrmit/internal/verdict"
)

// The trail shows where purrmit found the reason for a verdict, what it saw and what
// to do next. Skip steps with missing data and omit trails with fewer than two steps.

// TrailKind names a step of the trail.
type TrailKind uint8

// The three steps, in the order they are shown.
const (
	TrailWhere TrailKind = iota + 1
	TrailSeen
	TrailDo
)

// TrailStep is one step: its kind and its lines.
type TrailStep struct {
	Kind  TrailKind
	Lines []string
}

// TrailLabel is the label of a step ("Де знайшов").
func TrailLabel(loc i18n.Loc, k TrailKind) string {
	switch k {
	case TrailWhere:
		return loc.T(i18n.TrailWhereFound)
	case TrailSeen:
		return loc.T(i18n.TrailWhatSeen)
	}
	return loc.T(i18n.TrailWhatToDo)
}

// settingKeys are the keys of the settings files behind a switch of an app (KindSetting): the
// record carries a code, the file the key. claudedesktop.go in internal/clients reads
// "preferences.bypassPermissionsModeEnabled" and lists the record only when it is true.
var settingKeys = map[string]string{model.SettingBypassMode: "bypassPermissionsModeEnabled"}

// Trail words the trail of one open reason. rec is the record the reason is about (the
// extension, or the part of a plugin the reason names); files are the files it was found in (a
// hook program two apps start has two). step is where the thing is turned off. Nothing
// for a verdict that is fine.
func Trail(loc i18n.Loc, e *env.Env, rec *model.Extension, files []string, r model.Reason, v model.Verdict, step NextStep) []TrailStep {
	if v <= model.VerdictOK || rec == nil {
		return nil
	}
	var steps []TrailStep
	if where := trailWhere(e, files, r); len(where) > 0 {
		steps = append(steps, TrailStep{Kind: TrailWhere, Lines: where})
	}
	if seen := trailSeen(loc, rec, r); len(seen) > 0 {
		steps = append(steps, TrailStep{Kind: TrailSeen, Lines: seen})
	}
	if next := Next(loc, v, step); next != "" {
		steps = append(steps, TrailStep{Kind: TrailDo, Lines: []string{next}})
	}
	if len(steps) < 2 {
		return nil
	}
	return steps
}

// trailWhere is the files, each once, with "~" for the home folder, and the file inside a
// folder the finding names when it is not one of them already.
func trailWhere(e *env.Env, files []string, r model.Reason) []string {
	var out, bases []string
	for _, f := range files {
		if f == "" {
			continue
		}
		bases = append(bases, path.Base(strings.ReplaceAll(f, `\`, "/")))
		if t := e.ShowPath(f); !slices.Contains(out, t) {
			out = append(out, t)
		}
	}
	if len(out) == 0 {
		return nil
	}
	if r.Finding != nil {
		if inner := r.Finding.Params[checks.ParamFile]; inner != "" && !slices.Contains(bases, path.Base(inner)) {
			out = append(out, inner)
		}
	}
	return out
}

// trailSeen is the evidence the reason carries: the quoted text, the value a finding is about,
// the events of a hook that fire for every action, the key of a switch that is on.
func trailSeen(loc i18n.Loc, rec *model.Extension, r model.Reason) []string {
	f := r.Finding
	if f == nil {
		return nil
	}
	if f.Evidence != "" {
		return []string{loc.T(i18n.TrailQuote, i18n.Args{"text": f.Evidence})}
	}
	switch f.ID {
	case checks.HookNotRead:
		for _, event := range rec.Events {
			if typ := sanitize.Line(event.Target); typ != "" {
				return []string{loc.T(i18n.TrailHookHandlerType, i18n.Args{"type": typ})}
			}
		}
		return nil
	case checks.RunsOnEveryAction:
		var names []string
		for _, ev := range rec.Events {
			if checks.EveryAction([]model.HookEvent{ev}) && !slices.Contains(names, ev.Name) {
				names = append(names, ev.Name)
			}
		}
		if len(names) == 0 {
			return nil
		}
		msg := i18n.TrailEvents
		if len(EventWords(loc, rec.Events)) > len(names) {
			msg = i18n.TrailEventsAmong
		}
		return []string{loc.T(msg, i18n.Args{"events": joinAnd(loc, names)}), loc.T(i18n.TrailNoFilter)}
	case checks.AppNoConfirmations:
		if key := settingKeys[rec.Name]; key != "" && rec.Kind == model.KindSetting {
			return []string{key, loc.T(i18n.TrailOn)}
		}
		return nil
	case checks.LaunchSuspiciousPath, checks.LaunchHiddenPath, checks.WideFolder:
		return paramLine(f, checks.ParamPath)
	case checks.DownloadAndRunID:
		return paramLine(f, checks.ParamAddress)
	case checks.PlainHTTP, checks.HookSendsOnline:
		return paramLine(f, checks.ParamHost)
	case checks.SecretPlaintext, checks.SecretLooksLike, checks.HiddenName:
		return paramLine(f, checks.ParamName)
	case checks.ProgramNotRead, checks.ReadCut, checks.InstructionsNotRead, checks.FileNotRead:
		return paramLine(f, checks.ParamFile)
	}
	return nil
}

func paramLine(f *model.Finding, name string) []string {
	if v := strings.TrimSpace(f.Params[name]); v != "" {
		return []string{v}
	}
	return nil
}

// joinAnd joins names as a sentence does: "a", "a і b", "a, b і c".
func joinAnd(loc i18n.Loc, names []string) string {
	if len(names) == 1 {
		return names[0]
	}
	return loc.T(i18n.JoinAnd, i18n.Args{"a": strings.Join(names[:len(names)-1], ", "), "b": names[len(names)-1]})
}

// AppMark is the verdict of an app with the number behind it, for a narrow column ("▲ 3"): the
// same count AppVerdict words in full. n is 0 for an app that is fine; ok is false when there is
// nothing to judge.
func AppMark(app *clients.AppResult) (v model.Verdict, n int, ok bool) {
	s := verdict.App(app)
	switch {
	case s.Bad > 0:
		return model.VerdictBad, s.Bad, true
	case s.Kept > 0:
		return model.VerdictBad, s.Kept, true
	case s.Look > 0:
		return model.VerdictLook, s.Look, true
	case len(app.Extensions) == 0:
		return model.VerdictOK, 0, false
	}
	return model.VerdictOK, 0, true
}
