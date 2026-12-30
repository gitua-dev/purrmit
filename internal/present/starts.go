package present

import (
	"path"
	"strings"

	"github.com/gitua-dev/purrmit/internal/checks"
	"github.com/gitua-dev/purrmit/internal/clients"
	"github.com/gitua-dev/purrmit/internal/env"
	"github.com/gitua-dev/purrmit/internal/i18n"
	"github.com/gitua-dev/purrmit/internal/model"
)

// What Claude Code runs by itself from a skill or the commands of a plugin (model.Starts).

const (
	// startsShown is how many commands or hooks are listed, rulesListed how many rules.
	startsShown = 5
	rulesListed = 5
	// startWidth is the most a command takes in a sentence or a list.
	startWidth = 160
)

// StartLines are the commands of a text as they are shown: masked, a block line by line, without
// its blank lines and comments.
func StartLines(s *model.Starts) (out []string) {
	if s == nil {
		return nil
	}
	for _, c := range s.Commands {
		for _, line := range checks.StartedLines(c.Command, nil) {
			out = append(out, env.Redact(line))
		}
	}
	return out
}

// startSentences say what is run by itself and what is allowed. The lines of a list begin with two
// blanks.
func startSentences(loc i18n.Loc, ext *model.Extension) (out []string) {
	s := ext.Starts
	if s.Empty() {
		return nil
	}
	plugin := ext.Kind == model.KindPlugin
	words := func(skill, ofPlugin *i18n.Msg) *i18n.Msg {
		if plugin {
			return ofPlugin
		}
		return skill
	}
	list := func(lines []string) {
		for i, l := range lines {
			if i == startsShown {
				out = append(out, "  "+loc.T(i18n.CanStartsMore, i18n.Args{"n": len(lines) - startsShown}))
				return
			}
			out = append(out, "  "+blanksTold(loc, Truncate(l, startWidth)))
		}
	}
	if lines := StartLines(s); len(lines) > 0 {
		title := i18n.CanStartsSkill
		if plugin {
			title = i18n.CanStartsPlugin
		}
		out = append(out, loc.N(title, len(lines)))
		list(lines)
		out = append(out, loc.T(words(i18n.CanStartsAsked, i18n.CanStartsAskedPlugin)))
	}
	if len(s.Hooks) > 0 {
		title := i18n.CanStartsHooks
		if plugin {
			title = i18n.CanStartsHooksPlugin
		}
		out = append(out, loc.N(title, len(s.Hooks)))
		var lines []string
		for i := range s.Hooks {
			h := &s.Hooks[i]
			lines = append(lines, loc.T(i18n.CheckPluginPart, i18n.Args{"name": checks.MaskValue(h.Name), "what": What(loc, nil, nil, h)}))
		}
		list(lines)
	}
	switch {
	case s.AnyCommand:
		out = append(out, loc.T(words(i18n.CanStartsAllowedAny, i18n.CanStartsAllowedAnyPlugin)))
	case len(s.Allowed) > 0:
		rules := make([]string, len(s.Allowed))
		for i, r := range s.Allowed {
			rules[i] = Truncate(checks.MaskText(r), 60)
		}
		out = append(out, loc.T(words(i18n.CanStartsAllowed, i18n.CanStartsAllowedPlugin), i18n.Args{"rules": listOf(loc, rules, rulesListed)}))
	}
	return out
}

// skillStartsWhat adds what a skill runs by itself to the words of its row.
func skillStartsWhat(loc i18n.Loc, s *model.Starts, text string) string {
	if n := len(StartLines(s)); n > 0 {
		return loc.N(i18n.RowSkillStarts, n, i18n.Args{"text": text})
	}
	if s != nil && len(s.Hooks) > 0 {
		return loc.N(i18n.RowSkillHooks, len(s.Hooks), i18n.Args{"text": text})
	}
	return text
}

// startsText rewords a finding about a command that runs as a text is loaded: there it is not
// asked for, it happens.
func startsText(loc i18n.Loc, f model.Finding, t FindingText) FindingText {
	if f.Params[checks.ParamStarts] != checks.StartsUsed || f.ID != checks.DownloadAndRunID {
		return t
	}
	t.Text = startsDownload(loc, f.Params[checks.ParamSource], f.Params[checks.ParamAddress])
	return t
}

// startsDownload says that using a skill or a command, by its file, downloads a script and runs it.
func startsDownload(loc i18n.Loc, source, address string) string {
	args := i18n.Args{
		"host":    Truncate(model.Remote{URL: address}.Authority(), 60),
		"command": "/" + checks.MaskValue(commandName(source)),
	}
	msg, unknown := i18n.FindStartsDownload, i18n.FindStartsDownloadAny
	if !strings.EqualFold(path.Base(source), clients.SkillFile) {
		msg, unknown = i18n.FindStartsDownloadCommand, i18n.FindStartsDownloadCommandAny
	}
	if args["host"] == "" {
		msg = unknown
	}
	return loc.T(msg, args)
}

// commandName is the name of a command by its file, or by its place in a manifest.
func commandName(source string) string {
	if _, name, ok := strings.Cut(source, "#"); ok {
		return name
	}
	return strings.TrimSuffix(path.Base(source), path.Ext(source))
}

// startsUnread words a text or a header that was not read, of a skill or of a command.
func startsUnread(loc i18n.Loc, f model.Finding, args i18n.Args) string {
	skill := strings.EqualFold(path.Base(f.Params[checks.ParamFile]), clients.SkillFile)
	header := f.Params[checks.ParamWhat] == checks.StartsHeader
	switch {
	case skill && header:
		return loc.T(i18n.FindStartsHeader, args)
	case skill:
		return loc.T(i18n.FindStartsNotRead, args)
	case header:
		return loc.T(i18n.FindStartsHeaderCommand, args)
	}
	return loc.T(i18n.FindStartsNotReadCommand, args)
}

// startsLine is the command such a finding is about, with the file it stands in; "" for any other
// finding.
func startsLine(loc i18n.Loc, f model.Finding) string {
	line := f.Params[checks.ParamLine]
	if line == "" {
		return ""
	}
	return loc.T(i18n.StartsLine, i18n.Args{"line": blanksTold(loc, line), "file": f.Params[checks.ParamSource]})
}

// orderText words an order to run something; app is "" for a thing that is not installed.
func orderText(loc i18n.Loc, f model.Finding, args i18n.Args, app string) FindingText {
	t := FindingText{MayBeFine: loc.T(i18n.FineOrder)}
	switch f.Params[checks.ParamWhat] {
	case checks.OrderUntold:
		t.Text, t.Short, t.MayBeFine = loc.T(i18n.FindOrderUntold, args), loc.T(i18n.ShortOrderUntold), loc.T(i18n.FineOrderUntold)
		if app == "" {
			t.MayBeFine = loc.T(i18n.FineOrderUntoldCheck)
		}
	case checks.OrderUnasked:
		t.Text, t.Short = loc.T(i18n.FindOrderUnasked, args), loc.T(i18n.ShortOrderUnasked)
	case checks.OrderAtStart:
		t.Text, t.Short = loc.T(i18n.FindOrderAtStart, args), loc.T(i18n.ShortOrderAtStart)
	default:
		t.Text, t.Short = loc.T(i18n.FindOrderAtLoad, args), loc.T(i18n.ShortOrderAtLoad)
	}
	return t
}

// orderAdvice is the advice on an order in the texts of a project itself.
func orderAdvice(loc i18n.Loc, f model.Finding) string {
	if f.Params[checks.ParamWhat] == checks.OrderUntold {
		return loc.T(i18n.FineOrderUntoldProject)
	}
	return loc.T(i18n.FineOrderProject)
}
