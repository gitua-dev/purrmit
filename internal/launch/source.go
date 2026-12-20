package launch

import (
	"path"
	"regexp"
	"strings"

	"github.com/gitua-dev/purrmit/internal/model"
	"github.com/gitua-dev/purrmit/internal/sanitize"
)

func (info *Info) readEnvironment(vars []model.EnvVar, home, project string) {
	for _, v := range vars {
		if SteeringVar(v.Name) {
			info.Steered = true
		}
		name := strings.ToLower(v.Name)
		value := v.Value.Reveal()
		// A forwarded name has no configured value. A reference like
		// ${PATH} is an explicit expression and still needs checking.
		forwarded := v.Reference && (value == "" || value == v.Name)
		if benignSetting(name, value, home, project, forwarded) {
			continue
		}
		if InjectionVar(v.Name) {
			info.InjectionNames = append(info.InjectionNames, sanitize.Line(v.Name))
		}
		if name == "bun_config_registry" && (info.Program == "bunx" || info.Program == "bun") {
			info.Unread = true
			info.readSource(value)
		}
		if (info.Runner == RunnerNpm || info.Runner == RunnerPyPI) && (otherSourceEnv[name] || strings.HasPrefix(name, "npm_config_@") || strings.HasPrefix(name, "uv_index_")) {
			info.readSource(value)
		}
	}
}

func (info *Info) readSourceOption(args []string, i int) {
	_, value, inline := strings.Cut(args[i], "=")
	if !inline && i+1 < len(args) {
		value = args[i+1]
	}
	info.readSource(value)
}

// Only a parsed host can be quoted. Paths, credentials and query strings stay private.
func (info *Info) readSource(value string) {
	info.OtherSource = true
	if info.SourceHost != "" {
		return
	}
	switch {
	case strings.HasPrefix(value, "github:"):
		info.SourceHost = "github.com"
	case strings.Contains(value, "://"):
		info.SourceHost = sanitize.Line((model.Remote{URL: strings.ReplaceAll(value, `\`, "/")}).Host())
	}
}

// A registry tag or range still names the registry package. A path, archive,
// URL or repository in its place names different code.
func (info *Info) readSpec(spec string) {
	value := info.Version
	if value == "" {
		if info.Registry == RegistryNpm && reNpmName.MatchString(spec) {
			return
		}
		value = spec
	}
	low := strings.ToLower(value)
	if strings.ContainsAny(low, `:/\`) || strings.HasPrefix(low, "git+") || strings.HasPrefix(low, ".") ||
		strings.HasSuffix(low, ".tgz") || strings.HasSuffix(low, ".tar.gz") || strings.HasSuffix(low, ".tar") || strings.HasSuffix(low, ".whl") || strings.HasSuffix(low, ".zip") {
		if i := strings.Index(low, "://"); i >= 0 {
			if j := strings.LastIndexAny(value[:i], "@="); j >= 0 {
				value = value[j+1:]
			}
		}
		info.readSource(value)
	}
}

var memoryOnly = regexp.MustCompile(`^--max[-_]old[-_]space[-_]size=[0-9]+$`)

func benignSetting(name, value, home, project string, forwarded bool) bool {
	if name == "path" || name == "node_path" {
		return forwarded || literalSearchPath(value)
	}
	if forwarded {
		return false
	}
	switch name {
	case "env":
		return value == "production" || value == "development" || value == "test" || value == "staging"
	case "node_options", "npm_config_node_options":
		return memoryOnly.MatchString(value) || value == "--no-warnings"
	case "uv_index_strategy":
		return value == "first-index" || value == "unsafe-first-match" || value == "unsafe-best-match"
	case "pythonpath":
		value = strings.ReplaceAll(value, `\`, "/")
		// A list may add a second search root outside the known directory.
		rest := value
		if len(value) > 2 && driveLetter(value[0]) && value[1:3] == ":/" {
			rest = value[2:]
		}
		if strings.ContainsAny(rest, ";:") {
			return false
		}
		dir := path.Clean(value)
		for _, root := range []string{home, project, "~", "$HOME", "${HOME}", "%USERPROFILE%"} {
			if root == "" {
				continue
			}
			root = path.Clean(strings.ReplaceAll(root, `\`, "/"))
			if dir == root || strings.HasPrefix(dir, root+"/") {
				return true
			}
		}
		return value == "." || strings.HasPrefix(value, "./") && dir != ".." && !strings.HasPrefix(dir, "../")
	}
	return false
}
