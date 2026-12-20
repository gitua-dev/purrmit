package fetch

import (
	"bytes"
	"context"
	"encoding/json"
	"net/url"
	"sort"
	"strings"
	"time"
)

// npmDocURL is the address of a package document. A scoped name keeps its "@" and encodes the
// slash, as the registry expects ("@scope%2Fname").
func npmDocURL(name string) string {
	return "https://registry.npmjs.org/" + url.PathEscape(name)
}

// npmDownloadsURL is the address of the weekly download count. Here the slash of a scoped name
// stays a slash.
func npmDownloadsURL(name string) string {
	parts := strings.Split(name, "/")
	for i, p := range parts {
		parts[i] = url.PathEscape(p)
	}
	return "https://api.npmjs.org/downloads/point/last-week/" + strings.Join(parts, "/")
}

// NPMPackage is what a package document tells about one version of a package.
//
// A fact the document does not give is absent: a nil pointer, an empty string or a nil map.
type NPMPackage struct {
	Name string
	// Created is the time the package first appeared (time.created).
	Created *time.Time

	// LatestVersion is dist-tags.latest and LatestPublished its publish time.
	LatestVersion   string
	LatestPublished *time.Time

	// Version is the version the facts below belong to: the one asked for, or the latest.
	Version   string
	Published *time.Time
	// PreviousVersion is the newest version published before Version that is not deprecated and,
	// unless Version is itself a pre-release, not a pre-release; "" when there is none.
	PreviousVersion   string
	PreviousPublished *time.Time

	// Deprecated is the deprecation text of Version; nil when it is not deprecated. A pointer
	// to "" means deprecated without a text.
	Deprecated *string
	// Bin maps command names to their files; nil when the version declares none.
	Bin map[string]string
	// RepositoryURL is the repository address as the document writes it ("git+https://...").
	RepositoryURL string
	// TarballURL is the address of Version's tarball (versions[v].dist.tarball). The document
	// gives the unpacked size, not the packed one.
	TarballURL   string
	UnpackedSize *int64

	// Description is the author's one-line description of Version (else of the package).
	Description string
	// Publisher is the npm account that published Version (versions[v]._npmUser.name); "" when
	// the document does not say. TrustedPublisher names the CI that published it through npm's
	// trusted publishing ("github", "gitlab"); then Publisher is the CI's name, not a person.
	Publisher        string
	TrustedPublisher string
	// Maintainers are the npm accounts that may publish the package, in document order.
	Maintainers []string
	// Dependencies are the names of Version's dependencies and peer dependencies, sorted.
	Dependencies []string
	// MCPName is Version's "mcpName": the name of the server in the MCP registry, which the
	// registry checks against this field. "" when absent.
	MCPName string
}

type npmDoc struct {
	Name        string                     `json:"name"`
	DistTags    map[string]string          `json:"dist-tags"`
	Time        map[string]json.RawMessage `json:"time"`
	Versions    map[string]json.RawMessage `json:"versions"`
	Repo        json.RawMessage            `json:"repository"`
	Description json.RawMessage            `json:"description"`
	Maintainers json.RawMessage            `json:"maintainers"`
}

// npmPlaceholderVersion is the one version of npm's "security holding package", which npm
// publishes under a malicious package's name after taking the package down.
const npmPlaceholderVersion = "0.0.1-security"

// removed tells whether the document is of a package npm serves nothing of: every version
// unpublished (no versions, "time.unpublished" set), or npm's placeholder (one version,
// 0.0.1-security, published by the account "npm" itself, which no author can publish as).
func (d npmDoc) removed() (*RemovedError, bool) {
	if len(d.Versions) == 0 {
		var un struct {
			Time string `json:"time"`
		}
		if raw := bytes.TrimSpace(d.Time["unpublished"]); len(raw) > 0 && raw[0] == '{' && json.Unmarshal(raw, &un) == nil {
			return &RemovedError{Registry: "npm", Unpublished: parseTime(un.Time)}, true
		}
		return nil, false
	}
	if len(d.Versions) != 1 || d.DistTags["latest"] != npmPlaceholderVersion {
		return nil, false
	}
	v, ok := d.version(npmPlaceholderVersion)
	if !ok || v.NPMUser.Name != "npm" {
		return nil, false
	}
	return &RemovedError{Registry: "npm", Placeholder: true}, true
}

// timeOf reads one entry of the "time" map; nil when it is absent or not a time (the key
// "unpublished" holds an object).
func (d npmDoc) timeOf(key string) *time.Time {
	var s string
	if json.Unmarshal(d.Time[key], &s) != nil {
		return nil
	}
	return parseTime(s)
}

// version reads the record of one version. A record that is null, not an object or not readable
// is an absent version.
func (d npmDoc) version(v string) (npmVersion, bool) {
	raw := bytes.TrimSpace(d.Versions[v])
	if len(raw) == 0 || raw[0] != '{' {
		return npmVersion{}, false
	}
	var nv npmVersion
	if json.Unmarshal(raw, &nv) != nil {
		return npmVersion{}, false
	}
	return nv, true
}

type npmVersion struct {
	Deprecated  json.RawMessage `json:"deprecated"`
	Bin         json.RawMessage `json:"bin"`
	Repo        json.RawMessage `json:"repository"`
	Description json.RawMessage `json:"description"`
	MCPName     json.RawMessage `json:"mcpName"`
	Deps        json.RawMessage `json:"dependencies"`
	PeerDeps    json.RawMessage `json:"peerDependencies"`
	NPMUser     struct {
		Name    string          `json:"name"`
		Trusted json.RawMessage `json:"trustedPublisher"`
	} `json:"_npmUser"`
	Dist struct {
		Tarball      string `json:"tarball"`
		UnpackedSize *int64 `json:"unpackedSize"`
	} `json:"dist"`
}

// NPMPackage fetches the document of an npm package and reads the facts of one version of it
// (version "" means the latest). It is the registry document of the pasted thing, so it runs
// under UserCheck even with lookups off.
//
// A missing package, or a version the package does not have, is a *NotFoundError; a package npm
// serves nothing of any more (unpublished, or replaced by its placeholder) is a *RemovedError.
func (c *Client) NPMPackage(ctx context.Context, p Purpose, name, version string) (*NPMPackage, error) {
	if !validNPMName(name) || (version != "" && !reVersion.MatchString(version)) {
		return nil, ErrNotALink
	}
	if err := c.gate(p, classOwn); err != nil {
		return nil, err
	}
	const host = "registry.npmjs.org"
	data, err := c.readJSON(ctx, request{method: "GET", url: npmDocURL(name), accept: "application/json"}, MaxNPMDocBytes)
	if err != nil {
		return nil, err
	}
	var doc npmDoc
	if err := json.Unmarshal(data, &doc); err != nil {
		return nil, badBody(host)
	}
	if gone, ok := doc.removed(); ok {
		return nil, gone
	}
	if len(doc.Versions) == 0 || doc.DistTags["latest"] == "" {
		return nil, badBody(host)
	}
	latest := doc.DistTags["latest"]
	if _, ok := doc.version(latest); !ok {
		return nil, badBody(host)
	}
	if version == "" {
		version = latest
	}
	v, ok := doc.version(version)
	if !ok {
		return nil, &NotFoundError{Host: host}
	}

	out := &NPMPackage{
		Name:            name,
		LatestVersion:   latest,
		LatestPublished: doc.timeOf(latest),
		Created:         doc.timeOf("created"),
		Version:         version,
		Published:       doc.timeOf(version),
		TarballURL:      v.Dist.Tarball,
		UnpackedSize:    v.Dist.UnpackedSize,
		Bin:             parseNPMBin(v.Bin, name),
	}
	// npm's own meaning: an empty string in "deprecated" (what lifting a deprecation writes) is
	// not deprecated; only a text, or a bare true, is.
	if d := jsonString(v.Deprecated); d != nil && *d != "" {
		out.Deprecated = d
	} else if isTrue(v.Deprecated) {
		empty := ""
		out.Deprecated = &empty
	}
	out.RepositoryURL = repoAddress(v.Repo)
	if out.RepositoryURL == "" {
		out.RepositoryURL = repoAddress(doc.Repo)
	}
	out.PreviousVersion, out.PreviousPublished = npmPrevious(doc, version)
	if d := jsonString(v.Description); d != nil {
		out.Description = *d
	} else if d := jsonString(doc.Description); d != nil {
		out.Description = *d
	}
	out.Publisher = v.NPMUser.Name
	if len(v.NPMUser.Trusted) > 0 {
		var tp struct {
			ID string `json:"id"`
		}
		if json.Unmarshal(v.NPMUser.Trusted, &tp) == nil {
			out.TrustedPublisher = tp.ID
		}
	}
	var people []struct {
		Name string `json:"name"`
	}
	if json.Unmarshal(doc.Maintainers, &people) == nil {
		for _, m := range people {
			if m.Name != "" {
				out.Maintainers = append(out.Maintainers, m.Name)
			}
		}
	}
	out.Dependencies = depNames(v.Deps, v.PeerDeps)
	if n := jsonString(v.MCPName); n != nil {
		out.MCPName = *n
	}
	return out, nil
}

// depNames reads the names of dependency maps (an unreadable one is skipped), sorted, once each.
func depNames(maps ...json.RawMessage) []string {
	set := map[string]bool{}
	for _, raw := range maps {
		var m map[string]json.RawMessage
		if json.Unmarshal(raw, &m) != nil {
			continue
		}
		for name := range m {
			set[name] = true
		}
	}
	if len(set) == 0 {
		return nil
	}
	out := make([]string, 0, len(set))
	for name := range set {
		out = append(out, name)
	}
	sort.Strings(out)
	return out
}

// npmPrevious finds the newest earlier version that is fit to be offered instead of version.
func npmPrevious(doc npmDoc, version string) (string, *time.Time) {
	cur := doc.timeOf(version)
	if cur == nil {
		return "", nil
	}
	curPre := isNPMPreRelease(version)
	best, bestTime := "", (*time.Time)(nil)
	for v := range doc.Versions {
		if v == version {
			continue
		}
		meta, ok := doc.version(v)
		if !ok {
			continue
		}
		if d := jsonString(meta.Deprecated); (d != nil && *d != "") || isTrue(meta.Deprecated) {
			continue
		}
		if isNPMPreRelease(v) && !curPre {
			continue
		}
		t := doc.timeOf(v)
		if t == nil || !t.Before(*cur) {
			continue
		}
		if bestTime == nil || t.After(*bestTime) || (t.Equal(*bestTime) && v > best) {
			best, bestTime = v, t
		}
	}
	return best, bestTime
}

// isNPMPreRelease reports a semver pre-release ("1.0.0-rc.1"). A "-" after a "+" belongs to the
// build metadata ("1.0.0+build-5") and does not make one.
func isNPMPreRelease(v string) bool {
	core, _, _ := strings.Cut(v, "+")
	return strings.Contains(core, "-")
}

func parseNPMBin(raw json.RawMessage, pkg string) map[string]string {
	if len(raw) == 0 {
		return nil
	}
	var asMap map[string]string
	if json.Unmarshal(raw, &asMap) == nil && len(asMap) > 0 {
		return asMap
	}
	var asString string
	if json.Unmarshal(raw, &asString) == nil && asString != "" {
		// "bin": "cli.js" means one command named like the package (without its scope).
		name := pkg
		if i := strings.LastIndex(name, "/"); i >= 0 {
			name = name[i+1:]
		}
		return map[string]string{name: asString}
	}
	return nil
}

// repoAddress reads "repository" in its two shapes: a string, or an object with "url".
func repoAddress(raw json.RawMessage) string {
	if len(raw) == 0 {
		return ""
	}
	var s string
	if json.Unmarshal(raw, &s) == nil {
		return s
	}
	var o struct {
		URL string `json:"url"`
	}
	if json.Unmarshal(raw, &o) == nil {
		return o.URL
	}
	return ""
}

func jsonString(raw json.RawMessage) *string {
	if len(raw) == 0 {
		return nil
	}
	var s string
	if json.Unmarshal(raw, &s) != nil {
		return nil
	}
	return &s
}

func isTrue(raw json.RawMessage) bool { return strings.TrimSpace(string(raw)) == "true" }

// parseTime reads an RFC 3339 time; nil when absent or unreadable, never the zero time.
func parseTime(s string) *time.Time {
	if s == "" {
		return nil
	}
	t, err := time.Parse(time.RFC3339Nano, s)
	if err != nil {
		return nil
	}
	return &t
}

// NPMWeeklyDownloads returns the downloads of the last week from the downloads endpoint. It is
// a lookup about the package, not its document: with lookups off it returns ErrLookupsOff for
// every purpose.
func (c *Client) NPMWeeklyDownloads(ctx context.Context, p Purpose, name string) (int64, error) {
	if !validNPMName(name) {
		return 0, ErrNotALink
	}
	if err := c.gate(p, classList); err != nil {
		return 0, err
	}
	data, err := c.readJSON(ctx, request{method: "GET", url: npmDownloadsURL(name), accept: "application/json"}, MaxJSONBytes)
	if err != nil {
		return 0, err
	}
	var body struct {
		Downloads *int64 `json:"downloads"`
	}
	if err := json.Unmarshal(data, &body); err != nil || body.Downloads == nil || *body.Downloads < 0 {
		return 0, badBody("api.npmjs.org")
	}
	return *body.Downloads, nil
}
