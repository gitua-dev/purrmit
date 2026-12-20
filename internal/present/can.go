package present

import (
	"strings"

	"github.com/gitua-dev/purrmit/internal/i18n"
	"github.com/gitua-dev/purrmit/internal/model"
)

// The card's "Що може" section describes what an extension can do
// in sentences made from the access lines whose level is known, the fixed line of its kind, and
// for the lines nobody knows one sentence that says so and why. "Невідомо" is never a status.

// CanLine is one sentence of "Що може".
type CanLine struct {
	Text string
	// Quiet lines are drawn dim: the fixed line after the sentences that are known.
	Quiet bool
}

// canClass is how the fixed line and the "not known" sentence are worded.
type canClass uint8

const (
	canOther canClass = iota
	canProgram
	canRemote
	canSkill
)

func classOf(k model.Kind) canClass {
	switch k {
	case model.KindLocalServer, model.KindHook, model.KindDesktopExtension:
		return canProgram
	case model.KindRemoteServer:
		return canRemote
	case model.KindSkill:
		return canSkill
	}
	return canOther
}

// Can words what an extension can do. A switch of an app has no such section (nil): its card
// says what the switch means instead.
func Can(loc i18n.Loc, ext *model.Extension) []CanLine {
	switch ext.Kind {
	case model.KindSetting:
		return nil
	case model.KindAllowRule:
		return []CanLine{{Text: loc.T(i18n.CanAllowRule)}}
	}
	class := classOf(ext.Kind)
	// Describe non-command handlers by what they do.
	switch ext.Handler {
	case model.HandlerTool:
		return []CanLine{{Text: loc.T(i18n.CanHookTool, i18n.Args{"tool": ext.HookTool, "server": ext.HookServer})}}
	case model.HandlerHTTP:
		// Say what the HTTP hook receives and where it sends it in one sentence.
		// Separate lines could say it does not read files beside a reason saying it
		// sends their contents.
		if host := remoteAuthority(ext); host != "" {
			// The same rule as the finding (checks.HookSendsOnline): only the user's own network
			// is local; an address built from a variable is not known to be.
			msg := i18n.CanHookHTTPPublic
			if localHTTPHook(ext) {
				msg = i18n.CanHookHTTPLocal
			}
			return []CanLine{{Text: loc.T(msg, i18n.Args{"host": host})}}
		}
		class = canRemote
	case model.HandlerPrompt, model.HandlerAgent, model.HandlerUnread:
		class = canOther
	}
	known := knownSentences(loc, ext)
	var unknown []string
	for _, line := range model.Lines {
		if ext.Access[line].Level == model.LevelUnknown {
			unknown = append(unknown, loc.T(withWords[line]))
		}
	}
	fixed := ""
	switch class {
	case canProgram:
		fixed = loc.T(i18n.CanProgram)
		if len(known) > 0 {
			fixed = loc.T(i18n.CanProgramKnown)
		}
	case canRemote:
		// The sentence on what is not known already says that only the address is seen.
		if len(unknown) == 0 {
			fixed = loc.T(i18n.CardFixedRemote)
		}
	case canSkill:
		fixed = loc.T(i18n.CardFixedSkill)
	}
	var out []CanLine
	if len(known) == 0 && fixed != "" {
		out = append(out, CanLine{Text: fixed})
	}
	for _, s := range known {
		out = append(out, CanLine{Text: s})
	}
	if len(unknown) > 0 {
		msg := i18n.CanUnknownOther
		switch class {
		case canProgram:
			msg = i18n.CanUnknownProgram
		case canRemote:
			msg = i18n.CanUnknownRemote
		}
		out = append(out, CanLine{Text: loc.T(msg, i18n.Args{"lines": JoinAnd(loc, unknown)})})
	}
	if len(known) > 0 && fixed != "" {
		out = append(out, CanLine{Text: fixed, Quiet: true})
	}
	return out
}

// withWords name the lines after "із" in the "not known" sentence.
var withWords = map[model.Line]*i18n.Msg{
	model.LineFiles:    i18n.CanWithFiles,
	model.LineCommands: i18n.CanWithCommands,
	model.LineInternet: i18n.CanWithInternet,
	model.LineAccounts: i18n.CanWithAccounts,
	model.LineSecrets:  i18n.CanWithSecrets,
}

// knownSentences are the sentences of the lines with a known level: what it can, then what it
// does not. Commands of a hook are left out: a hook is a command, and the fixed line says so.
func knownSentences(loc i18n.Loc, ext *model.Extension) []string {
	var can, cannot []string
	a := ext.Access
	for _, line := range model.Lines {
		al := a[line]
		if line == model.LineCommands && ext.Kind == model.KindHook {
			continue
		}
		if al.Level == model.LevelLimited || al.Level == model.LevelWide {
			can = append(can, canSentence(loc, line, al))
		}
	}
	files, commands := a[model.LineFiles].Level == model.LevelNone, a[model.LineCommands].Level == model.LevelNone
	switch {
	case files && commands:
		cannot = append(cannot, loc.T(i18n.CanNoFilesNoCommands))
	case files:
		cannot = append(cannot, loc.T(i18n.CanNoFiles))
	case commands:
		cannot = append(cannot, loc.T(i18n.CanNoCommands))
	}
	if a[model.LineInternet].Level == model.LevelNone {
		cannot = append(cannot, loc.T(i18n.CanNoInternet))
	}
	return append(can, cannot...)
}

// canSentence words one line at the level "limited" or "wide".
func canSentence(loc i18n.Loc, line model.Line, al model.AccessLine) string {
	detail := Detail(loc, al.Detail)
	switch al.Detail.Kind {
	case model.DetailShell, model.DetailInProcess:
		// These say how it runs, not what it reaches: in a sentence they read as its object
		// ("Отримує запускається через термінал."). The table keeps them.
		detail = ""
	}
	with := func(withDetail, wide, limited *i18n.Msg) string {
		switch {
		case detail != "":
			return loc.T(withDetail, i18n.Args{"detail": detail})
		case al.Level == model.LevelWide || limited == nil:
			return loc.T(wide)
		}
		return loc.T(limited)
	}
	switch line {
	case model.LineFiles:
		return with(i18n.CanFilesDetail, i18n.CanFilesAny, i18n.CanFilesSome)
	case model.LineCommands:
		if al.Detail.Kind == model.DetailScripts {
			// "Запускає 2 скрипти: fill.py, merge.py."
			return loc.T(i18n.CanRuns, i18n.Args{"detail": detail})
		}
		return with(i18n.CanCommandsDetail, i18n.CanCommandsAny, i18n.CanCommandsSome)
	case model.LineInternet:
		if al.Detail.Kind == model.DetailHost && len(al.Detail.Values) > 0 {
			return loc.T(i18n.CanInternetHost, i18n.Args{"host": al.Detail.Values[0]})
		}
		return with(i18n.CanInternetDetail, i18n.CanInternetAny, i18n.CanInternetSome)
	case model.LineAccounts:
		return with(i18n.CanAccountsDetail, i18n.CanAccountsAny, nil)
	case model.LineSecrets:
		if al.Source == model.SourceAuthor {
			return authorSecretsLine(loc, al)
		}
		return with(i18n.CanSecretsDetail, i18n.CanSecretsAny, nil)
	}
	return ""
}

// KnownLines are the access lines of a card's table: those whose level is known, plus
// the unknown file access of an HTTP hook on the user's own network.
func KnownLines(ext *model.Extension) []model.Line {
	var out []model.Line
	for _, line := range model.Lines {
		switch ext.Access[line].Level {
		case model.LevelNone, model.LevelLimited, model.LevelWide:
			out = append(out, line)
		case model.LevelUnknown:
			if line == model.LineFiles && localHTTPHook(ext) {
				out = append(out, line)
			}
		}
	}
	return out
}

// JoinAnd joins words as a sentence does: "файлами, інтернетом і акаунтами".
func JoinAnd(loc i18n.Loc, words []string) string {
	switch len(words) {
	case 0:
		return ""
	case 1:
		return words[0]
	}
	last := len(words) - 1
	return loc.T(i18n.JoinAnd, i18n.Args{"a": strings.Join(words[:last], ", "), "b": words[last]})
}

// remoteAuthority is the address part of a remote (model.Remote.Authority); "" without one.
func remoteAuthority(ext *model.Extension) string {
	if ext.Remote == nil {
		return ""
	}
	return ext.Remote.Authority()
}
