package check

import (
	"strings"

	"github.com/gitua-dev/purrmit/internal/checks"
	"github.com/gitua-dev/purrmit/internal/launch"
	"github.com/gitua-dev/purrmit/internal/model"
	"github.com/gitua-dev/purrmit/internal/skillpath"
)

// NotInstallable is the reason an install cannot be offered. Zero allows an install.
type NotInstallable uint8

const (
	NotPlugin NotInstallable = iota + 1
	NotServer
	NotLaunch
	NotLocalServer
	NotIncomplete
	NotMalicious
	NotRemoved
	NotPlatformBuild
	NotSkillPaths
	// NotSourceOnly: the check read a PyPI source archive. Installing would build from source
	// and could use more than the files checked.
	NotSourceOnly
)

// Code is the stable name of the reason.
func (n NotInstallable) Code() string {
	switch n {
	case NotPlugin:
		return "plugin"
	case NotServer:
		return "not-server"
	case NotLaunch:
		return "launch"
	case NotLocalServer:
		return "local-server"
	case NotIncomplete:
		return "incomplete"
	case NotMalicious:
		return "malicious"
	case NotRemoved:
		return "removed"
	case NotPlatformBuild:
		return "platform-build"
	case NotSkillPaths:
		return "skill-paths"
	case NotSourceOnly:
		return "source-only"
	}
	return ""
}

// Installable reports whether the interface can offer «Поставити» and why it might be unavailable.
func (r *Report) Installable() NotInstallable {
	switch {
	case r.Plugin != nil || r.Ext.Kind == model.KindPlugin:
		return NotPlugin
	case r.Package != nil && r.Package.Removed != nil:
		return NotRemoved
	}
	for _, f := range r.Ext.Findings {
		if f.ID == checks.KnownMalicious {
			return NotMalicious
		}
	}
	if r.Ext.Kind == model.KindSkill {
		b := r.Ext.Bundle
		if b == nil || b.Truncated || len(b.Unfollowed) != 0 {
			return NotIncomplete
		}
		paths := make([]string, 0, len(b.Files)+len(b.Binary))
		for _, files := range [][]model.BundleFile{b.Files, b.Binary} {
			for _, f := range files {
				paths = append(paths, f.Path)
			}
		}
		if skillpath.Problem(paths) != "" {
			return NotSkillPaths
		}
		return 0
	}
	switch {
	case r.Package != nil && strings.EqualFold(r.Package.Registry, launch.RegistryPyPI) && !r.Package.PureWheel:
		if sourceArchive(r.Ext.Bundle) {
			return NotSourceOnly
		}
		return NotPlatformBuild
	case r.Server != nil && r.Server.Launch == LaunchLocal:
		return NotLocalServer
	case r.Server != nil && r.Server.Launch != LaunchPackage:
		return NotLaunch
	case r.Package != nil && !r.Package.LooksLikeServer:
		return NotServer
	case r.Package == nil || r.Command == nil:
		return NotLaunch
	}
	return 0
}

// sourceArchive reports that the files read are a Python source archive, not a wheel: PKG-INFO at
// its root (every sdist has one; the archive's own top folder is stripped) and no
// <name>.dist-info/WHEEL (every wheel has one, at its root).
func sourceArchive(b *model.Bundle) bool {
	if b == nil {
		return false
	}
	pkgInfo := false
	for _, files := range [][]model.BundleFile{b.Files, b.Binary} {
		for _, f := range files {
			dir, name, _ := strings.Cut(f.Path, "/")
			switch {
			case f.Path == "PKG-INFO":
				pkgInfo = true
			case name == "WHEEL" && strings.HasSuffix(dir, ".dist-info"):
				return false
			}
		}
	}
	return pkgInfo
}
