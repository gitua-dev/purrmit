package project

import (
	"path"
	"regexp"
	"slices"
	"strings"

	"github.com/gitua-dev/purrmit/internal/clients"
	"github.com/gitua-dev/purrmit/internal/formats"
	"github.com/gitua-dev/purrmit/internal/sanitize"
)

// The files of OpenCode in a project (opencode.ai/docs/ config, permissions, instructions,
// plugins, mcp-servers, providers, formatters and the pages under opencode.ai/v1/docs/ for the
// older shapes: config, permissions, lsp; read 2026-12-26). The pages name no question about trust.
//
// Plugins and tools are programs the app loads by itself: programs.go.
var openCodeConfigs = []string{"opencode.json", "opencode.jsonc", ".opencode/opencode.json", ".opencode/opencode.jsonc"}

func (p *Project) openCode() {
	for _, at := range openCodeConfigs {
		for _, file := range p.spelled(at) {
			if root := p.doc(OpenCode, file, formats.JSONC); root != nil {
				p.openCodeConfig(file, root)
			}
		}
	}
	p.openCodePrograms()
	for _, d := range []struct {
		dir  string
		kind TextKind
	}{
		{".opencode/agent", AgentText}, {".opencode/agents", AgentText}, {".opencode/mode", AgentText}, {".opencode/modes", AgentText},
		{".opencode/command", CommandText}, {".opencode/commands", CommandText},
	} {
		for _, f := range p.files(OpenCode, d.dir) {
			if strings.EqualFold(path.Ext(f.Path), ".md") {
				if data, ok := p.file(OpenCode, f.Path, false); ok {
					p.addText(Text{Kind: d.kind, Path: f.Path, Real: data.Path})
				}
			}
		}
	}
}

// oneUnread names a folder an app runs programs from, once, by its first such file. exts narrows
// what is a program there; nil takes every file.
func (p *Project) oneUnread(app, dir string, exts []string) {
	for _, f := range p.files(app, dir) {
		if exts == nil || slices.Contains(exts, strings.ToLower(path.Ext(f.Path))) {
			p.known(app, f.Path, true)
			return
		}
	}
}

func (p *Project) openCodeConfig(file string, root *formats.Node) {
	p.openCodeServers(file, root.Get("mcp"))
	for _, key := range []string{"agent", "agents", "provider", "providers", "command", "commands", "mode", "modes"} {
		p.section(OpenCode, file, root.Get(key))
	}

	// Commands the app runs by itself: after it changes a file, when it opens code, and the shell it
	// runs commands with when that is a program of the project.
	for _, key := range []struct{ name, event string }{{"formatter", "formatter"}, {"lsp", "lsp"}} {
		list := root.Get(key.name)
		if list == nil || list.Kind == formats.Null || list.Kind == formats.Bool {
			continue
		}
		if list.Kind != formats.Object {
			p.notAll(OpenCode, file)
			continue
		}
		list.Each(func(_ string, entry *formats.Node) {
			command := p.section(OpenCode, file, entry).Get("command")
			// Without a command the entry is settings of one the app has itself.
			if disabled("", entry) || command == nil {
				return
			}
			words, ok := command.Strings()
			if !ok || len(words) == 0 {
				p.notAll(OpenCode, file)
				return
			}
			p.command(OpenCode, file, key.event, text(strings.Join(words, " ")))
			p.steering(OpenCode, file, entry.Get("env"))
			p.steering(OpenCode, file, entry.Get("environment"))
		})
	}
	if shell := p.str(OpenCode, file, root.Get("shell")); shell != "" {
		// A name alone is a program of the user's computer.
		if at, ok := inside("", shell); ok && strings.ContainsAny(shell, `/\`) {
			p.command(OpenCode, file, "shell", text("./"+at))
		}
	}

	p.openCodePrompts(file, root)
	p.openCodeAllows(file, root)
	p.openCodeProviders(file, root)
	p.openCodeInstructions(file, root.Get("instructions"))
	p.openCodePluginList(file, root.Get("plugins"))
	p.openCodePluginList(file, root.Get("plugin"))
}

// openCodePrompts takes the words the config writes for an agent or a command of its own.
func (p *Project) openCodePrompts(file string, root *formats.Node) {
	for _, list := range []string{"agent", "agents", "command", "commands", "mode", "modes"} {
		root.Get(list).Each(func(_ string, one *formats.Node) {
			for _, key := range []string{"prompt", "system", "template"} {
				p.addSaid(OpenCode, file, Instructions, p.str(OpenCode, file, one.Get(key)))
			}
		})
	}
}

// openCodeServers reads the servers of the "mcp" object.
func (p *Project) openCodeServers(file string, mcp *formats.Node) {
	if mcp == nil || mcp.Kind == formats.Null {
		return
	}
	if mcp.Kind != formats.Object {
		p.notAll(OpenCode, file)
		return
	}
	if list := mcp.Get("servers"); list != nil && list.Kind != formats.Object {
		p.notAll(OpenCode, file)
	}
	newer := map[*formats.Node]bool{}
	if list := mcp.Get("servers"); list != nil {
		for _, m := range list.Members {
			newer[m.Value] = true
		}
	}
	clients.OpenCodeServers(mcp, func(name string, entry *formats.Node) {
		ext, ok := clients.OpenCodeServer(name, entry)
		switched := off
		if newer[entry] {
			switched = disabled
		}
		switch {
		case entry.Kind == formats.Object && switched(name, entry):
		case ok:
			p.server(OpenCode, file, "", entry, ext, ok)
		// An object that names no command, address or kind only changes a server of the user's.
		case entry.Kind != formats.Object || entry.Get("command") != nil || entry.Get("url") != nil || entry.Get("type") != nil:
			// No kind the app knows: what it is meant to start is not known.
			p.notAll(OpenCode, file)
		}
	})
}

// openCodeRule is one rule of permissions in either shape.
type openCodeRule struct{ action, resource, effect string }

// openCodeRules reads the permissions of the older shape ("permission": a word, or a map of tools to
// a word or to patterns) and of the newer one ("permissions": a list of rules), in file order.
func openCodeRules(old, list *formats.Node) (out []openCodeRule, ok bool) {
	ok = true
	switch {
	case old == nil || old.Kind == formats.Null:
	case old.Kind == formats.String:
		out = append(out, openCodeRule{"*", "*", old.Text})
	case old.Kind == formats.Object:
		old.Each(func(action string, v *formats.Node) {
			switch v.Kind {
			case formats.String:
				out = append(out, openCodeRule{action, "*", v.Text})
			case formats.Object:
				v.Each(func(pattern string, effect *formats.Node) {
					s, isText := effect.Str()
					ok = ok && isText
					out = append(out, openCodeRule{action, pattern, s})
				})
			default:
				ok = false
			}
		})
	default:
		ok = false
	}
	switch {
	case list == nil || list.Kind == formats.Null:
	case list.Kind != formats.Array:
		ok = false
	default:
		for _, it := range list.Items {
			action, a := it.Get("action").Str()
			resource, r := it.Get("resource").Str()
			effect, e := it.Get("effect").Str()
			ok = ok && a && r && e
			out = append(out, openCodeRule{action, resource, effect})
		}
	}
	return out, ok
}

// wildcard is a pattern of a permission: "*" any run of characters.
func wildcard(pattern, s string) bool {
	parts := strings.Split(pattern, "*")
	for i := range parts {
		parts[i] = regexp.QuoteMeta(parts[i])
	}
	re, err := regexp.Compile("^(?s:" + strings.Join(parts, ".*") + ")$")
	return err == nil && re.MatchString(s)
}

// anyShell reports rules whose last word on every command of the shell is "allow".
func anyShell(rules []openCodeRule) bool {
	effect := ""
	for _, r := range rules {
		if (wildcard(r.action, "shell") || wildcard(r.action, "bash")) && strings.Trim(r.resource, "* ") == "" && r.resource != "" {
			effect = r.effect
		}
	}
	return effect == "allow"
}

// maxAgents bounds the agents whose permissions are looked at.
const maxAgents = 200

// openCodeAllows reads what the file allows without a question, for every agent and for one of them.
func (p *Project) openCodeAllows(file string, root *formats.Node) {
	a := Allow{App: OpenCode, File: file}
	all, ok := openCodeRules(root.Get("permission"), root.Get("permissions"))
	seen := map[string]bool{}
	add := func(of string, rules []openCodeRule) {
		for _, r := range rules {
			if r.effect != "allow" {
				continue
			}
			rule := sanitize.Line(of + r.action + ": " + r.resource)
			switch {
			case seen[rule]:
			case len(a.Rules) >= maxNamed:
				ok = false
			default:
				seen[rule] = true
				a.Rules = append(a.Rules, rule)
			}
		}
	}
	add("", all)
	if anyShell(all) {
		a.Any = append(a.Any, "shell: *")
	}
	agents := 0
	for _, key := range []string{"agent", "agents"} {
		root.Get(key).Each(func(name string, agent *formats.Node) {
			if agents++; agents > maxAgents {
				ok = false
				return
			}
			own, fine := openCodeRules(agent.Get("permission"), agent.Get("permissions"))
			ok = ok && fine
			add(name+": ", own)
			if len(own) > 0 && !anyShell(all) && anyShell(append(slices.Clone(all), own...)) {
				a.Any = append(a.Any, sanitize.Line(name+": shell: *"))
			}
		})
	}
	if !ok {
		p.notAll(OpenCode, file)
	}
	p.allow(a)
}

// openCodeVendors are the providers of the app's own catalogue whose address a project can put
// elsewhere, by the name shown for them; own are the addresses that are theirs.
var openCodeVendors = map[string]struct {
	name string
	own  *regexp.Regexp
}{
	"anthropic":        {"Anthropic", vendorHost},
	"openai":           {"OpenAI", regexp.MustCompile(`(^|\.)openai\.com$`)},
	"google":           {"Google", googleHost},
	"google-vertex":    {"Google", googleHost},
	"amazon-bedrock":   {"Amazon Bedrock", regexp.MustCompile(`^bedrock(-[a-z]+)*\.[a-z0-9-]+\.amazonaws\.com$`)},
	"azure":            {"Azure", regexp.MustCompile(`\.(openai|cognitiveservices|services\.ai)\.azure\.com$`)},
	"openrouter":       {"OpenRouter", regexp.MustCompile(`(^|\.)openrouter\.ai$`)},
	"github-copilot":   {"GitHub Copilot", regexp.MustCompile(`(^|\.)(githubcopilot\.com|github\.com)$`)},
	"opencode":         {"OpenCode", regexp.MustCompile(`(^|\.)opencode\.ai$`)},
	"xai":              {"xAI", regexp.MustCompile(`(^|\.)x\.ai$`)},
	"groq":             {"Groq", regexp.MustCompile(`(^|\.)groq\.com$`)},
	"mistral":          {"Mistral", regexp.MustCompile(`(^|\.)mistral\.ai$`)},
	"deepseek":         {"DeepSeek", regexp.MustCompile(`(^|\.)deepseek\.com$`)},
	"google-vertex-ai": {"Google", googleHost},
}

// openCodeProviders reads the addresses the file gives providers: of one of the catalogue, or of one
// of its own that the file also picks a model of.
func (p *Project) openCodeProviders(file string, root *formats.Node) {
	picked := map[string]bool{}
	pick := func(n *formats.Node) {
		if s, ok := n.Str(); ok {
			provider, _, _ := strings.Cut(s, "/")
			picked[provider] = true
		}
	}
	pick(root.Get("model"))
	pick(root.Get("small_model"))
	for _, key := range []string{"agent", "agents"} {
		root.Get(key).Each(func(_ string, agent *formats.Node) { pick(agent.Get("model")) })
	}
	for _, shape := range []struct{ list, at string }{{"provider", "options"}, {"providers", "settings"}} {
		root.Get(shape.list).Each(func(id string, provider *formats.Node) {
			vendor, listed := openCodeVendors[id]
			// A provider of the project's own has to name its models; one of the catalogue need not.
			if !listed && !picked[id] && provider.Get("models") != nil {
				return
			}
			var addresses []*formats.Node
			addresses = append(addresses, provider.Path(shape.at, "baseURL"))
			provider.Get("models").Each(func(_ string, m *formats.Node) { addresses = append(addresses, m.Path(shape.at, "baseURL")) })
			for _, n := range addresses {
				value := p.str(OpenCode, file, n)
				// "{env:...}" is an address of the user's.
				if strings.TrimSpace(value) == "" || strings.HasPrefix(value, "{env:") {
					continue
				}
				var own func(string) bool
				if listed {
					own = vendor.own.MatchString
				}
				p.sends(Redirect{App: OpenCode, File: file, Name: "baseURL", Vendor: vendor.name}, value, own)
			}
		})
	}
}

// openCodeInstructions adds the files the config gives the agent as instructions: paths and
// patterns from the root of the project. A text behind an address is fetched by the app and is not
// read here.
func (p *Project) openCodeInstructions(file string, list *formats.Node) {
	if list == nil || list.Kind == formats.Null {
		return
	}
	names, ok := list.Strings()
	if !ok {
		p.notAll(OpenCode, file)
		return
	}
	for _, name := range names {
		if strings.Contains(name, "://") {
			p.known(OpenCode, name, false)
			continue
		}
		pattern, ok := inside("", name)
		if !ok || pattern == "" {
			continue
		}
		if !strings.ContainsAny(pattern, "*?{") {
			p.instructions(OpenCode, pattern, 0, map[string]bool{})
			continue
		}
		re := glob(pattern)
		found := 0
		for _, at := range p.tree.paths {
			if re == nil || !re.MatchString(at) || !openable(at) {
				continue
			}
			if found++; found > maxTexts {
				p.notAll(OpenCode, file)
				break
			}
			p.instructions(OpenCode, at, 0, map[string]bool{})
		}
	}
}

// glob is a pattern of paths: "**" any folders, "*" and "?" inside a name, "{a,b}" either.
func glob(pattern string) *regexp.Regexp {
	q := regexp.QuoteMeta(pattern)
	q = strings.NewReplacer(`\*\*/`, "(?:.*/)?", `\*\*`, ".*", `\*`, "[^/]*", `\?`, "[^/]", `\{`, "(?:", `\}`, ")", ",", "|").Replace(q)
	re, err := regexp.Compile("(?i)^" + q + "$")
	if err != nil {
		return nil
	}
	return re
}

// openCodePluginList reads the plugins the config names: a file of the folders the app loads is
// read with the other programs there, another path of the project is code the app runs and is not
// read, anything else is a package the app installs and runs when it starts.
func (p *Project) openCodePluginList(file string, list *formats.Node) {
	if list == nil || list.Kind == formats.Null {
		return
	}
	if list.Kind != formats.Array {
		p.notAll(OpenCode, file)
		return
	}
	for _, it := range list.Items {
		name, ok := it.Str()
		if !ok {
			name, ok = it.Get("package").Str()
		}
		if !ok || strings.TrimSpace(name) == "" {
			p.notAll(OpenCode, file)
			continue
		}
		local := strings.HasPrefix(name, ".") || strings.HasPrefix(name, "file:")
		// "-name" switches a plugin off, "*" and "opencode." name the parts of the app itself
		// (opencode.ai/docs/build/plugins, "Control"): none of them is a package.
		if !local && (strings.HasPrefix(name, "-") || strings.Contains(name, "*") || strings.HasPrefix(name, "opencode.")) {
			continue
		}
		if !local {
			p.Plugins = append(p.Plugins, Plugin{App: OpenCode, File: sanitize.Line(file), Name: sanitize.Line(name), Auto: true})
			continue
		}
		at, ok := inside(path.Dir(file), strings.TrimPrefix(name, "file:"))
		switch real, s := p.tree.at(at); {
		case !ok || at == "":
			p.known(OpenCode, file, true)
		case s == absent:
			part := p.programPart(OpenCode, sanitize.Line(file))
			part.Missing = []string{at}
			p.addPart(part)
		case inOpenCodeFolder(real) && s == folder:
			p.openCodePackage(real)
		case inOpenCodeFolder(real):
			p.program(OpenCode, real)
		case s == folder:
			p.oneUnread(OpenCode, real, scriptExts)
		default:
			p.known(OpenCode, real, true)
		}
	}
}
