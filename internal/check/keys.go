package check

import (
	"context"
	"path"
	"regexp"
	"strings"

	"github.com/gitua-dev/purrmit/internal/fetch"
	"github.com/gitua-dev/purrmit/internal/formats"
	"github.com/gitua-dev/purrmit/internal/launch"
	"github.com/gitua-dev/purrmit/internal/model"
	"github.com/gitua-dev/purrmit/internal/sanitize"
)

// Key is an environment variable the author declares, without its value.
type Key struct {
	Name, Description string
	Secret, Required  bool
}

const maxKeys = 20

var envName = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)

type keySet struct {
	keys  []Key
	index map[string]int
}

func (s *keySet) add(name, description string, secret, required bool) {
	if !envName.MatchString(name) {
		return
	}
	folded := strings.ToLower(name)
	if i, ok := s.index[folded]; ok {
		key := &s.keys[i]
		key.Secret = key.Secret || secret
		key.Required = key.Required || required
		return
	}
	if len(s.keys) >= maxKeys {
		return
	}
	if s.index == nil {
		s.index = make(map[string]int)
	}
	s.index[folded] = len(s.keys)
	s.keys = append(s.keys, Key{Name: name, Description: sanitize.Line(description), Secret: secret, Required: required})
}

func packageMatches(registry, name, atRegistry, identifier string) bool {
	return strings.EqualFold(registry, atRegistry) && launch.PackageKey(registry, name) == launch.PackageKey(registry, identifier)
}

// readServerKeys reads only the variable declarations of the matching package in server.json.
func readServerKeys(data []byte, registry, name string, out *keySet) {
	doc, err := formats.Parse(data, formats.JSON)
	if err != nil {
		return
	}
	packages := doc.Root.Get("packages")
	if packages == nil || packages.Kind != formats.Array {
		return
	}
	for _, p := range packages.Items {
		reg := firstStr(p, "registryType", "registry_type", "registry_name")
		id := firstStr(p, "identifier", "name")
		if !packageMatches(registry, name, reg, id) {
			continue
		}
		vars := p.Get("environmentVariables")
		if vars == nil || vars.Kind != formats.Array {
			continue
		}
		for _, v := range vars.Items {
			key, _ := v.Get("name").Str()
			description, _ := v.Get("description").Str()
			secret := v.Get("isSecret")
			required := v.Get("isRequired")
			out.add(key, description, secret != nil && secret.Bool, required != nil && required.Bool)
		}
	}
}

// registryPackage uses the first exact match, or the first match marked latest.
func registryPackage(servers []fetch.MCPServer, p *Package) *fetch.MCPPackage {
	var latest *fetch.MCPPackage
	for _, s := range servers {
		for i := range s.Packages {
			pkg := &s.Packages[i]
			if !packageMatches(p.Registry, p.Name, pkg.RegistryType, pkg.Identifier) {
				continue
			}
			if pkg.Version == p.Version {
				return pkg
			}
			if latest == nil && s.IsLatest != nil && *s.IsLatest {
				latest = pkg
			}
		}
	}
	return latest
}

func (r *Report) readKeys(ctx context.Context, c *fetch.Client, query string, repo *model.Bundle) {
	var keys keySet
	p := r.Package
	// Prefer the checked release's spelling and description. Merge secrecy and required flags.
	for _, bundle := range []*model.Bundle{r.Ext.Bundle, repo} {
		if bundle == nil {
			continue
		}
		for _, f := range bundle.Files {
			if path.Base(f.Path) == manifestRegistry {
				readServerKeys(f.Data, p.Registry, p.Name, &keys)
			}
		}
	}
	if query == "" {
		query = unscoped(p.Name)
	}
	result, err := c.MCPRegistrySearch(ctx, fetch.UserCheck, query, fetch.MaxMCPSearchResults)
	if err != nil {
		r.Missing = append(r.Missing, missing(FactKeys, "MCP Registry", err))
	} else if pkg := registryPackage(result.Servers, p); pkg != nil {
		for _, v := range pkg.EnvVars {
			keys.add(v.Name, v.Description, v.Secret, v.Required)
		}
	}
	r.Keys = keys.keys
	var names []string
	for _, key := range r.Keys {
		if key.Secret {
			names = append(names, key.Name)
		}
	}
	if len(names) > 0 {
		r.Ext.Access[model.LineSecrets] = model.AccessLine{
			Level: model.LevelLimited, Source: model.SourceAuthor,
			Detail: model.Detail{Kind: model.DetailKeys, Values: names},
		}
	}
}
