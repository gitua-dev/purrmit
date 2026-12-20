package fetch

import (
	"context"
	"encoding/json"
	"net/url"
	"strconv"
	"strings"
)

// MaxMCPSearchResults bounds the "limit" of a registry search.
const MaxMCPSearchResults = 50

// mcpSearchURL is the address of a registry search. The query keeps the order the recorded
// request has ("search" first).
func mcpSearchURL(query string, limit int) string {
	return "https://registry.modelcontextprotocol.io/v0/servers?search=" + url.QueryEscape(query) + "&limit=" + strconv.Itoa(limit)
}

// MCPEnvVar is an environment variable a server of the registry says it needs.
type MCPEnvVar struct {
	Name        string
	Description string
	// Required and Secret are the registry's isRequired and isSecret; an absent flag is false,
	// which is the registry schema's own default.
	Required bool
	Secret   bool
}

// MCPPackage is one way to run a registry server.
type MCPPackage struct {
	// RegistryType is "npm", "pypi", "oci", "nuget" or "mcpb".
	RegistryType string
	Identifier   string
	Version      string
	// RuntimeHint is the launcher the entry suggests ("npx", "uvx", "docker"); "" when none.
	RuntimeHint string
	EnvVars     []MCPEnvVar
}

// mcpOfficialMeta is the namespace of the registry's own metadata in an entry's "_meta", as the
// recorded answer names it. Metadata of other namespaces is not the registry's word.
const mcpOfficialMeta = "io.modelcontextprotocol.registry/official"

// MCPSearchResult is the answer of a registry search.
type MCPSearchResult struct {
	// Servers are the entries, in the order the registry gives them; empty (not nil) when
	// nothing matches.
	Servers []MCPServer
	// More is true when the registry says there are more results than were returned (it gave a
	// nextCursor). The caller may narrow the query or say the list is partial.
	More bool
}

// MCPServer is one entry of a registry search.
type MCPServer struct {
	// Name is the registry name ("com.pulsemcp/remote-filesystem").
	Name        string
	Description string
	Version     string
	// RepositoryURL and Subfolder say where the source lives; Subfolder is the folder of a
	// monorepo, "" when the repository is the server.
	RepositoryURL string
	Subfolder     string
	Packages      []MCPPackage
	// IsLatest is the registry's own flag (the "_meta" of its official namespace) of the newest
	// version of this name; nil when the entry has no such metadata.
	IsLatest *bool
}

// MCPRegistrySearch searches the official MCP registry for servers whose name matches query and
// returns their packages, in the order the registry gives them. limit is clamped to 1 through
// MaxMCPSearchResults. For UserCheck it is part of checking the selected package, even with lookups off. A search with no match is an empty list and no error. When the
// registry says there is more than it returned, More is set.
func (c *Client) MCPRegistrySearch(ctx context.Context, p Purpose, query string, limit int) (MCPSearchResult, error) {
	query = strings.TrimSpace(query)
	if query == "" || len(query) > 200 || hasUnsafeRune(query) {
		return MCPSearchResult{}, ErrNotALink
	}
	if limit < 1 {
		limit = 1
	}
	if limit > MaxMCPSearchResults {
		limit = MaxMCPSearchResults
	}
	if err := c.gate(p, classOwn); err != nil {
		return MCPSearchResult{}, err
	}
	data, err := c.readJSON(ctx, request{method: "GET", url: mcpSearchURL(query, limit), accept: "application/json"}, MaxJSONBytes)
	if err != nil {
		return MCPSearchResult{}, err
	}
	var doc struct {
		Servers *[]struct {
			Server struct {
				Name        string `json:"name"`
				Description string `json:"description"`
				Version     string `json:"version"`
				Repository  struct {
					URL       string `json:"url"`
					Subfolder string `json:"subfolder"`
				} `json:"repository"`
				Packages []struct {
					RegistryType string `json:"registryType"`
					Identifier   string `json:"identifier"`
					Version      string `json:"version"`
					RuntimeHint  string `json:"runtimeHint"`
					EnvVars      []struct {
						Name        string `json:"name"`
						Description string `json:"description"`
						IsRequired  bool   `json:"isRequired"`
						IsSecret    bool   `json:"isSecret"`
					} `json:"environmentVariables"`
				} `json:"packages"`
			} `json:"server"`
			Meta map[string]struct {
				IsLatest *bool `json:"isLatest"`
			} `json:"_meta"`
		} `json:"servers"`
		Metadata struct {
			NextCursor string `json:"nextCursor"`
		} `json:"metadata"`
	}
	if err := json.Unmarshal(data, &doc); err != nil || doc.Servers == nil {
		return MCPSearchResult{}, badBody("registry.modelcontextprotocol.io")
	}
	out := []MCPServer{}
	for _, e := range *doc.Servers {
		s := e.Server
		if s.Name == "" {
			return MCPSearchResult{}, badBody("registry.modelcontextprotocol.io")
		}
		srv := MCPServer{
			Name: s.Name, Description: s.Description, Version: s.Version,
			RepositoryURL: s.Repository.URL, Subfolder: s.Repository.Subfolder,
		}
		if m := e.Meta[mcpOfficialMeta]; m.IsLatest != nil {
			v := *m.IsLatest
			srv.IsLatest = &v
		}
		for _, pk := range s.Packages {
			mp := MCPPackage{RegistryType: pk.RegistryType, Identifier: pk.Identifier, Version: pk.Version, RuntimeHint: pk.RuntimeHint}
			for _, ev := range pk.EnvVars {
				mp.EnvVars = append(mp.EnvVars, MCPEnvVar{Name: ev.Name, Description: ev.Description, Required: ev.IsRequired, Secret: ev.IsSecret})
			}
			srv.Packages = append(srv.Packages, mp)
		}
		out = append(out, srv)
	}
	return MCPSearchResult{Servers: out, More: doc.Metadata.NextCursor != ""}, nil
}
