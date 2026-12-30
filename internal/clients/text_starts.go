package clients

import (
	"regexp"
	"slices"
	"strings"

	"github.com/gitua-dev/purrmit/internal/checks"
	"github.com/gitua-dev/purrmit/internal/formats"
	"github.com/gitua-dev/purrmit/internal/model"
	"github.com/gitua-dev/purrmit/internal/sanitize"
)

// What Claude Code runs by itself from a skill or a command file: code.claude.com/docs/en/skills
// ("Inject dynamic context", "Pre-approve tools for a skill") and hooks ("Hooks in skills and
// agents"), read 2026-12-30. Which spellings run is not all in the docs: tried with Claude Code
// 2.1.358 on a skill whose commands only create files. Those in an example, a comment, a quote or a
// table run as well; those in the header or in another file of the skill do not.

// ClaudeCodeID is the app that runs them.
const ClaudeCodeID model.ClientID = "claude-code"

// Bounds of one text.
const (
	maxTextCommands = 200
	// maxCommandBytes bounds one command: what goes on past it is not read.
	maxCommandBytes = 64 << 10
	maxAllowedRules = 200
)

// The two shapes of a command of a text: a block opened with three backticks and an exclamation mark
// wherever it stands, closed by the next three; and an exclamation mark at the start of a line or
// after a blank, with the command in single backticks, over several lines too. Each is looked for on
// its own, as the app does: one that lies across another hides nothing.
var (
	blockCommand  = regexp.MustCompile("(?s)```!(.*?)```")
	inlineCommand = regexp.MustCompile("(?m:^|[\\s\\v\\p{Z}\\x{feff}])!`([^`]+)`")
)

// TextCommands are the commands of a skill or a command file that Claude Code runs when the text is
// loaded. more is true when there are more of them than are read, or a longer one.
func TextCommands(data []byte) (commands []string, more bool) {
	text := string(data)
	if !strings.Contains(text, "!`") && !strings.Contains(text, "```!") {
		return nil, false
	}
	_, start, _ := claudeHeader(text)
	body := text[start:]
	found := append(blockCommand.FindAllStringSubmatchIndex(body, -1), inlineCommand.FindAllStringSubmatchIndex(body, -1)...)
	slices.SortStableFunc(found, func(a, b []int) int { return a[2] - b[2] })
	for _, m := range found {
		if m[3]-m[2] > maxCommandBytes {
			more = true
			m[3] = m[2] + maxCommandBytes
		}
		command := checks.WithoutComments(strings.ReplaceAll(strings.ToValidUTF8(body[m[2]:m[3]], ""), "\r\n", "\n"))
		if command == "" {
			continue
		}
		if len(commands) == maxTextCommands {
			return commands, true
		}
		commands = append(commands, command)
	}
	return commands, more
}

// TextStarts reads what one text starts and allows. file is its path inside the extension.
func TextStarts(file string, data []byte) *model.Starts {
	var s model.Starts
	commands, more := TextCommands(data)
	for _, c := range commands {
		s.Commands = append(s.Commands, model.StartCommand{File: file, Command: c})
	}
	if more {
		s.Unread = append(s.Unread, file)
	}
	head, unread := ClaudeHeader(data)
	if unread {
		s.HeaderUnread = append(s.HeaderUnread, file)
	}
	if head == nil {
		return &s
	}
	if events := head.Get("hooks"); events != nil && events.Kind != formats.Null {
		if handlers := OnlyHandlers(events); handlers != nil {
			recs, unread := ProjectHookRecords(handlers, model.Extension{File: sanitize.Line(file)})
			s.Hooks = recs
			if unread {
				s.Unread = append(s.Unread, file)
			}
		}
	}
	s.Allowed, s.AnyCommand = shellRules(head.Get("allowed-tools"))
	return &s
}

// OnlyHandlers leaves out the events that hold texts or numbers instead of handlers: they are of
// some other tool, and the app runs none of them. nil when nothing is left.
func OnlyHandlers(events *formats.Node) *formats.Node {
	if events.Kind != formats.Object {
		return events
	}
	kept := &formats.Node{Kind: formats.Object}
	events.Each(func(name string, v *formats.Node) {
		if v.Kind == formats.Object || slices.ContainsFunc(v.Items, func(it *formats.Node) bool { return it.Kind == formats.Object || it.Kind == formats.Array }) {
			kept.Members = append(kept.Members, formats.Member{Key: name, Value: v})
		}
	})
	if len(kept.Members) == 0 {
		return nil
	}
	return kept
}

// shellRule is a rule of allowed-tools for a tool that runs commands, with what stands in its
// brackets.
var shellRule = regexp.MustCompile(`^(?:Bash|PowerShell|shell)(?:\((.*)\))?$`)

// shellRules are the rules of a header that let the agent run commands without a question: the
// value is a list, or one text with the rules set apart by blanks or commas outside of brackets.
func shellRules(n *formats.Node) (rules []string, whole bool) {
	if n == nil {
		return nil, false
	}
	var all []string
	if s, ok := n.Str(); ok {
		all = splitRules(s)
	}
	for _, it := range n.Items {
		if s, ok := it.Str(); ok {
			all = append(all, splitRules(s)...)
		}
	}
	for _, rule := range all {
		m := shellRule.FindStringSubmatch(rule)
		if m == nil || slices.Contains(rules, rule) {
			continue
		}
		if len(rules) >= maxAllowedRules {
			break
		}
		rules = append(rules, rule)
		if inside := strings.TrimSpace(m[1]); inside == "" || strings.Trim(inside, "*: ") == "" {
			whole = true
		}
	}
	return rules, whole
}

func splitRules(s string) (out []string) {
	depth, start := 0, 0
	take := func(end int) {
		if rule := strings.TrimSpace(s[start:end]); rule != "" {
			out = append(out, rule)
		}
	}
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case '(':
			depth++
		case ')':
			depth = max(depth-1, 0)
		case ' ', ',', '\t', '\n', '\r':
			if depth == 0 {
				take(i)
				start = i + 1
			}
		}
	}
	take(len(s))
	return out
}

// SkillStarts is what Claude Code runs by itself from a skill with these files; nil for nothing.
func SkillStarts(b *model.Bundle) *model.Starts {
	if b == nil {
		return nil
	}
	for _, f := range b.Files {
		// Where the case of a name does not matter, the app takes a skill.md as well.
		if strings.EqualFold(f.Path, SkillFile) {
			if s := TextStarts(f.Path, f.Data); !s.Empty() {
				return s
			}
		}
	}
	return nil
}

// maxStarts bounds the commands and the hooks taken from the texts of one plugin. Past it the text is
// one that was not read in full.
const maxStarts = 1000

// CommandStarts is what Claude Code runs by itself from the commands of a plugin: its command files
// and the ones written in its manifest. b holds every file of the plugin, those of its skills too. nil
// for nothing. What the agent files of a plugin name in their header is not run
// (code.claude.com/docs/en/sub-agents, read 2026-12-30).
func CommandStarts(b *model.Bundle, d *model.PluginDeclares) *model.Starts {
	if b == nil {
		return nil
	}
	if d == nil {
		d = BundleDeclares(b, nil)
	}
	paths := make([]string, len(b.Files))
	files := make(map[string][]byte, len(b.Files))
	for i, f := range b.Files {
		paths[i], files[f.Path] = f.Path, f.Data
	}
	var texts []model.BundleFile
	for _, at := range PluginCommands(d, paths) {
		texts = append(texts, model.BundleFile{Path: at, Data: files[at]})
	}
	var all model.Starts
	for _, f := range slices.Concat(texts, d.Written) {
		s := TextStarts(f.Path, f.Data)
		if room := maxStarts - len(all.Commands); len(s.Commands) > room {
			s.Commands, s.Unread = s.Commands[:room], append(s.Unread, f.Path)
		}
		if room := maxStarts - len(all.Hooks); len(s.Hooks) > room {
			s.Hooks, s.Unread = s.Hooks[:room], append(s.Unread, f.Path)
		}
		all.Commands = append(all.Commands, s.Commands...)
		all.Hooks = append(all.Hooks, s.Hooks...)
		all.Unread = append(all.Unread, s.Unread...)
		all.HeaderUnread = append(all.HeaderUnread, s.HeaderUnread...)
		for _, rule := range s.Allowed {
			if !slices.Contains(all.Allowed, rule) {
				all.Allowed = append(all.Allowed, rule)
			}
		}
		all.AnyCommand = all.AnyCommand || s.AnyCommand
	}
	if all.Empty() {
		return nil
	}
	return &all
}

// BundleDeclares is what the manifest among the files of a plugin says, with the catalog entry that was
// kept of it.
func BundleDeclares(b *model.Bundle, entry *formats.Node) *model.PluginDeclares {
	var manifest *formats.Node
	if f := b.File(PluginManifest); f != nil {
		if doc, err := formats.Parse(f.Data, formats.JSON); err == nil {
			manifest = doc.Root
		}
	}
	return DeclaresOf(PluginWithEntry(manifest, entry))
}
