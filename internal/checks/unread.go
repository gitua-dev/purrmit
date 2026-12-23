package checks

import (
	"fmt"
	"path"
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
	// HiddenName: a file of a downloaded archive has a name with a control, bidi or invisible
	// character. Such a name is made to hide; the file is not read.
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

// checkUnread words what the files of an extension did not let purrmit read. Each entry that
// could matter (model.UnreadEntry.CouldChange) goes to one finding, the first that fits: a
// program or a package (ProgramNotRead), a file read only to a limit (ReadCut), instructions
// (InstructionsNotRead), any other file (FileNotRead).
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
func checkUnread(ext *model.Extension, add adder) {
	b := ext.Bundle
	if b == nil {
		return
	}
	skill := ext.Kind == model.KindSkill
	plugin := ext.Kind == model.KindPlugin
	var programs, cut, instructions, files []string
	partsCut := false
	for _, u := range b.Unread {
		if u.Reason == model.UnreadHiddenName {
			add(HiddenName, model.OutcomeWorthALook, "", map[string]string{ParamName: SpelledName(u.Path)})
		}
		if plugin && (ListingStopped(u) || u.Parts) {
			partsCut = true
		}
		if !u.CouldChange() {
			continue
		}
		git := versionControl(u.Path)
		text := skill || plugin && (u.Part || pluginText(u.Path))
		switch {
		case u.Entry || textfile.Package(u.Path) || u.Program && (text || git):
			// A skill is otherwise text, so any program in it counts. A server or a plugin is
			// a program anyway, but the program its manifest starts is what it does, a package
			// it brings that was not opened (a .mcpb, an archive) is not known either, and
			// nothing an extension runs lives in its version control.
			programs = append(programs, u.Path)
		case u.Reason == model.UnreadHiddenName:
		case plugin && (ListingStopped(u) || u.Parts):
			// Said once, as parts not read.
		case u.Reason == model.UnreadTooBig || u.Reason == model.UnreadLimit:
			if text {
				cut = append(cut, u.Path)
			}
		case text && markdown(u.Path):
			instructions = append(instructions, u.Path)
		case text || git:
			files = append(files, u.Path)
		}
	}
	for _, group := range []struct {
		id    string
		paths []string
	}{{ProgramNotRead, programs}, {ReadCut, cut}, {InstructionsNotRead, instructions}, {FileNotRead, files}} {
		switch {
		case len(group.paths) > 0:
			add(group.id, model.OutcomeWorthALook, "", map[string]string{ParamFile: shownPaths(group.paths), ParamCount: strconv.Itoa(len(group.paths))})
		case group.id == ReadCut && skill && b.Truncated && !anyCut(b.Unread):
			add(ReadCut, model.OutcomeWorthALook, "", nil)
		}
	}
	if partsCut {
		add(PartsNotRead, model.OutcomeWorthALook, "", nil)
	}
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

// anyCut reports an entry that stands for a reading stopped at a limit.
func anyCut(unread []model.UnreadEntry) bool {
	for _, u := range unread {
		if u.Reason == model.UnreadTooBig || u.Reason == model.UnreadLimit {
			return true
		}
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
	if address, found := DownloadAndRun(lines); found {
		// In a script this is a fact about what runs. In prose it is common install advice,
		// so it counts only when the address is a paste site, a shortener or a bare IP.
		shady := false
		for _, host := range access.Hosts(address) {
			shady = shady || ShadyHost(host)
		}
		if isScript || shady {
			add(DownloadAndRunID, model.OutcomeWorthALook, "", map[string]string{ParamFile: file, ParamAddress: address})
		}
	}
	checkHiddenCommand(text, lines, isScript, file, add)
}

// checkHiddenCommand is the part of the command rules that finds a decoded command being run;
// lines is the condensed text.
func checkHiddenCommand(text, lines string, isScript bool, file string, add adder) {
	// In a script any decode-and-run form is a fact about what runs. In prose only the
	// ready command line counts ("... | base64 -d | sh"): nobody quotes that as advice. An
	// encoded literal that decodes to a command the rules match counts in any file: nobody
	// encodes advice either.
	if encodedLive(lines) && (isScript || HasEncodedShellPipe(lines)) {
		decoded, _ := DecodeCommand(lines, false)
		add(EncodedCommand, model.OutcomeBad, decoded, map[string]string{ParamFile: file})
	} else if decoded, found := decodedCommand(text, 0); found {
		add(EncodedCommand, model.OutcomeBad, quote(decoded), map[string]string{ParamFile: file})
	} else if decoded, found := decodedRun(text); found && isScript {
		// A decoded value run through a variable is code in a script; quoted in prose it is
		// an example.
		add(EncodedCommand, model.OutcomeBad, decoded, map[string]string{ParamFile: file})
	}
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
// <U+XXXX>, so that what hides in it can be seen and nothing in it acts on the terminal.
func SpelledName(name string) string {
	var sb strings.Builder
	for _, r := range maskPath(name) {
		if sb.Len() >= maxSpelledName {
			sb.WriteString("…")
			break
		}
		if unicode.IsControl(r) || sanitize.Hidden(r) || r == '�' {
			fmt.Fprintf(&sb, "<U+%04X>", r)
			continue
		}
		sb.WriteRune(r)
	}
	return sb.String()
}
