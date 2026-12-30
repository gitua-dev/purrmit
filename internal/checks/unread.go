package checks

import (
	"fmt"
	"path"
	"slices"
	"sort"
	"strconv"
	"strings"
	"unicode"

	"github.com/gitua-dev/purrmit/internal/access"
	"github.com/gitua-dev/purrmit/internal/model"
	"github.com/gitua-dev/purrmit/internal/sanitize"
	"github.com/gitua-dev/purrmit/internal/textfile"
)

// What purrmit did not read is never taken for "nothing there". Each is a fact, not a guess, and
// each is worth a look: what was not read could say more than what was.
const (
	// ProgramNotRead: a skill brings a program or a script purrmit did not read, or read only in
	// part (binary, over the size limit, inside a folder of dependencies, behind a link), or any
	// extension brings a package purrmit did not open (textfile.Package) or a program inside a
	// folder of version control. What it does is unknown.
	ProgramNotRead = "program-not-read"
	// HiddenName: a file has a name with a control, bidi or invisible character. Such a name is
	// made to hide. In a downloaded archive the file is not read; in a folder on this computer it
	// is (HowNameOnly).
	HiddenName = "hidden-name"
	// ReadCut: the reading of a skill's files stopped at a limit (the size of one file, the
	// number of files, the bytes, the depth). What lies past it is unknown.
	ReadCut = "read-cut"
	// InstructionsNotRead: a skill's SKILL.md or another Markdown file of it was not read (not
	// text, a link, a special file, unreadable). The agent reads it; purrmit could not.
	InstructionsNotRead = "instructions-not-read"
	// FileNotRead: a skill brings files purrmit did not read that are no program by their name
	// and no image, font, sound or video either (data that is not text, a link, a folder of
	// dependencies); or an archive holds a folder of version control, which no archive of an
	// extension legitimately has.
	FileNotRead = "file-not-read"
	// PartsNotRead: the reading of a plugin stopped at a limit before all of its folder was
	// listed, so its parts past that point (skills, commands, agents, hooks, servers) are
	// unknown, not absent.
	PartsNotRead = "parts-not-read"
)

// ParamHow tells which sentence a finding of this file is (the values below); without it the
// finding names files that were not read at all.
const ParamHow = "how"

// The values of ParamHow.
const (
	// HowSearched: folders of dependencies searched whole for hidden code, none found. ParamFile
	// names folders only.
	HowSearched = "searched"
	// HowNoCode: folders of libraries listed to their end with no code in them: there was
	// nothing to search.
	HowNoCode = "no-code"
	// HowSearchedRest: the same, and hidden code was found there: this is about the rest.
	HowSearchedRest = "searched-rest"
	// HowSearchedCut: folders of dependencies searched only up to a limit.
	HowSearchedCut = "searched-cut"
	// HowSearchedPart: folders of dependencies some files of which could not be searched.
	HowSearchedPart = "searched-part"
	// HowTooBig: files whose first part was read.
	HowTooBig = "too-big"
	// HowStopped: the listing stopped at a limit; ParamFile is the first entry past it.
	HowStopped = "stopped"
	// HowPast: files or folders left out at a limit while the reading went on.
	HowPast = "past-limit"
	// HowFailed: files or folders that could not be opened.
	HowFailed = "failed"
	// HowProgram: programs that are not text, searched whole for command lines; HowProgramCut: only
	// their first part was.
	HowProgram    = "program"
	HowProgramCut = "program-cut"
	// HowNameOnly, on HiddenName: the name is told, and the file is no less read for it.
	HowNameOnly = "name-only"
)

// unchecked are the findings that say nothing but that something was not checked.
var unchecked = map[string]bool{
	ProgramNotRead: true, ReadCut: true, InstructionsNotRead: true, FileNotRead: true, PartsNotRead: true,
	HooksNotRead: true, HookNotRead: true, LaunchNotRead: true, StartsNotRead: true,
}

// Unchecked reports a finding that only says something was not checked (a file not read, a hook
// or a launch not understood), as opposed to one about something that was found.
func Unchecked(findingID string) bool { return unchecked[findingID] }

// The order of the finding IDs an unread entry can have: entries told in one sentence share the
// first of theirs.
var unreadIDs = []string{ProgramNotRead, InstructionsNotRead, ReadCut, FileNotRead}

// unreadGroup is the entries one finding tells of.
type unreadGroup struct {
	how   string
	id    string
	paths []string
}

// checkUnread words what the files of an extension did not let purrmit read. Each entry that
// could matter (model.UnreadEntry.CouldChange) goes to exactly one finding, by what was done with
// it (ParamHow); an entry nothing was done with goes by what it is: a program or a package
// (ProgramNotRead), instructions (InstructionsNotRead), any other file (FileNotRead). out holds
// the findings of the files that were read or searched, and takes the new ones.
//
// Which entries count depends on what the extension is. A skill is text, so every entry of it
// counts. A plugin's text follows the same rule: its instruction folders (skills/, commands/,
// agents/), its server file and its manifest (pluginText), and whatever its manifest names as a
// part (UnreadEntry.Part); its hook files are said by HooksNotRead. A server or a plugin is otherwise a program anyway, and its levels do not come
// from reading its files: what its folder holds besides those, a reading cut at a limit
// included, is named as not read and is no finding (a bundled script over the size limit is
// common in a package and would make every such server worth a look). Three things count for
// every kind: the program a manifest starts (UnreadEntry.Entry), a package that was not opened
// and a program inside version control. A plugin whose reading stopped before its folder was
// listed has parts that are unknown (PartsNotRead), not absent.
//
// ParamFile names up to three entries of a finding (a folder ends in "/"), ParamCount says how
// many there are; ParamName shows a hidden name with each hidden character spelled out. A
// reading of a skill cut short with no entry to name is a ReadCut without names.
//
// An answer the user gave covers these findings by the entries behind them, not by the sentence
// (model.Finding.Key, unreadKey): wording an entry in another sentence asks nothing again.
func checkUnread(ext *model.Extension, out *[]model.Finding) {
	b := ext.Bundle
	if b == nil {
		return
	}
	skill := ext.Kind == model.KindSkill
	plugin := ext.Kind == model.KindPlugin
	found := *out
	add := func(f model.Finding) {
		f.Outcome = model.OutcomeWorthALook
		*out = append(*out, f)
	}
	partsCut := false
	byID := map[string][]string{}
	var groups []*unreadGroup
	for _, u := range b.Unread {
		if plugin && (ListingStopped(u) || u.Parts) {
			partsCut = true
		}
		id := ""
		if u.CouldChange() {
			if id = unreadID(ext.Kind, u); id != "" {
				byID[id] = append(byID[id], u.Path)
			}
		}
		switch {
		case u.Reason == model.UnreadHiddenName:
			add(model.Finding{ID: HiddenName, Params: map[string]string{ParamName: SpelledName(u.Path)}})
		case id != "" && (!HidesCharacters(u.Path) || u.Reason != model.UnreadLink && finderIcon(u.Path)):
			// A name that hides characters is a finding of its own (checkNames) and is told there.
			groups = addUnread(groups, id, u, found)
		}
	}
	checkNames(b, add)
	sort.SliceStable(groups, func(i, j int) bool { return rankUnread(groups[i]) < rankUnread(groups[j]) })
	for _, g := range groups {
		add(g.finding(byID))
	}
	if skill && b.Truncated && !cutIsNamed(b) {
		add(model.Finding{ID: ReadCut})
	}
	if partsCut {
		add(model.Finding{ID: PartsNotRead})
	}
}

// unreadID is the ID of the finding an unread entry that could matter belongs to; "" when it is no
// finding for an extension of this kind, or is told as a part not read or by its name.
func unreadID(kind model.Kind, u model.UnreadEntry) string {
	plugin := kind == model.KindPlugin
	git := versionControl(u.Path)
	text := kind == model.KindSkill || plugin && (u.Part || pluginText(u.Path))
	switch {
	case u.Entry || textfile.Package(u.Path) || u.Program && (text || git):
		// A skill is otherwise text, so any program in it counts. A server or a plugin is
		// a program anyway, but the program its manifest starts is what it does, a package
		// it brings that was not opened (a .mcpb, an archive) is not known either, and
		// nothing an extension runs lives in its version control.
		return ProgramNotRead
	case u.Reason == model.UnreadHiddenName:
	case plugin && (ListingStopped(u) || u.Parts):
		// Said once, as parts not read.
	case u.Reason == model.UnreadTooBig || u.Reason == model.UnreadLimit:
		if text {
			return ReadCut
		}
	case text && markdown(u.Path):
		return InstructionsNotRead
	case text || git:
		return FileNotRead
	}
	return ""
}

// howUnread is the sentence an entry is told in; "" for one nothing is known of but that it was
// not read. found are the findings of what was searched.
func howUnread(u model.UnreadEntry, found []model.Finding) string {
	switch u.Reason {
	case model.UnreadSkippedFolder:
		if !textfile.DependencyDir(u.Path) {
			return ""
		}
		if textfile.NoCodeSeen(u) {
			return HowNoCode
		}
		switch u.Searched {
		case model.SearchedCut:
			return HowSearchedCut
		case model.SearchedPart:
			return HowSearchedPart
		case model.SearchedWhole:
			dir := sanitize.Line(u.Path)
			for _, f := range found {
				if f.ID == EncodedCommand && strings.HasPrefix(f.Params[ParamFile], dir) {
					return HowSearchedRest
				}
			}
			return HowSearched
		}
	case model.UnreadTooBig:
		return HowTooBig
	case model.UnreadLimit:
		if u.Stop() {
			return HowStopped
		}
		return HowPast
	case model.UnreadFailed:
		return HowFailed
	case model.UnreadBinary:
		switch {
		case !u.Program || textfile.Package(u.Path):
		case u.Searched == model.SearchedWhole:
			return HowProgram
		case u.Searched == model.SearchedCut:
			return HowProgramCut
		}
	}
	return ""
}

// addUnread puts an entry of finding id into the group that tells of it.
func addUnread(groups []*unreadGroup, id string, u model.UnreadEntry, found []model.Finding) []*unreadGroup {
	how := howUnread(u, found)
	compiled := textfile.DependencyDir(u.Path) && textfile.CompiledDir(u.Path)
	for _, g := range groups {
		if g.how != how || (how == "" || how == HowPast) && g.id != id {
			continue
		}
		if textfile.DependencyDir(g.paths[0]) && textfile.CompiledDir(g.paths[0]) != compiled {
			continue
		}
		g.paths = append(g.paths, u.Path)
		if slices.Index(unreadIDs, id) < slices.Index(unreadIDs, g.id) {
			g.id = id
		}
		return groups
	}
	return append(groups, &unreadGroup{how: how, id: id, paths: []string{u.Path}})
}

// rankUnread orders the findings of what was not read: by their ID, then by what was done.
func rankUnread(g *unreadGroup) int { return slices.Index(unreadIDs, g.id) }

// finding is the finding of a group; byID are all the entries of each finding ID.
func (g *unreadGroup) finding(byID map[string][]string) model.Finding {
	shown := g.paths
	if g.how == HowStopped {
		// The listing stops once in each folder on the way up; the first is where it stopped.
		shown = shown[:1]
	}
	params := map[string]string{ParamFile: shownPaths(shown), ParamCount: strconv.Itoa(len(shown))}
	if g.how != "" {
		params[ParamHow] = g.how
	}
	return model.Finding{ID: g.id, Params: params, Key: unreadKey(byID[g.id])}
}

// unreadKey is what an answer about a finding of unread entries covers: the entries of its ID,
// spelled the way the answers of earlier builds hold them (the named values of one finding for
// all of the entries: their number and the names shown).
func unreadKey(paths []string) string {
	return strings.Join([]string{ParamCount, strconv.Itoa(len(paths)), ParamFile, maskPath(shownPaths(paths))}, "\x00")
}

// cutIsNamed reports a reading cut short where an unread entry says so.
func cutIsNamed(b *model.Bundle) bool {
	for _, u := range b.Unread {
		if u.Reason == model.UnreadTooBig || u.Reason == model.UnreadLimit {
			return true
		}
	}
	// A file that is not text searched only in part is told as such, unless the bytes of another
	// file were not looked at.
	return len(b.CutViews) == 0 && slices.ContainsFunc(b.Unread, model.UnreadEntry.Cuts)
}

// NotListed are the findings of a folder whose listing did not end: where it stopped at a limit,
// and the folders that could not be opened. For a check of one thing found in the folder: what
// else the folder holds is unknown.
func NotListed(unread []model.UnreadEntry) []model.Finding {
	var stopped []model.UnreadEntry
	for _, u := range unread {
		if ListingStopped(u) {
			stopped = append(stopped, u)
		}
	}
	return Run(&model.Extension{Kind: model.KindSkill, Bundle: &model.Bundle{Unread: stopped}}, Context{})
}

// checkNames finds the names with a control, bidi or other invisible character among the files
// that were read or listed: the same rule an archive's names have (HiddenName). A folder with such
// a name is told once, not for each file in it. The file macOS keeps a folder's icon in is no
// such name (finderIcon); a link of that name is.
func checkNames(b *model.Bundle, add func(model.Finding)) {
	told := map[string]bool{}
	name := func(p string, link bool) {
		if !HidesCharacters(p) || !link && finderIcon(p) {
			return
		}
		// Down to the last part of the path that hides something.
		for parent := path.Dir(strings.TrimSuffix(p, "/")); !HidesCharacters(path.Base(p)); parent = path.Dir(parent) {
			p = parent + "/"
		}
		if !told[p] {
			told[p] = true
			add(model.Finding{ID: HiddenName, Params: map[string]string{ParamName: SpelledName(p), ParamHow: HowNameOnly}})
		}
	}
	for _, f := range b.Files {
		name(f.Path, false)
	}
	for _, u := range b.Unread {
		if u.Reason != model.UnreadHiddenName {
			name(u.Path, u.Reason == model.UnreadLink)
		}
	}
	for _, f := range b.Dependencies {
		name(f.Path, false)
	}
}

// finderIcon reports the path of a file macOS keeps a folder's icon in (textfile.FinderIcon), in
// folders whose own names hide nothing.
func finderIcon(p string) bool {
	return !strings.HasSuffix(p, "/") && textfile.FinderIcon(path.Base(p)) && !HidesCharacters(path.Dir(p))
}

// HidesCharacters reports a name with a control, bidi or other invisible character. A tab is
// visible as a gap and is none.
func HidesCharacters(name string) bool {
	return strings.ContainsFunc(name, func(r rune) bool { return r != '\t' && (unicode.IsControl(r) || sanitize.Hidden(r)) })
}

// pluginText reports a file of a plugin that is text the app reads as the plugin's own: its
// instruction folders, its server file and its manifest. Its hook files are not among them:
// hooks that could not be read are said as such (HooksNotRead).
func pluginText(p string) bool {
	switch p {
	case ".mcp.json", ".lsp.json", "monitors/monitors.json", "plugin.json", ".claude-plugin/plugin.json", ".codex-plugin/plugin.json", ".antigravity-plugin/plugin.json",
		".claude-plugin/", ".codex-plugin/", ".antigravity-plugin/":
		return true
	}
	first, _, _ := strings.Cut(p, "/")
	switch first {
	case "skills", "commands", "agents", "monitors":
		return true
	}
	return false
}

// ListingStopped reports an entry that stands for a listing of a folder cut short: past it the
// reading did not see what the folder holds.
func ListingStopped(u model.UnreadEntry) bool {
	switch u.Reason {
	case model.UnreadLimit:
		return u.More
	case model.UnreadFailed:
		return strings.HasSuffix(u.Path, "/")
	}
	return false
}

// versionControl reports an entry that is a folder of version control or lies inside one.
func versionControl(p string) bool {
	for _, part := range strings.Split(strings.TrimSuffix(p, "/"), "/") {
		if textfile.MetadataDir(part) {
			return true
		}
	}
	return false
}

// markdown reports a Markdown file: what an agent reads as instructions.
func markdown(p string) bool {
	switch strings.ToLower(path.Ext(p)) {
	case ".md", ".markdown", ".mdx":
		return true
	}
	return false
}

// shownPaths names up to maxProgramsShown paths, spelled out, with "…" when there are more.
func shownPaths(paths []string) string {
	shown := make([]string, 0, maxProgramsShown)
	for _, p := range paths[:min(len(paths), maxProgramsShown)] {
		shown = append(shown, SpelledName(p))
	}
	out := strings.Join(shown, ", ")
	if len(paths) > maxProgramsShown {
		out += ", …"
	}
	return out
}

// checkCommandRules runs the command rules on a text of a file (file is its shown path):
// download-and-run and a decoded command being run. The text is read whatever its language:
// a command in a string of a program, a configuration value or prose is found as well.
func checkCommandRules(text string, isScript bool, file string, add adder) {
	// A byte order mark is no character of the first line: editors (PowerShell 5's Out-File,
	// Notepad) write one, and the rules read the line as the shell does, from its first word.
	text = strings.TrimPrefix(text, "\ufeff")
	lines := condense(text)
	address, found := DownloadAndRun(lines)
	if found && isScript {
		if code, ok := withoutComments(text, file); ok {
			address, found = DownloadAndRun(condense(code))
		}
	}
	if found {
		// In a script this is a fact about what runs. In prose it is common install advice,
		// so it counts only when the address is a paste site, a shortener or a bare IP.
		shady := false
		for _, host := range access.Hosts(address) {
			shady = shady || ShadyHost(host)
		}
		if isScript || shady {
			params := map[string]string{ParamFile: file, ParamAddress: address}
			if isScript {
				params[ParamScript] = "1"
			}
			add(DownloadAndRunID, model.OutcomeWorthALook, "", params)
		}
	}
	checkHiddenCommand(text, lines, isScript, file, add)
}

// checkHiddenCommand is the part of the command rules that finds a decoded command being run;
// lines is the condensed text.
func checkHiddenCommand(text, lines string, isScript bool, file string, add adder) {
	evidence, found := hiddenCommand(text, lines, isScript)
	if !found {
		return
	}
	params := map[string]string{ParamFile: file}
	if isScript {
		if _, own := ownEncoding(text, file); own {
			params[ParamSelf] = "1"
			add(EncodedCommand, model.OutcomeWorthALook, "", params)
			return
		}
	}
	add(EncodedCommand, model.OutcomeBad, evidence, params)
}

// hiddenCommand reports a decoded command being run and, when it can be read, what it decodes to.
func hiddenCommand(text, lines string, isScript bool) (evidence string, found bool) {
	// In a script any decode-and-run form is a fact about what runs. In prose only the
	// ready command line counts ("... | base64 -d | sh"): nobody quotes that as advice. An
	// encoded literal that decodes to a command the rules match counts in any file: nobody
	// encodes advice either.
	if encodedLive(lines) && (isScript || HasEncodedShellPipe(lines)) {
		decoded, _ := DecodeCommand(lines, false)
		return decoded, true
	}
	if decoded, found := decodedCommand(text, 0); found {
		return quote(decoded), true
	}
	if !isScript {
		source, found := encodedInProse(text)
		return quote(decodedSource(source)), found
	}
	// A decoded value run through a variable is code in a script; quoted in prose it is an
	// example.
	return decodedRun(text)
}

// checkBundleViews runs the checks of the files of a bundle (checkBundle), and then the command
// rules on each byte view of the bundle (model.Bundle.Views) line by line: the plain bytes of a
// file that was not read, was read only in part or was decoded from UTF-16, and the text files
// of version control that nothing runs. A shell runs the bytes and skips a line it cannot run,
// so a command on any line of them counts as if the text had been read; there is no share of
// control bytes past which a view is not looked at. Every view counts as a script, whatever
// points at its file: what a shell runs of the bytes does not depend on a text that says so. A
// finding a view adds for a file is kept; one it repeats is not.
func checkBundleViews(ext *model.Extension, add adder) {
	type key struct{ id, file string }
	seen := map[key]bool{}
	checkBundle(ext, func(id string, outcome model.Outcome, evidence string, params map[string]string) {
		seen[key{id, params[ParamFile]}] = true
		add(id, outcome, evidence, params)
	})
	once := func(id string, outcome model.Outcome, evidence string, params map[string]string) {
		if k := (key{id, params[ParamFile]}); !seen[k] {
			seen[k] = true
			add(id, outcome, evidence, params)
		}
	}
	for _, v := range ext.Bundle.Views {
		file := sanitize.Line(v.Path)
		for line := range strings.SplitSeq(string(v.Data), "\n") {
			if len(line) >= minCommandLine {
				checkCommandRules(line, true, file, once)
			}
		}
		if ext.Kind != model.KindLocalServer {
			checkScriptFlow(string(v.Data), file, once)
		}
	}
	// The code of dependencies is looked at only for a hidden command being run: a package that
	// downloads something is an ordinary fact there.
	for _, d := range ext.Bundle.Dependencies {
		text := strings.TrimPrefix(string(d.Data), "\ufeff")
		checkHiddenCommand(text, condense(text), true, sanitize.Line(d.Path), once)
	}
}

// minCommandLine is the shortest line of a byte view the command rules can match in ("curl
// a|sh"); shorter lines are not looked at.
const minCommandLine = 8

// maxProgramsShown is how many unread entries a finding names.
const maxProgramsShown = 3

// maxSpelledName bounds a spelled-out name.
const maxSpelledName = 200

// SpelledName shows a name with its control, bidi and invisible characters written as
// <U+XXXX>, so that what hides in it can be seen and nothing in it acts on the terminal. The text
// an escape sequence carries (a window title, the target of a link) is no part of the name a
// terminal would show: "…" stands for it.
func SpelledName(name string) string {
	var sb strings.Builder
	var before rune
	carried := false
	for _, r := range maskPath(name) {
		if sb.Len() >= maxSpelledName {
			sb.WriteString("…")
			break
		}
		control := unicode.IsControl(r)
		switch {
		case control || sanitize.Hidden(r) || r == '�':
			// Whatever control character comes next ends the text: at worst some of it is shown.
			carried = carried && !control
			fmt.Fprintf(&sb, "<U+%04X>", r)
			if strings.ContainsRune("\u0090\u0098\u009d\u009e\u009f", r) {
				carried = true
				sb.WriteString("…")
			}
		case carried:
		case before == 0x1b && strings.ContainsRune("]PX^_", r):
			carried = true
			sb.WriteRune(r)
			sb.WriteString("…")
		default:
			sb.WriteRune(r)
		}
		before = r
	}
	return sb.String()
}
