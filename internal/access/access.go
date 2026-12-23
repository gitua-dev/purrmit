// Package access derives the access label of an extension: five lines, each with a level, the
// source of that knowledge and a short detail. For each line, try the config, then the built-in
// reference, then the extension's own files. A line with no source stays at the zero value,
// model.LevelUnknown: it is never guessed down to "none" or up to "wide".
package access

import (
	"sort"
	"strings"

	"github.com/gitua-dev/purrmit/internal/hosts"
	"github.com/gitua-dev/purrmit/internal/knowledge"
	"github.com/gitua-dev/purrmit/internal/launch"
	"github.com/gitua-dev/purrmit/internal/model"
	"github.com/gitua-dev/purrmit/internal/secrets"
)

// Context is what the derivation needs to know about the computer.
type Context struct {
	// Home is the user's home folder, to tell "the whole home folder" from a folder inside it.
	Home string
}

// Derive returns the label of an extension.
func Derive(ext *model.Extension, ctx Context) model.Access {
	var a model.Access
	if ext == nil {
		return a
	}
	if ext.Kind == model.KindSkill {
		if ext.Bundle != nil {
			a = fromSkillFiles(ext.Bundle)
		}
		return a
	}
	if ext.Module {
		// Code the app loads into its own process: not sandboxed, it reads files, starts
		// processes and goes online through the app's API. Accounts stay unknown because
		// the configuration does not say which accounts the module uses.
		wide := model.AccessLine{Level: model.LevelWide, Source: model.SourceConfig, Detail: model.Detail{Kind: model.DetailInProcess}}
		for _, line := range []model.Line{model.LineFiles, model.LineCommands, model.LineInternet, model.LineSecrets} {
			a[line] = wide
		}
		return a
	}
	switch ext.Handler {
	case model.HandlerUnread:
		// Nothing is known about an unread hook.
		return a
	case model.HandlerTool:
		// It calls a tool of a server: what that can do is the server's (its own row), not known
		// here.
		return a
	case model.HandlerPrompt, model.HandlerAgent:
		// It asks the model; an agent hook's agent reads files with the app's own tools
		// (hooks.md: "Read, Grep, and Glob"). Nothing else of its own.
		none := model.AccessLine{Level: model.LevelNone, Source: model.SourceConfig}
		for _, line := range []model.Line{model.LineFiles, model.LineCommands, model.LineInternet, model.LineSecrets, model.LineAccounts} {
			a[line] = none
		}
		if ext.Handler == model.HandlerAgent {
			a[model.LineFiles] = model.AccessLine{}
		}
		return a
	}
	info := launch.Parse(ext.Launch)
	ref := knowledge.Lookup(ext)

	a[model.LineSecrets] = secretsLine(ext, info)
	a[model.LineFiles] = filesLine(info, ref, ctx)
	a[model.LineCommands] = commandsLine(ext, info, ref)
	if ext.Remote != nil && ext.Launch == nil && elsewhere(ext.Remote.Host()) {
		// A server at a public address runs elsewhere and cannot open files or start programs here.
		// A loopback or local network address may point to a program on this computer, so its access
		// stays unknown. Keep the reference's level, source and detail for any line it already knows.
		for _, line := range []model.Line{model.LineFiles, model.LineCommands} {
			if a[line].Level == model.LevelUnknown {
				a[line] = model.AccessLine{Level: model.LevelNone, Source: model.SourceConfig}
			}
		}
	}
	a[model.LineInternet] = internetLine(ext, ref)
	a[model.LineAccounts] = accountsLine(ext, info, ref)
	if ext.Handler == model.HandlerHTTP {
		// The app posts each event with the tool's input and, after the tool, its output. That can
		// include a file the agent reads or writes and any key in it. Keep any wider access already known.
		for _, line := range []model.Line{model.LineFiles, model.LineSecrets} {
			if a[line].Level == model.LevelNone {
				a[line] = model.AccessLine{Level: model.LevelLimited, Source: model.SourceConfig, Detail: model.Detail{Kind: model.DetailAgentData}}
			}
		}
	}
	return a
}

// elsewhere reports that a server's host is a public internet name or address (hosts.Public).
func elsewhere(host string) bool { return hosts.Public(host) }

// fromReference turns a reference line with a fixed level into an access line.
func fromReference(ref *knowledge.Entry, line model.Line) (model.AccessLine, bool) {
	if ref == nil {
		return model.AccessLine{}, false
	}
	l, ok := ref.Access[line.Code()]
	if !ok {
		return model.AccessLine{}, false
	}
	out := model.AccessLine{Source: model.SourceReference}
	switch l.Level {
	case knowledge.LevelNone:
		out.Level = model.LevelNone
	case knowledge.LevelLimited:
		out.Level = model.LevelLimited
	case knowledge.LevelWide:
		out.Level = model.LevelWide
	default:
		return model.AccessLine{}, false
	}
	if l.Detail != nil {
		out.Detail = model.Detail{Kind: model.DetailText, Text: model.LocalText{UK: l.Detail.UK, EN: l.Detail.EN}}
	}
	return out, true
}

// filesLine: folders in the config (arguments the reference names as folders, container
// mounts) decide; otherwise the reference's fixed level.
func filesLine(info launch.Info, ref *knowledge.Entry, ctx Context) model.AccessLine {
	var folders []string
	for _, m := range info.Mounts {
		folders = append(folders, m.Host)
	}
	if ref != nil && ref.Access[model.LineFiles.Code()].Level == knowledge.LevelFolders && info.Runner != launch.RunnerDocker {
		folders = append(folders, ref.Folders(info)...)
	}
	if len(folders) > 0 {
		return foldersLine(folders, ctx.Home)
	}
	if l, ok := fromReference(ref, model.LineFiles); ok {
		return l
	}
	return model.AccessLine{}
}

// foldersLine words a set of folders: the widest one decides the level.
func foldersLine(folders []string, home string) model.AccessLine {
	widest := FolderSpecific
	var norm, wide []string
	seen := map[string]bool{}
	for _, f := range folders {
		n := NormalizeFolder(f, home)
		if n == "" || seen[n] {
			continue
		}
		seen[n] = true
		norm = append(norm, n)
		c := ClassifyFolder(n)
		if c > FolderSpecific {
			wide = append(wide, n)
		}
		if c > widest {
			widest = c
		}
	}
	if len(norm) == 0 {
		return model.AccessLine{}
	}
	line := model.AccessLine{Level: model.LevelWide, Source: model.SourceConfig}
	switch widest {
	case FolderSpecific:
		line.Level = model.LevelLimited
		line.Detail = model.Detail{Kind: model.DetailFolders, Values: norm}
	case FolderHome:
		line.Detail = model.Detail{Kind: model.DetailHome}
		if len(wide) != 1 || wide[0] != "~" {
			// Someone else's home, or a home next to other wide folders: name them.
			line.Detail = model.Detail{Kind: model.DetailRoot, Values: wide}
		}
	case FolderRoot:
		line.Detail = model.Detail{Kind: model.DetailRoot, Values: wide}
	default:
		line.Detail = model.Detail{Kind: model.DetailFolders, Values: wide}
	}
	return line
}

// commandsLine: a launch through a shell is wide by the config; then the reference. A hook is
// itself a command the app starts through a shell on its own, so it is always wide.
func commandsLine(ext *model.Extension, info launch.Info, ref *knowledge.Entry) model.AccessLine {
	if ext.Launch != nil && (info.Runner == launch.RunnerShell || ext.Kind == model.KindHook) {
		return model.AccessLine{Level: model.LevelWide, Source: model.SourceConfig, Detail: model.Detail{Kind: model.DetailShell}}
	}
	if l, ok := fromReference(ref, model.LineCommands); ok {
		return l
	}
	return model.AccessLine{}
}

// internetLine: the address of a remote server limits it to that host, unless the reference says
// the service goes anywhere (the address is only where the app connects, not where the service
// goes); then the reference.
func internetLine(ext *model.Extension, ref *knowledge.Entry) model.AccessLine {
	if ext.Kind == model.KindRemoteServer {
		if l, ok := fromReference(ref, model.LineInternet); ok && l.Level == model.LevelWide {
			return l
		}
	}
	if ext.Remote != nil {
		if host := ext.Remote.Host(); host != "" {
			return model.AccessLine{
				Level: model.LevelLimited, Source: model.SourceConfig,
				Detail: model.Detail{Kind: model.DetailHost, Values: []string{host}},
			}
		}
		return model.AccessLine{}
	}
	if l, ok := fromReference(ref, model.LineInternet); ok {
		return l
	}
	return model.AccessLine{}
}

// accountsLine: the reference when it says "wide"; else a key for a named service, or sign-in
// settings of a remote server, limit it to that account; then the reference.
func accountsLine(ext *model.Extension, info launch.Info, ref *knowledge.Entry) model.AccessLine {
	seen := map[string]bool{}
	var services []string
	add := func(s string) {
		if s != "" && !seen[s] {
			seen[s] = true
			services = append(services, s)
		}
	}
	names := append([]string{}, info.EnvNames...)
	for _, v := range ext.Vars() {
		names = append(names, v.Name)
	}
	for _, n := range names {
		if IsKeyName(n) {
			add(ServiceOfKey(n))
		}
	}
	if ext.Remote != nil {
		for _, h := range ext.Remote.Headers {
			if IsKeyName(h.Name) {
				add(ext.Remote.Host())
			}
		}
	}
	known, hasKnown := fromReference(ref, model.LineAccounts)
	// The config shows that a key is passed; only the reference knows what the server does with
	// it. When the reference says the server acts as the user, a key in the config must not
	// make the line read narrower than that.
	if hasKnown && known.Level == model.LevelWide {
		return known
	}
	if len(services) > 0 {
		return model.AccessLine{
			Level: model.LevelLimited, Source: model.SourceConfig,
			Detail: model.Detail{Kind: model.DetailAccounts, Values: services},
		}
	}
	if hasKnown {
		return known
	}
	return model.AccessLine{}
}

// secretsLine comes from the config alone: the names of the keys passed to the extension.
func secretsLine(ext *model.Extension, info launch.Info) model.AccessLine {
	if ext.Launch == nil && ext.Remote == nil {
		return model.AccessLine{}
	}
	if ext.Launch != nil && ext.Launch.EnvAll {
		return model.AccessLine{Level: model.LevelWide, Source: model.SourceConfig}
	}
	if ext.Launch != nil && (info.Runner == launch.RunnerShell || ext.Kind == model.KindHook) {
		// A shell command runs with the user's rights and can reach keys in the environment and
		// the user's files regardless of what the config passes. The commands line follows the same rule.
		return model.AccessLine{Level: model.LevelWide, Source: model.SourceConfig, Detail: model.Detail{Kind: model.DetailShell}}
	}
	var names []string
	seen := map[string]bool{}
	for _, v := range ext.Vars() {
		if IsKeyName(v.Name) && !seen[v.Name] {
			seen[v.Name] = true
			names = append(names, v.Name)
		}
	}
	for _, n := range info.EnvNames {
		if IsKeyName(n) && !seen[n] {
			seen[n] = true
			names = append(names, n)
		}
	}
	// A hook sets its variables inside its command lines: `TOKEN=… node hook.js`.
	for _, ev := range ext.Events {
		for _, l := range launch.HookLaunches(ev.Command, ev.Args) {
			for _, v := range l.Env {
				if IsKeyName(v.Name) && !seen[v.Name] {
					seen[v.Name] = true
					names = append(names, v.Name)
				}
			}
		}
	}
	if len(names) == 0 {
		return model.AccessLine{Level: model.LevelNone, Source: model.SourceConfig}
	}
	return model.AccessLine{
		Level: model.LevelLimited, Source: model.SourceConfig,
		Detail: model.Detail{Kind: model.DetailKeys, Values: names},
	}
}

func nameWords(name string) []string {
	return strings.FieldsFunc(strings.ToUpper(name), func(r rune) bool {
		return r == '_' || r == '-' || r == '.' || r == ' '
	})
}

// IsKeyName reports whether a variable, header, flag or parameter name says it holds a key (see
// secrets.IsKeyName).
func IsKeyName(name string) bool { return secrets.IsKeyName(name) }

// services maps the first word of a key name to the service it belongs to.
var services = map[string]string{
	"GITHUB": "GitHub", "GH": "GitHub", "GITLAB": "GitLab", "BITBUCKET": "Bitbucket",
	"SLACK": "Slack", "NOTION": "Notion", "STRIPE": "Stripe", "OPENAI": "OpenAI",
	"ANTHROPIC": "Anthropic", "AWS": "AWS", "AZURE": "Azure", "GOOGLE": "Google", "GCP": "Google Cloud",
	"GEMINI": "Google", "SENTRY": "Sentry", "LINEAR": "Linear", "JIRA": "Jira", "ATLASSIAN": "Atlassian",
	"CONFLUENCE": "Confluence", "FIGMA": "Figma", "SUPABASE": "Supabase", "CLOUDFLARE": "Cloudflare",
	"BRAVE": "Brave Search", "TAVILY": "Tavily", "EXA": "Exa", "FIRECRAWL": "Firecrawl",
	"PERPLEXITY": "Perplexity", "HUGGINGFACE": "Hugging Face", "HF": "Hugging Face",
	"DISCORD": "Discord", "TELEGRAM": "Telegram", "TWILIO": "Twilio", "SENDGRID": "SendGrid",
	"POSTMARK": "Postmark", "MONGODB": "MongoDB", "REDIS": "Redis", "POSTGRES": "PostgreSQL",
	"SNOWFLAKE": "Snowflake", "DATADOG": "Datadog", "VERCEL": "Vercel", "NETLIFY": "Netlify",
	"HEROKU": "Heroku", "DIGITALOCEAN": "DigitalOcean", "ZAPIER": "Zapier", "AIRTABLE": "Airtable",
	"ASANA": "Asana", "TRELLO": "Trello", "DROPBOX": "Dropbox", "SHOPIFY": "Shopify",
	"HUBSPOT": "HubSpot", "SALESFORCE": "Salesforce", "ZENDESK": "Zendesk", "INTERCOM": "Intercom",
	"OBSIDIAN": "Obsidian", "TODOIST": "Todoist", "SPOTIFY": "Spotify", "YOUTUBE": "YouTube",
	"MICROSOFT": "Microsoft", "MS": "Microsoft", "OPENROUTER": "OpenRouter", "MISTRAL": "Mistral",
	"GROQ": "Groq", "REPLICATE": "Replicate", "ELEVENLABS": "ElevenLabs", "PINECONE": "Pinecone",
	"NEON": "Neon", "PLANETSCALE": "PlanetScale", "UPSTASH": "Upstash", "CONTEXT7": "Context7",
	"APIFY": "Apify", "BROWSERBASE": "Browserbase", "SERPAPI": "SerpApi", "KAGI": "Kagi",
}

// ServiceOfKey names the service a key belongs to, from the first word of its name
// (GITHUB_TOKEN → GitHub); "" when the name does not say.
func ServiceOfKey(name string) string {
	words := nameWords(name)
	if len(words) == 0 {
		return ""
	}
	return services[words[0]]
}

// sortedKeys returns the keys of a set in a stable order.
func sortedKeys(set map[string]bool) []string {
	out := make([]string, 0, len(set))
	for k := range set {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}
