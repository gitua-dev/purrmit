package clients

import (
	"strings"

	"github.com/gitua-dev/purrmit/internal/formats"
	"github.com/gitua-dev/purrmit/internal/model"
	"github.com/gitua-dev/purrmit/internal/sanitize"
	"github.com/gitua-dev/purrmit/internal/secrets"
)

// Codex (CLI, IDE extension and the ChatGPT desktop app share one configuration). Facts and
// where they were read (2026-12-04):
//   - servers are [mcp_servers.<name>] tables of config.toml, in $CODEX_HOME or ~/.codex; a
//     local server has command, args, env (literals) and env_vars (names of variables to pass
//     on); a remote one has url, bearer_token_env_var, http_headers (literals) and
//     env_http_headers (header name to variable name); "enabled = false" switches it off:
//     learn.chatgpt.com/docs/extend/mcp;
//   - a project's .codex/config.toml loads only when the project is trusted, and trust is a
//     [projects."<path>"] table with trust_level = "trusted" in the user's config.toml:
//     learn.chatgpt.com/docs/config-file/config-basic and /config-reference;
//   - the system file is /etc/codex/config.toml "on Unix" (config-basic);
//   - skills are read from <cwd>/.agents/skills and $HOME/.agents/skills: learn.chatgpt.com/
//     docs/build-skills.
//
// Not confirmed by any page and therefore not done: the default CODEX_HOME on Windows (it is
// assumed to be %USERPROFILE%\.codex), a system file on Windows.
func codex() Client {
	return Client{Spec: loadSpec("codex"), Discover: discoverCodex}
}

// Skill folders of Codex that are not in the data file (the data file lists settings files).
const (
	codexUserSkills    = "{home}/.agents/skills"
	codexProjectSkills = "{cwd}/.agents/skills"
)

func discoverCodex(ctx *Context) {
	var userDoc, projectDoc *formats.Doc
	var userCfg, projectCfg string
	read := map[string]bool{}
	paths, spec := ctx.Paths("mcp", "user")
	for _, path := range paths {
		read[path] = true
		doc := ctx.ReadDoc(path, formats.TOML)
		if doc == nil {
			continue
		}
		userDoc, userCfg = doc, path
		addCodexServers(ctx, doc, spec, path)
	}

	// Project layers load only for a trusted project; for any other the file is not even opened.
	// Started in the home folder, the project file is the user file: it is read once.
	trusted := codexProjectTrusted(ctx.Env.OS, ctx.Env.Cwd, userDoc)
	if trusted {
		paths, spec = ctx.Paths("mcp", "project")
		for _, path := range paths {
			if read[path] {
				continue
			}
			read[path] = true
			if doc := ctx.ReadDoc(path, formats.TOML); doc != nil {
				projectDoc, projectCfg = doc, path
				addCodexServers(ctx, doc, spec, path)
			}
		}
	}

	paths, spec = ctx.Paths("mcp", "managed")
	for _, path := range paths {
		if doc := ctx.ReadDoc(path, formats.TOML); doc != nil {
			addCodexServers(ctx, doc, spec, path)
		}
	}

	userSkills, ok := ctx.Env.Expand(codexUserSkills)
	if ok {
		ctx.ReadSkills(userSkills, model.ScopeUser, "")
	}
	if dir, ok := ctx.Env.Expand(codexProjectSkills); ok && dir != userSkills {
		ctx.ReadSkills(dir, model.ScopeProject, ctx.Env.Cwd)
	}
	codexHooks(ctx, codexLayers{userDoc: userDoc, userCfg: userCfg, trusted: trusted, projectDoc: projectDoc, projectCfg: projectCfg})
	discoverCodexPlugins(ctx, userDoc, userCfg)
	applyCodexSkillSwitches(ctx, userDoc, userCfg)
}

func addCodexServers(ctx *Context, doc *formats.Doc, spec FileSpec, path string) {
	doc.Root.Get(spec.ServersKey).Each(func(name string, entry *formats.Node) {
		ext, ok := codexServer(name, entry)
		if !ok {
			return
		}
		ext.Scope = spec.ParseScope()
		ext.File = path
		if ext.Scope == model.ScopeProject {
			ext.Project = ctx.Env.Cwd
		}
		ctx.Add(ext)
	})
}

// codexServer reads one [mcp_servers.<name>] table. Codex has no reference syntax inside
// values: references are whole keys (env_vars, env_http_headers, bearer_token_env_var), so
// their values are pointers to variables and everything under env and http_headers is literal.
func codexServer(name string, entry *formats.Node) (model.Extension, bool) {
	ext, ok := ServerEntry(name, entry, nil)
	if !ok {
		return ext, false
	}
	if on := entry.Get("enabled"); on != nil && on.Kind == formats.Bool && !on.Bool {
		ext.State = model.StateDisabled
	}
	// The approval mode of all tools of the server; a mode set for one tool is not looked at.
	if mode, ok := entry.Get("default_tools_approval_mode").Str(); ok && mode == "approve" {
		ext.AutoApprove = true
	}
	switch {
	case ext.Remote != nil:
		var headers []model.EnvVar
		if variable, ok := entry.Get("bearer_token_env_var").Str(); ok {
			headers = append(headers, pointer("Authorization", variable))
		}
		headers = append(headers, vars(entry.Get("http_headers"), nil)...)
		entry.Get("env_http_headers").Each(func(header string, node *formats.Node) {
			if variable, ok := node.Str(); ok {
				headers = append(headers, pointer(header, variable))
			}
		})
		ext.Remote.Headers = headers
	case ext.Launch != nil:
		if list := entry.Get("env_vars"); list != nil && list.Kind == formats.Array {
			for _, item := range list.Items {
				// A plain name, or {name = "...", source = "local" | "remote"}.
				variable, ok := item.Str()
				if !ok {
					variable, ok = item.Get("name").Str()
				}
				if ok {
					ext.Launch.Env = append(ext.Launch.Env, pointer(variable, variable))
				}
			}
		}
	}
	return ext, true
}

// pointer is a variable or header whose value the file does not hold: it names the environment
// variable the value comes from.
func pointer(name, variable string) model.EnvVar {
	return model.EnvVar{
		Name:      sanitize.Line(name),
		Value:     secrets.New(sanitize.Line(variable)),
		Reference: true,
	}
}

// codexProjectTrusted tells whether the user's config.toml marks the folder purrmit runs in, or
// the closest folder above it that has an entry, as trusted. No config, no entry, an entry
// without trust_level or "untrusted" all mean "not trusted".
func codexProjectTrusted(goos, cwd string, userDoc *formats.Doc) bool {
	if userDoc == nil {
		return false
	}
	here := normalizeProjectPath(goos, cwd)
	bestLen, trusted := -1, false
	userDoc.Root.Get("projects").Each(func(path string, entry *formats.Node) {
		key := normalizeProjectPath(goos, path)
		if key == "" || !isSameOrAbove(key, here) || len(key) <= bestLen {
			return
		}
		level, _ := entry.Get("trust_level").Str()
		bestLen, trusted = len(key), level == "trusted"
	})
	return trusted
}

// normalizeProjectPath makes the paths of the config and of the environment comparable: forward
// slashes, no trailing slash, no Windows extended-length prefix, case folded on Windows.
func normalizeProjectPath(goos, p string) string {
	if goos == "windows" {
		p = strings.ReplaceAll(p, `\`, "/")
		p = strings.TrimPrefix(p, "//?/")
		p = strings.ToLower(p)
	}
	if len(p) > 1 {
		p = strings.TrimRight(p, "/")
	}
	return p
}

// isSameOrAbove reports whether dir is path itself or one of its parent folders.
func isSameOrAbove(dir, path string) bool {
	return path == dir || dir == "/" || strings.HasPrefix(path, dir+"/")
}
