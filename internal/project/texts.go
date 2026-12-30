package project

import (
	"path"
	"regexp"
	"sort"
	"strings"

	"github.com/gitua-dev/purrmit/internal/clients"
	"github.com/gitua-dev/purrmit/internal/formats"
	"github.com/gitua-dev/purrmit/internal/launch"
	"github.com/gitua-dev/purrmit/internal/model"
	"github.com/gitua-dev/purrmit/internal/sanitize"
	"github.com/gitua-dev/purrmit/internal/textfile"
)

// textFiles are the files at the root of a project that an app gives its agent as instructions.
var textFiles = []struct{ app, at string }{
	{ClaudeCode, "CLAUDE.md"},
	{ClaudeCode, ".claude/CLAUDE.md"},
	{ClaudeCode, "CLAUDE.local.md"},
	{"Codex", "AGENTS.md"},
	{"Codex", "AGENTS.override.md"},
	{ClaudeCode, ".claude/AGENTS.md"},
	{"Gemini CLI", "GEMINI.md"},
	{"Cursor", ".cursorrules"},
	{"VS Code", ".github/copilot-instructions.md"},
}

// textDirs are the folders whose texts an app reads.
var textDirs = []struct {
	app, dir string
	kind     TextKind
}{
	{ClaudeCode, ".claude/rules", Rule},
	{ClaudeCode, ".claude/agents", AgentText},
	{ClaudeCode, ".claude/commands", CommandText},
	{ClaudeCode, ".claude/output-styles", Rule},
	{"Cursor", ".cursor/rules", Rule},
	{"Cursor", ".cursor/commands", CommandText},
	{"Cursor", ".cursor/agents", AgentText},
	{"VS Code", ".github/instructions", Rule},
	{"VS Code", ".github/prompts", CommandText},
	{"VS Code", ".github/agents", AgentText},
	{"Antigravity", ".agents/rules", Rule},
	{"Antigravity", ".agents/workflows", CommandText},
}

// skillDirs are the folders of a project an app takes skills from.
var skillDirs = []struct{ app, dir string }{
	{ClaudeCode, claudeSkills},
	{"Codex", ".agents/skills"},
	{"Codex", ".codex/skills"},
	{"Cursor", ".cursor/skills"},
	{"VS Code", ".github/skills"},
	{"Gemini CLI", ".gemini/skills"},
	{"OpenCode", ".opencode/skills"},
	{"OpenCode", ".opencode/skill"},
}

// maxTexts bounds the texts of one project.
const maxTexts = 2000

func (p *Project) texts() {
	for _, t := range textFiles {
		for _, at := range p.spelled(t.at) {
			p.instructions(t.app, at, 0, map[string]bool{})
		}
	}
	for _, d := range textDirs {
		for _, f := range p.tree.under(d.dir) {
			switch strings.ToLower(path.Ext(f.Path)) {
			case ".md", ".mdc", ".markdown":
			default:
				continue
			}
			data, ok := p.file(d.app, f.Path, d.kind == AgentText)
			if !ok {
				continue
			}
			p.addText(Text{Kind: d.kind, Path: f.Path, Real: data.Path})
			if d.app == ClaudeCode && d.kind != Rule {
				p.header(d.app, f.Path, data, d.kind == AgentText)
			}
		}
	}
	for _, d := range skillDirs {
		p.skills(d.app, d.dir)
	}
}

// addText adds a text once; false when it is known already or there are too many.
func (p *Project) addText(t Text) bool {
	for _, have := range p.Texts {
		if have.Path == t.Path || have.Kind == Skill && t.Kind == Skill && strings.EqualFold(have.Real, t.Real) {
			return false
		}
	}
	if len(p.Texts) >= maxTexts {
		p.Cut = true
		return false
	}
	p.Texts = append(p.Texts, t)
	return true
}

// maxImports is how far a text that takes in another is followed (memory, "Import additional
// files": four hops).
const maxImports = 4

// importRef is `@path` in a text; code is what is not looked at.
var (
	importRef = regexp.MustCompile(`(?:^|[\s(])@([^\s` + "`" + `]+)`)
	codeSpan  = regexp.MustCompile("(?s)```.*?(```|$)|`[^`\n]*`")
)

// instructions adds a text and the files of the project it takes in with `@path`.
func (p *Project) instructions(app, at string, depth int, seen map[string]bool) {
	f, ok := p.file(app, at, false)
	if !ok || seen[f.Path] {
		return
	}
	seen[f.Path] = true
	p.addText(Text{Kind: Instructions, Path: at, Real: f.Path})
	if app != ClaudeCode && app != "Gemini CLI" && !strings.EqualFold(path.Base(at), "AGENTS.md") || depth >= maxImports {
		return
	}
	text := codeSpan.ReplaceAllString(string(f.Data), " ")
	refs := importRef.FindAllStringSubmatch(text, maxImported+1)
	if len(refs) > maxImported {
		p.Unread = append(p.Unread, Unread{App: app, File: at, Part: true})
		refs = refs[:maxImported]
	}
	for _, m := range refs {
		for _, ref := range []string{m[1], strings.TrimRight(m[1], ".,;:!?)]}\"'")} {
			to, ok := inside(path.Dir(f.Path), ref)
			if !ok || to == "" {
				continue
			}
			if _, s := p.tree.at(to); s == read || s == listed || s == unread {
				p.instructions(app, to, depth+1, seen)
				break
			}
		}
	}
}

// skills adds the skills of a folder: every folder in it with a SKILL.md, outermost only.
func (p *Project) skills(app, dir string) {
	files := p.tree.under(dir)
	var tops []string
	inTop := func(at string) bool {
		for _, top := range tops {
			if strings.HasPrefix(at, top+"/") {
				return true
			}
		}
		return false
	}
	sort.SliceStable(files, func(i, j int) bool {
		return strings.Count(files[i].Path, "/") < strings.Count(files[j].Path, "/")
	})
	for _, f := range files {
		if !strings.EqualFold(path.Base(f.Path), clients.SkillFile) || inTop(path.Dir(f.Path)) {
			continue
		}
		top := path.Dir(f.Path)
		data, ok := p.file(app, f.Path, false)
		if !ok {
			continue
		}
		tops = append(tops, top)
		real := path.Dir(f.Real)
		if !p.addText(Text{Kind: Skill, Path: top, Real: real}) {
			continue
		}
		if path.Dir(data.Path) != real {
			// The text itself lies elsewhere in the project.
			p.addText(Text{Kind: Rule, Path: f.Path, Real: data.Path})
		}
		if app == ClaudeCode {
			p.header(app, f.Path, data, false)
		}
	}
	for _, f := range files {
		if !inTop(f.Path) {
			continue
		}
		switch real, s := p.tree.at(f.Path); s {
		case listed:
			if !textfile.ImageName(real) && !textfile.DataName(real) {
				p.wants[real] = true
			}
		case read:
			p.Files = append(p.Files, real)
		}
	}
}

// header reads the header of a text. One that names something to start and cannot be read is told.
func (p *Project) header(app, file string, data *model.BundleFile, agent bool) {
	if !agent {
		p.textCommands(app, file, data)
	}
	head, unreadable := clients.Frontmatter(data.Data), clients.FrontmatterUnread(data.Data)
	if app == ClaudeCode {
		head, unreadable = clients.ClaudeHeader(data.Data)
	}
	if unreadable {
		p.notAll(app, file)
		return
	}
	p.frontmatter(app, file, head, agent)
}

// Events of a part that starts because a text is used.
const (
	SkillUsed   = "SkillUsed"
	CommandUsed = "CommandUsed"
)

// textCommands adds the commands Claude Code runs as it loads a skill or a command file.
func (p *Project) textCommands(app, file string, data *model.BundleFile) {
	commands, more := clients.TextCommands(data.Data)
	if more {
		p.Unread = append(p.Unread, Unread{App: app, File: file, Starts: true, Part: true})
	}
	event := CommandUsed
	if strings.EqualFold(path.Base(file), clients.SkillFile) {
		event = SkillUsed
	}
	for _, line := range commands {
		if p.textStarts++; p.textStarts > maxTextStarts {
			p.Unread = append(p.Unread, Unread{App: app, File: file, Starts: true, Part: true})
			break
		}
		line = p.textLine(file)(line)
		_, name := launch.HookProgram(sanitize.Block(line), nil)
		concealed := sanitize.Conceals(line)
		p.addPart(Part{App: app, Kind: Hook, File: file, Of: textName(file), Text: true, Ext: model.Extension{
			Kind: model.KindHook, Name: sanitize.Line(name), Scope: model.ScopeProject, File: sanitize.Line(file),
			Program: sanitize.Line(name),
			Launch:  &model.Launch{Command: line, Concealed: concealed},
			Events:  []model.HookEvent{{Name: event, Command: line, Concealed: concealed}},
		}})
	}
}

// maxTextStarts bounds the commands taken from the texts of one project.
const maxTextStarts = 1000

// textLine writes the folders a command of a text names by a variable as folders of the project.
func (p *Project) textLine(file string) func(string) string {
	dir, plugin, in := path.Dir(file), p.pluginAt, p.inPlugin
	return func(line string) string {
		line = fromSkill(dir, line)
		if in {
			line = inPluginFolder(plugin, line)
		}
		return line
	}
}

// skillDir is how a command of a skill names a file by the skill's own folder.
var skillDir = regexp.MustCompile(`\$\{CLAUDE_SKILL_DIR\}((?:/[\w.-]+)*)`)

// fromSkill writes the files a command names by the folder of its skill as files of the project. One
// outside of the project stays as it is.
func fromSkill(dir, line string) string {
	return skillDir.ReplaceAllStringFunc(line, func(m string) string {
		at := path.Join(dir, strings.TrimPrefix(m, "${CLAUDE_SKILL_DIR}"))
		if at == ".." || strings.HasPrefix(at, "../") {
			return m
		}
		return "${CLAUDE_PROJECT_DIR}/" + at
	})
}

// textName is the name a skill, a command or an agent goes by.
func textName(file string) string {
	if strings.EqualFold(path.Base(file), clients.SkillFile) {
		return sanitize.Line(path.Base(path.Dir(file)))
	}
	return sanitize.Line(strings.TrimSuffix(path.Base(file), path.Ext(file)))
}

// frontmatter adds what the header of a skill, a command or an agent starts: hooks while it is in
// use, and the servers of an agent (code.claude.com/docs/en/hooks, "Hooks in skills and agents",
// sub-agents, read 2026-12-26).
func (p *Project) frontmatter(app, file string, head *formats.Node, agent bool) {
	if head == nil {
		return
	}
	of := textName(file)
	p.hookMap(app, file, of, head.Get("hooks"), p.textLine(file))
	if !agent {
		return
	}
	switch servers := head.Get("mcpServers"); {
	case servers == nil:
	case servers.Kind == formats.Object:
		p.addServers(app, file, of, servers)
	case servers.Kind == formats.Array:
		// A name alone is a server from elsewhere.
		for _, it := range servers.Items {
			if it.Kind == formats.Object {
				p.addServers(app, file, of, it)
			}
		}
	}
}

// Markers of a folder with files of its own for an app.
var (
	nestedFile = regexp.MustCompile(`(?i)^(.+)/(CLAUDE\.md|CLAUDE\.local\.md|AGENTS\.md|GEMINI\.md|\.mcp\.json|\.cursorrules|opencode\.jsonc?)$`)
	nestedDir  = regexp.MustCompile(`(?i)^(.+?)/(\.claude/(settings(\.local)?\.json$|skills/|rules/|agents/|commands/|CLAUDE\.md$)|\.agents/(skills/|rules/|hooks\.json$|mcp_config\.json$)|\.cursor/(mcp\.json$|hooks\.json$|rules/|skills/)|\.codex/(config\.toml$|hooks\.json$|skills/)|\.vscode/mcp\.json$|\.gemini/(settings\.json$|skills/)|\.opencode/|\.github/(hooks/|copilot/|mcp\.json$|lsp\.json$)|\.devin/)`)
	agentDir   = regexp.MustCompile(`(?i)^\.(claude|agents|cursor|codex|gemini|opencode|github|devin)(/|$)`)
)

// AgentFolder reports a path inside a folder that belongs to an app, at the root or deeper down:
// what lies there is part of a project, not a thing somebody offers.
func AgentFolder(at string) bool {
	for at != "" {
		if agentDir.MatchString(at) {
			return true
		}
		_, rest, ok := strings.Cut(at, "/")
		if !ok {
			return false
		}
		at = rest
	}
	return false
}

// nested counts the folders deeper down that an app opened there would read files of.
func (p *Project) nested() {
	dirs := map[string]bool{}
	for _, f := range p.tree.paths {
		if !openable(f) {
			continue
		}
		for _, re := range []*regexp.Regexp{nestedDir, nestedFile} {
			if m := re.FindStringSubmatch(f); m != nil && !AgentFolder(m[1]) {
				dirs[strings.ToLower(m[1])] = true
				break
			}
		}
	}
	p.Nested = len(dirs)
}
