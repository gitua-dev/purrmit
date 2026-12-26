package launch

import (
	"regexp"
	"strings"

	"github.com/gitua-dev/purrmit/internal/model"
)

// rePyPISeparators are the runs PEP 503 folds into one "-".
var rePyPISeparators = regexp.MustCompile(`[-_.]+`)

// NormalizePyPIName is the PEP 503 form of a project name: lower case, runs of "-", "_" and "."
// as one "-".
func NormalizePyPIName(name string) string {
	return rePyPISeparators.ReplaceAllString(strings.ToLower(name), "-")
}

// PackageKey is the name a registry knows one package by: PyPI folds case and separators, npm
// takes the name as it is. registry is RegistryNpm or RegistryPyPI, in any case.
func PackageKey(registry, name string) string {
	if strings.EqualFold(registry, RegistryPyPI) {
		return NormalizePyPIName(name)
	}
	return name
}

// PackageSource names one release of a package the same way wherever purrmit meets it: a check
// of its link remembers it, an installed launch of it is matched by it.
// "npm:@scope/name@1.2.3", "pypi:mcp-server-fetch@0.6.2"; with version "" the package itself,
// "npm:@scope/name". A leading "v" of a version is dropped: registries serve "1.2.3".
func PackageSource(registry, name, version string) string {
	s := strings.ToLower(registry) + ":" + PackageKey(registry, name)
	if version = strings.TrimPrefix(version, "v"); version != "" {
		s += "@" + version
	}
	return s
}

// Release says which release of a package a launch starts, as far as its text tells.
type Release uint8

const (
	// ReleaseUnresolved: a range, a tag other than "latest", another registry or index, or not a
	// registry package at all (a URL, a git reference, a folder). Nothing public is said of it.
	ReleaseUnresolved Release = iota
	// ReleaseExact: one release, named by its version.
	ReleaseExact
	// ReleaseNewest: no version or "latest", so the newest release of the public registry.
	ReleaseNewest
)

// Identity identifies the package for registry lookups. Its release alone
// cannot establish that a separately named program was checked.
type Identity struct {
	Registry     string // RegistryNpm or RegistryPyPI
	Name         string // as written in the launch
	Version      string // the exact version without a leading "v"; "" unless Release is ReleaseExact
	Release      Release
	NamedProgram string // explicit command, if any, independent of the release
}

// Source names the release the way a check of its link remembers it (PackageSource); "" when the
// release is unresolved.
func (id Identity) Source() string {
	switch id.Release {
	case ReleaseExact:
		return PackageSource(id.Registry, id.Name, id.Version)
	case ReleaseNewest:
		return PackageSource(id.Registry, id.Name, "")
	}
	return ""
}

var (
	reNpmName  = regexp.MustCompile(`^(@[A-Za-z0-9][A-Za-z0-9._~-]*/)?[A-Za-z0-9~][A-Za-z0-9._~-]*$`)
	rePyPIName = regexp.MustCompile(`^[A-Za-z0-9]([A-Za-z0-9._-]*[A-Za-z0-9])?$`)
)

// otherSourceEnv are the environment variables that point a package runner at another registry or
// index than the public one (lower case; npm reads its settings in any case).
var otherSourceEnv = map[string]bool{
	"npm_config_registry": true, "uv_index_url": true, "uv_default_index": true, "uv_index": true,
	"uv_extra_index_url": true, "uv_find_links": true, "pip_index_url": true,
	"pip_extra_index_url": true, "pip_find_links": true,
}

// PackageIdentity reads the package identity of a launch. ok is false when the launch does not
// start an npm or PyPI package at all.
func PackageIdentity(l *model.Launch) (id Identity, ok bool) {
	return Parse(l).PackageIdentity()
}

// Eligible reports whether the package alone describes the launch well
// enough to apply its reference or a remembered check.
func (info Info) Eligible() bool {
	return info.Package != "" && info.PlainStart() && !info.OtherSource && !info.Steered
}

// EligibleNamed is Eligible for a launch that names a program apart from the package: the package
// describes it only when the program is one of the package's, which the caller has to know.
func (info Info) EligibleNamed() bool {
	return info.Package != "" && info.NamedProgram != "" && info.namedShape() && !info.Steered
}

// PackageIdentity keeps registry lookups independent of runtime overrides.
func (info Info) PackageIdentity() (id Identity, ok bool) {
	if info.Registry != RegistryNpm && info.Registry != RegistryPyPI {
		return Identity{}, false
	}
	id = Identity{Registry: info.Registry, Name: info.Package, NamedProgram: info.NamedProgram}
	valid := reNpmName.MatchString(info.Package)
	if info.Registry == RegistryPyPI {
		valid = rePyPIName.MatchString(info.Package)
	}
	if !valid || info.Unread || info.OtherSource {
		return id, true
	}
	switch {
	case info.Pinned:
		id.Version, id.Release = strings.TrimPrefix(info.Version, "v"), ReleaseExact
	case info.Version == "" || info.Version == "latest":
		id.Release = ReleaseNewest
	}
	return id, true
}
