package checks

import (
	"crypto/sha256"
	"fmt"
	"maps"
	"path"
	"regexp"
	"slices"
	"strings"

	"github.com/gitua-dev/purrmit/internal/model"
	"github.com/gitua-dev/purrmit/internal/sanitize"
)

// What Claude Code runs by itself once a skill or a command of a plugin is used (model.Starts) is
// judged like a hook: nobody is asked, and the model does not choose it.

// StartsNotRead: a text starts something by itself and was not read in full (ParamFile).
const StartsNotRead = "starts-not-read"

// Params of a finding about something that starts by itself.
const (
	// ParamStarts says what starts it: StartsUsed or StartsHook.
	ParamStarts = "starts"
	// ParamLine is the command, ParamSource the text it stands in.
	ParamLine   = "line"
	ParamSource = "source"
)

// Values of ParamStarts.
const (
	// StartsUsed: a command that runs as the text is loaded.
	StartsUsed = "used"
	// StartsHook: a hook of the header.
	StartsHook = "hook"
	// StartsHeader is ParamWhat of StartsNotRead: the header names hooks and could not be read.
	StartsHeader = "header"
)

// WithoutComments takes the lines of a command out that are only a comment, and blank lines: they
// start nothing, and an apostrophe in one is no quote. A line that goes on from the one before it, or
// stands inside of a quote, is none.
func WithoutComments(command string) string {
	var kept []string
	open := ""
	for line := range strings.SplitSeq(command, "\n") {
		trimmed := strings.TrimSpace(line)
		if open == "" && (trimmed == "" || strings.HasPrefix(trimmed, "#") && !strings.HasPrefix(trimmed, "#>")) {
			continue
		}
		kept = append(kept, line)
		if open += line + "\n"; !openQuote(open) && !continued(line) && !strings.HasSuffix(line, "`") {
			open = ""
		}
		if len(open) > maxOpenCommand {
			// Whatever is open that long is kept as it is.
			return strings.TrimSpace(command)
		}
	}
	return strings.TrimSpace(strings.Join(kept, "\n"))
}

// maxOpenCommand bounds how far a quote left open is followed.
const maxOpenCommand = 4 << 10

// startSigns are the findings of a command that count here. A version that is not pinned or a
// folder that is wide is a fact of an ordinary command.
var startSigns = map[string]bool{
	EncodedCommand: true, DownloadAndRunID: true, LaunchRemoteShell: true, FileRemoteShell: true,
	SecretToNetwork: true, EnvToNetwork: true, DisguisedProgram: true, PaddedCommand: true,
	LaunchSuspiciousPath: true, LaunchSteering: true, LaunchOtherSource: true, HiddenChars: true,
	HookSendsOnline: true, HookNotRead: true, LaunchNotRead: true,
}

func checkStarts(ext *model.Extension, ctx Context, out *[]model.Finding) {
	s := ext.Starts
	if s == nil {
		return
	}
	ctx.Cache = nil
	seen := map[string]bool{}
	once := map[string]bool{}
	with := func(command string) *model.Bundle {
		files := startedFiles(ext.Bundle, command)
		for i := range files {
			files[i] = JudgedOnce(files[i], once)
		}
		return &model.Bundle{Files: append(files, ScriptOf(command))}
	}
	judge := func(one model.Extension, kind, source, line string) {
		found := Run(&one, ctx)
		has := func(id string) bool {
			return slices.ContainsFunc(found, func(f model.Finding) bool { return f.ID == id })
		}
		for _, f := range found {
			if f.ID == FileRemoteShell && f.Params[ParamFile] == StartScript && has(LaunchRemoteShell) ||
				f.ID == HiddenChars && slices.ContainsFunc(*out, func(f model.Finding) bool { return f.ID == HiddenChars }) {
				// Told already: the same line read as a script, the same text read as a text.
				continue
			}
			key := f.ID + "\x00" + line
			if !startSigns[f.ID] || seen[key] {
				continue
			}
			seen[key] = true
			f.Params = maps.Clone(f.Params)
			if f.Params == nil {
				f.Params = map[string]string{}
			}
			if f.Params[ParamFile] == StartScript {
				f.Params[ParamFile] = source
			}
			f.Params[ParamStarts], f.Params[ParamLine], f.Params[ParamSource] = kind, line, source
			*out = append(*out, f)
		}
	}
	for _, c := range s.Commands {
		one := model.Extension{
			Kind: model.KindHook, Client: ext.Client, Name: ext.Name, File: ext.File, Project: ext.Project,
			Launch: &model.Launch{Command: c.Command, Concealed: sanitize.Conceals(c.Command)},
			Events: []model.HookEvent{{Command: c.Command, Concealed: sanitize.Conceals(c.Command)}},
			// What the lines do together (a key read and sent) is seen by the rules for scripts.
			Bundle: with(c.Command),
		}
		judge(one, StartsUsed, c.File, startShown(c.Command, nil))
	}
	for _, h := range s.Hooks {
		h.Client, h.Project = ext.Client, ext.Project
		source := h.File
		h.File = ext.File
		line := ""
		if len(h.Events) > 0 {
			line = startShown(h.Events[0].Command, h.Events[0].Args)
			var all []string
			for _, ev := range h.Events {
				if one := wholeLine(ev.Command, ev.Args); one != "" && !slices.Contains(all, one) {
					all = append(all, one)
				}
			}
			h.Bundle = with(strings.Join(all, "\n"))
		}
		judge(h, StartsHook, source, line)
	}
	for _, file := range s.Unread {
		*out = append(*out, model.Finding{ID: StartsNotRead, Outcome: model.OutcomeWorthALook, Params: map[string]string{ParamFile: file}})
	}
	for _, file := range s.HeaderUnread {
		*out = append(*out, model.Finding{ID: StartsNotRead, Outcome: model.OutcomeWorthALook, Params: map[string]string{ParamFile: file, ParamWhat: StartsHeader}})
	}
}

// startShown is a command as a finding shows it: masked, on one line.
func startShown(command string, args []string) string {
	return quote(strings.Join(StartedLines(command, args), "; "))
}

// StartedLines are the lines of a command as they are shown: masked, without blank ones.
func StartedLines(command string, args []string) (out []string) {
	for _, line := range MaskHookLines(command, args) {
		if line = strings.TrimSpace(line); line != "" {
			out = append(out, line)
		}
	}
	return out
}

// StartScript is the name the commands of a text are read under as a script; no file has it.
const StartScript = "SKILL.md/command.sh"

// ScriptOf is a command of a text as a script.
func ScriptOf(command string) model.BundleFile {
	return model.BundleFile{Path: StartScript, Data: []byte(command), Runs: true}
}

// ScriptOfHook is the command of a hook that stands in a text, as a script.
func ScriptOfHook(ev model.HookEvent) model.BundleFile {
	return ScriptOf(wholeLine(ev.Command, ev.Args))
}

func wholeLine(command string, args []string) string {
	return strings.TrimSpace(strings.Join(append([]string{command}, args...), " "))
}

// judgedOnce is the size from which a file that several commands start is read by the rules only with
// the first of them: a text can name one large file hundreds of times.
const judgedOnce = 32 << 10

// JudgedOnce is a file a command starts: as it is the first time, and without its content once the same
// file, started the same way, is among judged and large.
func JudgedOnce(f model.BundleFile, judged map[string]bool) model.BundleFile {
	if len(f.Data) < judgedOnce {
		return f
	}
	key := fmt.Sprintf("%q %t %x", f.Path, f.Runs, sha256.Sum256(f.Data))
	if judged[key] {
		f.Data = nil
	}
	judged[key] = true
	return f
}

var (
	// intoShell is a command line that gives a shell something to run.
	intoShell = regexp.MustCompile(`(?:^|[\s;|&({/])(?:(?:ba|z|da|k|a)?sh|source|eval|\.)(?:\s|$)`)
	// commandWord is a word of a command line that can name a file.
	commandWord = regexp.MustCompile(`[\w./@+-]*[\w@+-]`)
)

// startedFiles are the files of a thing that a command line hands to a shell, in whatever way it
// names them: `cd dir && sh notes.txt`, `cat notes.txt | sh`.
func startedFiles(b *model.Bundle, command string) (out []model.BundleFile) {
	eachStarted(b, command, func(f *model.BundleFile) {
		one := *f
		one.Runs = true
		out = append(out, one)
	})
	return out
}

// MarkStarted marks the files of a bundle that the commands of a text hand to a shell, except the ones
// for which own is true: those are read together with the command.
func MarkStarted(b *model.Bundle, s *model.Starts, own func(path string) bool) {
	if s == nil {
		return
	}
	mark := func(command string) {
		eachStarted(b, command, func(f *model.BundleFile) { f.Runs = !own(f.Path) })
	}
	for _, c := range s.Commands {
		mark(c.Command)
	}
	for _, h := range s.Hooks {
		for _, ev := range h.Events {
			mark(wholeLine(ev.Command, ev.Args))
		}
	}
}

// eachStarted calls yield with every file a command line hands to a shell that is not known to run yet.
func eachStarted(b *model.Bundle, command string, yield func(*model.BundleFile)) {
	if b == nil || !intoShell.MatchString(command) {
		return
	}
	// A word names a file from its own folder or from one higher up; tails are what is left of the
	// words without the folders they begin with.
	words, tails := map[string]bool{}, map[string]bool{}
	for _, w := range commandWord.FindAllString(command, -1) {
		w = strings.TrimLeft(path.Clean(w), "/")
		for strings.HasPrefix(w, "../") {
			w = w[len("../"):]
		}
		words[w] = true
		for rest, ok := w, true; ok && strings.Count(rest, "/") < 32; {
			tails[rest] = true
			_, rest, ok = strings.Cut(rest, "/")
		}
	}
	for i := range b.Files {
		f := &b.Files[i]
		if f.Runs {
			continue
		}
		if tails[f.Path] {
			yield(f)
			continue
		}
		for rest := f.Path; ; {
			if words[rest] {
				yield(f)
				break
			}
			var ok bool
			if _, rest, ok = strings.Cut(rest, "/"); !ok {
				break
			}
		}
	}
}
