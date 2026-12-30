package present

import (
	"slices"
	"strings"

	"github.com/gitua-dev/purrmit/internal/access"
	"github.com/gitua-dev/purrmit/internal/checks"
	"github.com/gitua-dev/purrmit/internal/i18n"
	"github.com/gitua-dev/purrmit/internal/launch"
	"github.com/gitua-dev/purrmit/internal/model"
)

// The card's "Що може" section describes what an extension can do
// in sentences made from the access lines whose level is known, the fixed line of its kind, and
// for the lines nobody knows one sentence that says why, for a program and a service only. For
// anything else "no information" gives no reason and argues with what stands next to it: the
// agent can do it anyway (a skill), a part does it (a plugin). "Невідомо" is never a status.

// CanLine is one sentence of "Що може".
type CanLine struct {
	Text string
	// Quiet lines are drawn dim: the fixed line after the sentences that are known.
	Quiet bool
}

// canClass is how a thing is worded: its sentences, its fixed line and, for a program and a
// service, the "not known" one.
type canClass uint8

const (
	canOther canClass = iota
	canProgram
	canRemote
	canSkill
	// canAway is an HTTP hook whose address names no host: worded as anything else, with the
	// fixed line and the "not known" sentence of a service.
	canAway
	canClasses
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

// wording words a line found at the level "limited" or "wide"; "" says nothing of it.
type wording func(loc i18n.Loc, ext *model.Extension, line model.Line, al model.AccessLine) string

// lineWords is what is said of one access line: none when nothing was found (nil: nothing is
// said), found when something was (nil: nothing is said).
type lineWords struct {
	none  *i18n.Msg
	found wording
}

var plainWords = map[model.Line]lineWords{
	model.LineFiles:    {i18n.CanNoFiles, canSentence},
	model.LineCommands: {i18n.CanNoCommands, canSentence},
	model.LineInternet: {i18n.CanNoInternet, canSentence},
	model.LineAccounts: {found: canSentence},
	model.LineSecrets:  {found: canSentence},
}

// canTable is the sentences by class of thing, access line and level. A skill has no "none":
// its files say what they hold, never what the agent will not do.
var canTable = [canClasses]map[model.Line]lineWords{
	canOther:   plainWords,
	canProgram: plainWords,
	canAway:    plainWords,
	canRemote: {
		model.LineFiles:    {i18n.CanRemoteNoFiles, canSentence},
		model.LineCommands: {found: canSentence},
		model.LineInternet: {found: sendsSentence},
		model.LineAccounts: {found: canSentence},
		model.LineSecrets:  {found: canSentence},
	},
	canSkill: {
		model.LineFiles:    {found: skillFiles},
		model.LineCommands: {found: skillCommands},
		model.LineInternet: {found: canSentence},
		model.LineSecrets:  {found: canSentence},
	},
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
		class = canAway
	case model.HandlerPrompt, model.HandlerAgent, model.HandlerUnread:
		class = canOther
	}
	known := knownSentences(loc, ext, class)
	var unknown []string
	for _, line := range model.Lines {
		if ext.Access[line].Level == model.LevelUnknown {
			unknown = append(unknown, loc.T(withWords[line]))
		}
	}
	if class == canSkill {
		return skillLines(loc, ext, known)
	}
	unknownLine := ""
	if len(unknown) > 0 {
		args := i18n.Args{"lines": JoinAnd(loc, unknown)}
		switch class {
		case canProgram:
			unknownLine = loc.T(i18n.CanUnknownProgram, args)
		case canRemote, canAway:
			unknownLine = loc.T(i18n.CanUnknownRemote, args)
		}
	}
	fixed := ""
	switch class {
	case canProgram:
		fixed = loc.T(i18n.CanProgram)
		if len(known) > 0 {
			fixed = loc.T(i18n.CanProgramKnown)
		}
	case canRemote, canAway:
		// The sentence on what is not known already says that only the address is seen.
		if len(unknown) == 0 {
			fixed = loc.T(i18n.CardFixedRemote)
		}
	default:
		if ext.Kind == model.KindPlugin {
			fixed = loc.T(i18n.CanPlugin)
			known = append(known, startSentences(loc, ext)...)
		}
	}
	var out []CanLine
	if len(known) == 0 && fixed != "" {
		out = append(out, CanLine{Text: fixed})
	}
	for _, s := range known {
		out = append(out, CanLine{Text: s})
	}
	if unknownLine != "" {
		out = append(out, CanLine{Text: unknownLine})
	}
	if len(known) > 0 && fixed != "" {
		out = append(out, CanLine{Text: fixed, Quiet: true})
	}
	return out
}

// skillLines words a skill: what it is, with the scripts it brings; that nothing runs or links
// out in it only when both were looked for in every file (what was not read is said by the row or
// the line on unread files); and, dim, that the text itself is not judged.
func skillLines(loc i18n.Loc, ext *model.Extension, known []string) []CanLine {
	commands, internet := ext.Access[model.LineCommands], ext.Access[model.LineInternet]
	var scripts []string
	if commands.Detail.Kind == model.DetailScripts {
		scripts = commands.Detail.Values
	}
	head := loc.T(i18n.CanSkill)
	if len(scripts) > 0 {
		head = loc.N(i18n.CanSkillScripts, len(scripts), i18n.Args{"names": list(loc, masked(scripts))})
	}
	out := []CanLine{{Text: head}}
	if commands.Level == model.LevelNone && internet.Level == model.LevelNone && ext.Starts.Empty() {
		out = append(out, CanLine{Text: loc.T(i18n.CanSkillNothing)})
	}
	if len(scripts) > 0 && internet.Level == model.LevelNone {
		out = append(out, CanLine{Text: loc.T(i18n.CanSkillNoLinks)})
	}
	for _, s := range known {
		out = append(out, CanLine{Text: s})
	}
	for _, s := range startSentences(loc, ext) {
		out = append(out, CanLine{Text: s})
	}
	return append(out, CanLine{Text: loc.T(i18n.CanSkillText), Quiet: true})
}

// withWords name the lines after "із" in the "not known" sentence.
var withWords = map[model.Line]*i18n.Msg{
	model.LineFiles:    i18n.CanWithFiles,
	model.LineCommands: i18n.CanWithCommands,
	model.LineInternet: i18n.CanWithInternet,
	model.LineAccounts: i18n.CanWithAccounts,
	model.LineSecrets:  i18n.CanWithSecrets,
}

// remoteOrder puts where a server elsewhere is sent to first, then what that means for the files.
var remoteOrder = []model.Line{model.LineInternet, model.LineFiles, model.LineCommands, model.LineAccounts, model.LineSecrets}

// knownSentences are the sentences of the lines with a known level, by the class of the thing:
// what it can, then what it does not (a server elsewhere keeps the order of remoteOrder).
// Commands of a hook are left out: a hook is a command, and the fixed line says so.
func knownSentences(loc i18n.Loc, ext *model.Extension, class canClass) []string {
	a := ext.Access
	order := model.Lines[:]
	if class == canRemote {
		order = remoteOrder
	}
	var can, cannot []string
	noFiles, noCommands, calmer := false, false, false
	for _, line := range order {
		al := a[line]
		w := canTable[class][line]
		switch al.Level {
		case model.LevelLimited, model.LevelWide:
			if line == model.LineCommands && ext.Kind == model.KindHook || line == model.LineFiles && sameMention(a) {
				continue
			}
			if w.found == nil {
				continue
			}
			if class == canSkill && line == model.LineInternet && al.Detail.Kind == model.DetailHosts {
				if said := skillLinks(loc, ext, al); len(said) > 0 {
					can = append(can, said...)
					continue
				}
			}
			if s := w.found(loc, ext, line, al); s != "" {
				can = append(can, s)
			}
		case model.LevelNone:
			if contradicted(ext, line, al) {
				calmer = true
				continue
			}
			if w.none == nil {
				continue
			}
			// The two sentences on files and commands are one when both are these.
			noFiles = noFiles || w.none == i18n.CanNoFiles
			noCommands = noCommands || w.none == i18n.CanNoCommands
			if class == canRemote {
				can = append(can, loc.T(w.none))
				continue
			}
			none := w.none
			if none == i18n.CanNoInternet && fetchedEachTime(ext) {
				none = i18n.CanNoInternetFetched
			}
			cannot = append(cannot, loc.T(none))
		}
	}
	if noFiles && noCommands {
		cannot = append([]string{loc.T(i18n.CanNoFilesNoCommands)}, cannot[2:]...)
	}
	if calmer {
		cannot = append(cannot, loc.T(i18n.CanReferenceCalmer))
	}
	return append(can, cannot...)
}

// fetchedEachTime reports a server whose launch downloads the latest version from a public registry
// each time (npx, uvx and the like with no version fixed).
func fetchedEachTime(ext *model.Extension) bool {
	if !slices.ContainsFunc(ext.Findings, func(f model.Finding) bool { return f.ID == checks.Unpinned }) {
		return false
	}
	runner := launch.Parse(ext.Launch).Runner
	return runner == launch.RunnerNpm || runner == launch.RunnerPyPI
}

// sameMention reports a files line that names the same places as the keys line: the sentence on
// the keys says them.
func sameMention(a model.Access) bool {
	files, keys := a[model.LineFiles].Detail, a[model.LineSecrets].Detail
	return files.Kind == model.DetailFolders && keys.Kind == model.DetailFolders && slices.Equal(files.Values, keys.Values)
}

// contradicted reports a "none" of the built-in reference on files, commands or the internet beside a
// finding in the files that says they download and run, run an encoded command or hand a shell
// to the network: the reference describes another server than these files.
func contradicted(ext *model.Extension, line model.Line, al model.AccessLine) bool {
	if al.Level != model.LevelNone || al.Source != model.SourceReference ||
		line != model.LineFiles && line != model.LineCommands && line != model.LineInternet {
		return false
	}
	return slices.ContainsFunc(ext.Findings, func(f model.Finding) bool {
		return f.ID == checks.DownloadAndRunID || f.ID == checks.EncodedCommand || f.ID == checks.LaunchRemoteShell || f.ID == checks.FileRemoteShell
	})
}

// sendsSentence says where the app sends the agent's requests, whatever the service does on its
// side; without a host it words the internet line as anything else.
func sendsSentence(loc i18n.Loc, ext *model.Extension, line model.Line, al model.AccessLine) string {
	if ext.Remote == nil || ext.Remote.Host() == "" {
		return canSentence(loc, ext, line, al)
	}
	return loc.T(i18n.CanSends, i18n.Args{"app": AppName(ext.Client), "host": checks.MaskValue(ext.Remote.Host())})
}

// skillLinks words the hosts of a skill by where they are written: its scripts go online there,
// its text only links to them. Nothing when the files of the record hold none.
func skillLinks(loc i18n.Loc, ext *model.Extension, al model.AccessLine) []string {
	scripts, text := access.LinkHosts(ext.Bundle)
	var out []string
	if len(scripts) > 0 {
		out = append(out, canSentence(loc, ext, model.LineInternet, model.AccessLine{
			Level: al.Level, Source: al.Source, Detail: model.Detail{Kind: model.DetailHosts, Values: scripts},
		}))
	}
	if len(text) > 0 {
		out = append(out, loc.T(i18n.CanSkillLinks, i18n.Args{"hosts": Detail(loc, model.Detail{Kind: model.DetailHosts, Values: text})}))
	}
	return out
}

// skillFiles says nothing of a skill's files read from its own files with no detail: that a
// path is named does not limit what the agent does with files.
func skillFiles(loc i18n.Loc, ext *model.Extension, line model.Line, al model.AccessLine) string {
	if al.Detail.Kind == model.DetailNone {
		return ""
	}
	return canSentence(loc, ext, line, al)
}

// skillCommands leaves the scripts to the first sentence, which names them.
func skillCommands(loc i18n.Loc, ext *model.Extension, line model.Line, al model.AccessLine) string {
	switch {
	case al.Detail.Kind == model.DetailScripts:
		return ""
	case al.Detail.Kind == model.DetailShell && ext.Starts != nil && len(ext.Starts.Allowed) > 0:
		// The line on what the header allows says it.
		return ""
	case al.Detail.Kind == model.DetailNone && al.Level == model.LevelLimited:
		return loc.T(i18n.CanSkillCommands)
	}
	return canSentence(loc, ext, line, al)
}

// masked is a copy of names from the user's files, fit to be shown.
func masked(values []string) []string {
	out := make([]string, len(values))
	for i, v := range values {
		out[i] = checks.MaskValue(v)
	}
	return out
}

// canSentence words one line at the level "limited" or "wide".
func canSentence(loc i18n.Loc, _ *model.Extension, line model.Line, al model.AccessLine) string {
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
		if al.Detail.Kind == model.DetailSomewhere {
			return loc.T(i18n.CanInternetSomewhere)
		}
		return with(i18n.CanInternetDetail, i18n.CanInternetAny, i18n.CanInternetSome)
	case model.LineAccounts:
		return with(i18n.CanAccountsDetail, i18n.CanAccountsAny, nil)
	case model.LineSecrets:
		switch {
		case al.Source == model.SourceAuthor:
			return authorSecretsLine(loc, al)
		case al.Detail.Kind == model.DetailFolders:
			// Places with keys the text names, not keys that are passed.
			return loc.T(i18n.CanSkillMentions, i18n.Args{"detail": detail})
		case al.Level == model.LevelWide && al.Detail.Kind == model.DetailNone && al.Source == model.SourceConfig:
			// Every variable of the environment is passed.
			return loc.T(i18n.CanSecretsAllEnv)
		}
		return with(i18n.CanSecretsDetail, i18n.CanSecretsAny, nil)
	}
	return ""
}

// KnownLines are the access lines of a card's table: those whose level is known, plus
// the unknown file access of an HTTP hook on the user's own network; a skill lists only what was
// found.
func KnownLines(ext *model.Extension) []model.Line {
	var out []model.Line
	for _, line := range model.Lines {
		al := ext.Access[line]
		// A skill has no "none" row and no accounts row (they are not looked for), and a "none"
		// the files contradict is not drawn.
		if ext.Kind == model.KindSkill && (line == model.LineAccounts || al.Level == model.LevelNone) ||
			contradicted(ext, line, al) {
			continue
		}
		switch al.Level {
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
