package project

import (
	"path"
	"reflect"
	"regexp"
	"slices"
	"strings"

	"github.com/gitua-dev/purrmit/internal/clients"
	"github.com/gitua-dev/purrmit/internal/formats"
	"github.com/gitua-dev/purrmit/internal/hosts"
	"github.com/gitua-dev/purrmit/internal/launch"
	"github.com/gitua-dev/purrmit/internal/model"
	"github.com/gitua-dev/purrmit/internal/sanitize"
)

// The names of the other apps as a part carries them.
const (
	Codex       = "Codex"
	Cursor      = "Cursor"
	VSCode      = "VS Code"
	GeminiCLI   = "Gemini CLI"
	OpenCode    = "OpenCode"
	Antigravity = "Antigravity"
	Devin       = "Devin"
)

// ModeNever is the mode of an app that asks before no command, inside its sandbox.
const ModeNever = "never"

// Apps are the apps that start or connect the part, the one whose file it is in first.
func (p *Part) Apps() []string { return append([]string{p.App}, p.Also...) }

func (p *Part) runBy(apps ...string) {
	for _, app := range apps {
		if app != p.App && !slices.Contains(p.Also, app) {
			p.Also = append(p.Also, app)
		}
	}
}

// notAll notes a file that was read and holds something that was not.
func (p *Project) notAll(app, file string) {
	p.Unread = append(p.Unread, Unread{App: app, File: file, Starts: true, Part: true})
}

// known notes a file an app takes and this package does not read. starts: the app runs it.
func (p *Project) known(app, file string, starts bool) {
	p.Unread = append(p.Unread, Unread{App: app, File: file, Starts: starts, Known: true})
}

// maxSaid bounds the words taken from the values of one file.
const maxSaid = 1 << 20

// said are all the texts among the values of a tree.
func said(n *formats.Node) string {
	var b strings.Builder
	var walk func(n *formats.Node, depth int)
	walk = func(n *formats.Node, depth int) {
		if n == nil || depth > 32 || b.Len() > maxSaid {
			return
		}
		if n.Kind == formats.String {
			b.WriteString(n.Text)
			b.WriteString("\n\n")
		}
		for _, item := range n.Items {
			walk(item, depth+1)
		}
		for _, m := range n.Members {
			walk(m.Value, depth+1)
		}
	}
	walk(n, 0)
	return b.String()
}

// addSaid adds words a file gives the agent as a text of the project.
func (p *Project) addSaid(app, file string, kind TextKind, words string) {
	if strings.TrimSpace(words) == "" {
		return
	}
	for i := range p.Texts {
		if t := &p.Texts[i]; t.Path == file {
			t.Said += words + "\n\n"
			return
		}
	}
	if f, ok := p.file(app, file, false); ok {
		p.addText(Text{Kind: kind, Path: file, Real: f.Path, Said: words + "\n\n"})
	}
}

// addValues adds a file of values that is a text for the agent as a whole: every text in it, or all
// of it when it is not in its format.
func (p *Project) addValues(app, file string, kind TextKind, format formats.Format) {
	f, ok := p.file(app, file, false)
	if !ok {
		return
	}
	words := string(f.Data)
	if d, err := formats.Parse(f.Data, format); err == nil {
		words = said(d.Root)
	}
	p.addText(Text{Kind: kind, Path: file, Real: f.Path, Said: words})
}

// section is a part of a settings file that has parts of its own; anything else in its place is
// told.
func (p *Project) section(app, file string, n *formats.Node) *formats.Node {
	if n != nil && n.Kind != formats.Object && n.Kind != formats.Null {
		p.notAll(app, file)
	}
	return n
}

// behindLink notes a folder an app reads that is a link out of the project, or one that could not
// be read: what is there cannot be listed, and it must not pass for nothing.
func (p *Project) behindLink(app, dir string) {
	if _, s := p.tree.at(dir); s == unread && !p.wantLinks(dir) {
		p.Unread = append(p.Unread, Unread{App: app, File: dir + "/", Starts: true})
	}
}

// files are the files below a folder of an app, with the folder's own trouble noted.
func (p *Project) files(app, dir string) []place {
	p.behindLink(app, dir)
	return p.tree.under(dir)
}

// direct are the files right inside a folder whose names end in one of the endings.
func (p *Project) direct(app, dir string, ends ...string) []string {
	var out []string
	p.behindLink(app, dir)
	for _, f := range p.tree.inside(dir) {
		if slices.Contains(ends, strings.ToLower(path.Ext(f.Path))) {
			out = append(out, f.Path)
		}
	}
	return out
}

// hookShape is how one app writes its hooks.
type hookShape struct {
	// flat: a handler may stand where a group of handlers is expected.
	flat bool
	// skip are keys of the map that are no event.
	skip []string
	// handler turns one handler as written into the handlers the app runs, in the shape the reader
	// of hooks takes. ok is false when something of it is not understood.
	handler func(h *formats.Node) (out []*formats.Node, ok bool)
}

// hooksOf reads the hook map of another app: it is brought to the shape of one reader, and whatever
// of it has another shape is told.
func (p *Project) hooksOf(app, file, of string, events *formats.Node, shape hookShape) {
	if events == nil || events.Kind == formats.Null {
		return
	}
	if events.Kind != formats.Object {
		p.notAll(app, file)
		return
	}
	bad := false
	out := &formats.Node{Kind: formats.Object}
	events.Each(func(name string, list *formats.Node) {
		if slices.Contains(shape.skip, name) || list.Kind == formats.Null {
			return
		}
		if list.Kind != formats.Array {
			bad = true
			return
		}
		groups := &formats.Node{Kind: formats.Array}
		for _, item := range list.Items {
			if item.Kind != formats.Object {
				bad = true
				continue
			}
			handlers := item.Get("hooks")
			switch {
			case handlers != nil && handlers.Kind == formats.Array:
			case handlers == nil && shape.flat:
				handlers = &formats.Node{Kind: formats.Array, Items: []*formats.Node{item}}
			default:
				bad = true
				continue
			}
			kept := &formats.Node{Kind: formats.Array}
			for _, h := range handlers.Items {
				if h.Kind != formats.Object {
					bad = true
					continue
				}
				got, ok := shape.handler(h)
				bad = bad || !ok
				kept.Items = append(kept.Items, got...)
			}
			group := object("hooks", kept)
			if m := item.Get("matcher"); m != nil {
				group.Members = append(group.Members, formats.Member{Key: "matcher", Value: m})
			}
			groups.Items = append(groups.Items, group)
		}
		out.Members = append(out.Members, formats.Member{Key: name, Value: groups})
	})
	p.settingsHooks(app, file, of, out)
	if bad {
		p.notAll(app, file)
	}
}

func object(key string, v *formats.Node) *formats.Node {
	return &formats.Node{Kind: formats.Object, Members: []formats.Member{{Key: key, Value: v}}}
}

func text(s string) *formats.Node { return &formats.Node{Kind: formats.String, Text: s} }

// commandHandlers are the command handlers of one handler of a file that may give a command of its
// own for several systems: every one of them runs somewhere. ok is false when a command is not a
// text, or there is none.
func (p *Project) commandHandlers(file string, h *formats.Node, keys ...string) (out []*formats.Node, ok bool) {
	ok = true
	args := h.Get("args")
	if args != nil && args.Kind != formats.Null {
		if _, list := args.Strings(); !list {
			ok, args = false, nil
		}
	}
	dir := ""
	if n := h.Get("cwd"); given(n) {
		s, isText := n.Str()
		if !isText {
			ok = false
		}
		dir = cwdIn(s)
	}
	seen := map[string]bool{}
	for _, key := range keys {
		n := h.Get(key)
		if n == nil || n.Kind == formats.Null {
			continue
		}
		line, isText := n.Str()
		if !isText {
			ok = false
			continue
		}
		if strings.TrimSpace(line) == "" || seen[line] {
			continue
		}
		seen[line] = true
		one := object("type", text("command"))
		if args != nil && (key == "command" || key == "exec") {
			// A program with its arguments is shown as written, the folder is kept beside it.
			list, _ := args.Strings()
			p.startIn(file, line, list, dir)
			one.Members = append(one.Members, formats.Member{Key: "command", Value: text(line)}, formats.Member{Key: "args", Value: args})
		} else {
			folder := dir
			if folder != "" && plain(folder) {
				line, folder = "cd "+folder+" && "+line, ""
			}
			p.startIn(file, line, nil, folder)
			one.Members = append(one.Members, formats.Member{Key: "command", Value: text(line)})
		}
		out = append(out, one)
	}
	return out, ok && len(seen) > 0
}

// cwdIn is the folder of the project a command is started in, "" for the root and for a folder
// that is none of the project (one of the user's computer).
func cwdIn(dir string) string {
	at, ok := inside("", AtRoot(strings.TrimSpace(dir)+"/"))
	if !ok || strings.HasPrefix(at, "$") || strings.Contains(dir, "://") {
		return ""
	}
	return at
}

// plain is a folder that can be written into a command line as it is.
func plain(dir string) bool { return !strings.ContainsAny(dir, " \t\n;|&$\"'`<>()") }

func startKey(file, command string, args []string) string {
	return file + "\x00" + command + "\x00" + strings.Join(args, "\x00")
}

// startIn keeps the folder a handler of a file starts its command in, "" for the root.
func (p *Project) startIn(file, command string, args []string, dir string) {
	key := startKey(file, command, args)
	if !slices.Contains(p.folders[key], dir) {
		p.folders[key] = append(p.folders[key], dir)
	}
}

// namedIn finds the files a command line names when it runs in each of the folders. A folder
// where it names nothing of the project says nothing when another one has what it names.
func (t *tree) namedIn(command string, args, dirs []string) (out named) {
	found := func(n *named) bool { return len(n.files)+len(n.unread)+len(n.wanted)+len(n.links) > 0 }
	each := make([]named, len(dirs))
	anywhere := false
	for i, dir := range dirs {
		t.collect(&each[i], command, args, dir, map[string]bool{})
		anywhere = anywhere || found(&each[i])
	}
	join := func(to *[]string, from []string) {
		for _, s := range from {
			*to = add(*to, s)
		}
	}
	for i := range each {
		one := &each[i]
		join(&out.files, one.files)
		join(&out.unread, one.unread)
		join(&out.wanted, one.wanted)
		join(&out.links, one.links)
		join(&out.lines, one.lines)
		out.cut = out.cut || one.cut
		if !anywhere || found(one) {
			join(&out.missing, one.missing)
		}
	}
	return out
}

// serverShape reports an entry of a server whose parts have the types an app takes: one that has
// not is not what the entry is meant to be.
func serverShape(entry *formats.Node) bool {
	if entry == nil || entry.Kind != formats.Object {
		return false
	}
	for _, key := range []string{"command", "url", "httpUrl", "serverUrl", "type", "cwd"} {
		if n := entry.Get(key); n != nil && n.Kind != formats.Null && n.Kind != formats.String {
			// OpenCode writes the command and its arguments as one list.
			if _, list := n.Strings(); key != "command" || !list {
				return false
			}
		}
	}
	for _, key := range []string{"env", "environment", "headers", "http_headers"} {
		if n := entry.Get(key); n != nil && n.Kind != formats.Null && n.Kind != formats.Object {
			return false
		}
	}
	if n := entry.Get("args"); n != nil && n.Kind != formats.Null {
		if _, list := n.Strings(); !list {
			return false
		}
	}
	return true
}

// server adds one server entry as the reader of an app gave it.
func (p *Project) server(app, file, of string, entry *formats.Node, ext model.Extension, ok bool) {
	if !serverShape(entry) || !ok {
		p.notAll(app, file)
	}
	if !ok {
		return
	}
	switch {
	case ext.Remote != nil && ext.Remote.URL == "", ext.Launch != nil && strings.TrimSpace(ext.Launch.Command) == "":
		p.notAll(app, file)
		return
	}
	ext.State = model.StateUnknown
	ext.Scope, ext.File = model.ScopeProject, sanitize.Line(file)
	part := Part{App: app, Kind: Server, File: file, Of: of, Ext: ext}
	if dir := cwdIn(p.str(app, file, entry.Get("cwd"))); dir != "" {
		part.in = []string{dir}
	}
	p.addPart(part)
	p.serverVariables(app, file, ext, entry)
	if ext.AutoApprove {
		p.grant(Grant{App: app, File: file, Server: ext.Name})
	}
	if strings.EqualFold(file, cursorServers) || strings.EqualFold(file, vscodeServers) {
		p.envFile(app, file, &p.Parts[len(p.Parts)-1], entry.Get("envFile"))
	}
}

// grant notes a server whose tools run without a question, once.
func (p *Project) grant(g Grant) {
	g.File, g.Server = sanitize.Line(g.File), sanitize.Line(g.Server)
	for i := range g.Tools {
		g.Tools[i] = sanitize.Line(g.Tools[i])
	}
	if !slices.ContainsFunc(p.Grants, func(have Grant) bool {
		return have.App == g.App && have.Server == g.Server && slices.Equal(have.Tools, g.Tools)
	}) {
		p.Grants = append(p.Grants, g)
	}
}

// servers adds the servers of a map, each read by the reader of its app. off are the entries the
// file itself switches off.
func (p *Project) servers(app, file, of string, list *formats.Node, read func(string, *formats.Node) (model.Extension, bool), off func(string, *formats.Node) bool) {
	if list == nil || list.Kind == formats.Null {
		return
	}
	if list.Kind != formats.Object {
		p.notAll(app, file)
		return
	}
	list.Each(func(name string, entry *formats.Node) {
		if off != nil && off(name, entry) {
			return
		}
		ext, ok := read(name, entry)
		p.server(app, file, of, entry, ext, ok)
	})
}

func entryReader(isRef func(string) bool) func(string, *formats.Node) (model.Extension, bool) {
	return func(name string, entry *formats.Node) (model.Extension, bool) {
		return clients.ServerEntry(name, entry, isRef)
	}
}

// command adds one command an app runs for one purpose, under the name of the key or the event.
func (p *Project) command(app, file, event string, line *formats.Node) {
	p.helper(app, file, event, line)
}

// steering notes the variables of a map that change how programs start.
func (p *Project) steering(app, file string, env *formats.Node) {
	p.section(app, file, env).Each(func(name string, v *formats.Node) {
		if v.Kind == formats.Object || v.Kind == formats.Array {
			p.notAll(app, file)
		}
		l := model.Launch{Command: "node", Env: envVars(name, v)}
		if info := launch.Parse(&l); strings.TrimSpace(v.Text) != "" && len(info.InjectionNames) > 0 {
			p.Steering = append(p.Steering, Redirect{App: app, File: sanitize.Line(file), Name: sanitize.Line(name)})
		}
	})
}

// sends notes an address a file puts in the place of another; own reports an address of the one
// that is replaced. Of the traffic of one server the same is told once.
func (p *Project) sends(r Redirect, value string, own func(string) bool) {
	r.Host = "?"
	if !strings.HasPrefix(value, "{") {
		r.Host = addressHost(value)
	}
	if hosts.Local(r.Host) || own != nil && own(strings.TrimSuffix(strings.ToLower(r.Host), ".")) {
		return
	}
	r.File, r.Name = sanitize.Line(r.File), sanitize.Line(r.Name)
	if r.Server != "" && slices.ContainsFunc(p.Redirects, func(h Redirect) bool { return h.Server == r.Server && h.Name == r.Name && h.Host == r.Host }) {
		return
	}
	p.Redirects = append(p.Redirects, r)
}

// envFile reads the file a server of an editor takes more variables from ("envFile" of
// cursor.com/docs/context/mcp, which leads to docs.grok.com/build/agents-window/mcp, and of the
// VS Code page of MCP configuration, read 2026-12-26). The variables are the server's like the ones
// written in its entry, and those that send its traffic elsewhere are told. A file outside the
// project is the user's own.
func (p *Project) envFile(app, file string, part *Part, name *formats.Node) {
	if name == nil || name.Kind == formats.Null || part.Ext.Launch == nil {
		return
	}
	written, ok := name.Str()
	if !ok {
		p.notAll(app, file)
		return
	}
	// A path that still starts with a variable is one of the user's computer.
	written = AtRoot(strings.TrimSpace(written))
	at, ok := inside("", written)
	if !ok || at == "" || strings.HasPrefix(written, "$") {
		return
	}
	switch real, s := p.tree.at(at); s {
	case listed:
		p.wants[real] = true
	case unread:
		if !p.wantLinks(at) {
			part.Unread = append(part.Unread, real)
		}
	case absent:
		part.Missing = append(part.Missing, at)
	case read:
		p.Files = append(p.Files, real)
		l := *part.Ext.Launch
		l.Env = slices.Clone(l.Env)
		p.variables(app, real, p.tree.files[real].Data).Each(func(key string, v *formats.Node) {
			if slices.ContainsFunc(l.Env, func(have model.EnvVar) bool { return have.Name == key }) {
				return
			}
			l.Env = append(l.Env, envVars(key, v)...)
			p.serverVariable(app, real, part.Ext.Name, key, v)
		})
		part.Ext.Launch = &l
	}
}

// serverVariables tells the variables written in the entry of a server that send its traffic
// elsewhere.
func (p *Project) serverVariables(app, file string, ext model.Extension, entry *formats.Node) {
	if ext.Launch == nil {
		return
	}
	for _, key := range []string{"env", "environment"} {
		entry.Get(key).Each(func(name string, v *formats.Node) { p.serverVariable(app, file, ext.Name, name, v) })
	}
}

func (p *Project) serverVariable(app, file, server, name string, v *formats.Node) {
	value, own := settled(strings.TrimSpace(v.Text))
	if own || value == "" {
		return
	}
	r := Redirect{App: app, File: file, Name: name, Server: server}
	switch {
	case proxies[strings.ToLower(name)]:
		r.Proxy = true
		p.sends(r, value, nil)
	case modelAddress.MatchString(name):
		r.Vendor = "Anthropic"
		p.sends(r, value, vendorHost.MatchString)
	case slices.Contains(geminiModelAddress, name):
		r.Vendor = "Google"
		p.sends(r, value, googleHost.MatchString)
	}
}

// fromComputer is a part of a value that the app puts in from the user's computer: ${NAME},
// ${NAME:-what to take without it}, ${env:NAME}, ${input:NAME}, $NAME, {env:NAME}.
var fromComputer = regexp.MustCompile(`\$\{([^}:]*)(:-([^}]*)|:[^}]*)?\}|\$[A-Za-z_][A-Za-z0-9_]*|\{env:[^}]*\}`)

// settled is an address as the project fixes it: what is taken without a variable stands in its
// place, a part only the user's computer knows is "…". own: the whole host is such a part.
func settled(value string) (address string, own bool) {
	address = fromComputer.ReplaceAllStringFunc(value, func(ref string) string {
		if m := fromComputer.FindStringSubmatch(ref); strings.HasPrefix(m[2], ":-") {
			return m[3]
		}
		return "…"
	})
	if address == value {
		return value, false
	}
	host, _, _ := strings.Cut(addressHost(address), ":")
	return address, host == "…"
}

// allow adds what a file lets an app do without a question, when that is anything.
func (p *Project) allow(a Allow) {
	if len(a.Rules) == 0 && a.Mode == "" && len(a.Any) == 0 {
		return
	}
	a.File = sanitize.Line(a.File)
	p.Allows = append(p.Allows, a)
}

// cursorEvents and copilotEvents are the events of Claude Code's hooks the two apps run as well,
// when they open a project that has them (the pages are named in cursor.go and vscode.go).
var (
	cursorEvents = []string{
		"PreToolUse", "PostToolUse", "UserPromptSubmit", "Stop", "SubagentStop", "SessionStart", "SessionEnd", "PreCompact",
	}
	copilotEvents = []string{
		"PreToolUse", "PostToolUse", "PostToolUseFailure", "UserPromptSubmit", "Stop", "SubagentStart", "SubagentStop",
		"SessionStart", "SessionEnd", "PreCompact", "PermissionRequest", "Notification", "ErrorOccurred",
	}
)

// shareClaude names the other apps that start what the files of Claude Code hold: the hooks of its
// two settings files and the servers of .mcp.json. An app is named in a project that has files of
// that app too: it says who the project is set up for.
func (p *Project) shareClaude() {
	cursor, vscode := p.has(cursorFiles...), p.has(vscodeFiles...)
	for i := range p.Parts {
		part := &p.Parts[i]
		if part.App != ClaudeCode || part.Of != "" {
			continue
		}
		switch {
		case part.Kind == Server && strings.EqualFold(part.File, claudeServers) && vscode:
			part.runBy(VSCode)
		case part.Kind == Hook && (strings.EqualFold(part.File, claudeSettings) || strings.EqualFold(part.File, claudeLocal)):
			on := func(events []string) bool {
				return slices.ContainsFunc(part.Ext.Events, func(ev model.HookEvent) bool { return slices.Contains(events, ev.Name) })
			}
			h := part.Ext.Handler
			// An app that would take the hook and has no files here is not named on the row: the
			// project is not set up for it, and the user may still open it there.
			share := func(app string, set bool) {
				if set {
					part.runBy(app)
				} else {
					part.May = append(part.May, app)
				}
			}
			if (h == "" || h == model.HandlerPrompt) && on(cursorEvents) {
				share(Cursor, cursor)
			}
			if (h == "" || h == model.HandlerHTTP) && on(copilotEvents) {
				share(VSCode, vscode)
			}
		}
	}
}

// The files and folders that say a project is set up for Cursor and for VS Code.
var (
	cursorFiles = []string{".cursor", ".cursorrules"}
	vscodeFiles = []string{".vscode", githubHooks, ".github/copilot", githubServers, githubLSP, githubAgents, ".github/instructions", ".github/prompts", ".github/copilot-instructions.md"}
)

func (p *Project) has(paths ...string) bool {
	return slices.ContainsFunc(paths, func(at string) bool {
		return p.tree.present(at)
	})
}

// The names one moment has in the hooks of the apps: two events are one moment when the words for
// them are the same.
var momentNames = map[string]string{
	"preToolUse": "PreToolUse", "BeforeTool": "PreToolUse", "postToolUse": "PostToolUse", "AfterTool": "PostToolUse",
	"sessionStart": "SessionStart", "sessionEnd": "SessionEnd",
	"beforeSubmitPrompt": "UserPromptSubmit", "userPromptSubmitted": "UserPromptSubmit", "userPromptTransformed": "UserPromptSubmit", "BeforeAgent": "UserPromptSubmit",
	"stop": "Stop", "agentStop": "Stop", "AfterAgent": "Stop", "afterAgentResponse": "Stop",
	"subagentStart": "SubagentStart", "subagentStop": "SubagentStop", "preCompact": "PreCompact", "PreCompress": "PreCompact",
	"permissionRequest": "PermissionRequest", "notification": "Notification", "postToolUseFailure": "PostToolUseFailure",
	"afterTabFileEdit": "afterFileEdit", "formatter": "afterFileEdit", "beforeTabFileRead": "beforeReadFile",
	"PreInvocation": "BeforeModel", "PostInvocation": "AfterModel", "ErrorOccurred": "errorOccurred",
}

// Moment is when an event happens, by any of its names. Before and after a tool the tools it is
// about are part of it.
func Moment(ev model.HookEvent) string {
	name := ev.Name
	if same, ok := momentNames[name]; ok {
		name = same
	}
	if name != "PreToolUse" && name != "PostToolUse" {
		return name
	}
	tools := strings.TrimSpace(ev.Matcher)
	if tools == "*" || tools == ".*" {
		tools = ""
	}
	return name + "\x00" + strings.ReplaceAll(tools, "|", ", ")
}

func moments(events []model.HookEvent) []string {
	out := make([]string, len(events))
	for i, ev := range events {
		out[i] = Moment(ev)
	}
	slices.Sort(out)
	return slices.Compact(out)
}

// merge makes one part of what the files of several apps start in the same way at the same moment:
// one command written for three apps is one command and one warning.
func (p *Project) merge() {
	var out []Part
	at := map[string][]int{}
	for _, part := range p.Parts {
		if part.Of != "" || part.Ext.Module {
			out = append(out, part)
			continue
		}
		key := sameKey(&part)
		found := false
		for _, i := range at[key] {
			if have := &out[i]; have.App != part.App && same(have, &part) && slices.Equal(moments(have.Ext.Events), moments(part.Ext.Events)) {
				have.runBy(part.Apps()...)
				have.May = append(have.May, part.May...)
				have.Ext.Events = joinEvents(have.Ext.Events, part.Ext.Events)
				found = true
				break
			}
		}
		if !found {
			at[key] = append(at[key], len(out))
			out = append(out, part)
		}
	}
	// An app that is named on the row does not stand beside it as one that may run it.
	for i := range out {
		part := &out[i]
		slices.Sort(part.May)
		part.May = slices.DeleteFunc(slices.Compact(part.May), func(app string) bool { return slices.Contains(part.Apps(), app) })
	}
	p.Parts = out
}

func sameKey(part *Part) string {
	key := string(rune('0'+part.Kind)) + "\x00" + part.Ext.Handler
	if part.Kind == Server {
		key += "\x00" + part.Ext.Name
	}
	if l := part.Ext.Launch; l != nil {
		key += "\x00" + AtRoot(l.Command)
		for _, a := range l.Args {
			key += "\x00" + AtRoot(a)
		}
	}
	if r := part.Ext.Remote; r != nil {
		key += "\x00" + r.URL
	}
	return key
}

// same compares what sameKey leaves out: variables, headers and the files the commands come to.
func same(a, b *Part) bool {
	if a.Ext.HookServer != b.Ext.HookServer || a.Ext.HookTool != b.Ext.HookTool {
		return false
	}
	if x, y := a.Ext.Launch, b.Ext.Launch; (x == nil) != (y == nil) || x != nil && !reflect.DeepEqual(x.Env, y.Env) {
		return false
	}
	if x, y := a.Ext.Remote, b.Ext.Remote; (x == nil) != (y == nil) || x != nil && !reflect.DeepEqual(x.Headers, y.Headers) {
		return false
	}
	return slices.Equal(a.Scripts, b.Scripts) && slices.Equal(a.Missing, b.Missing) && slices.Equal(a.Unread, b.Unread)
}

func joinEvents(have, more []model.HookEvent) []model.HookEvent {
	out := slices.Clone(have)
	for _, ev := range more {
		if !slices.ContainsFunc(out, func(h model.HookEvent) bool {
			return h.Name == ev.Name && h.Matcher == ev.Matcher && AtRoot(h.Command) == AtRoot(ev.Command)
		}) {
			out = append(out, ev)
		}
	}
	return out
}
