package check

import (
	"context"
	"errors"

	"github.com/gitua-dev/purrmit/internal/env"
	"github.com/gitua-dev/purrmit/internal/fetch"
	"github.com/gitua-dev/purrmit/internal/launch"
	"github.com/gitua-dev/purrmit/internal/model"
	"github.com/gitua-dev/purrmit/internal/sanitize"
)

// The program a plugin's server or hook starts is often a package of npm or PyPI, not a file of
// the plugin. Such a package is checked the way its own link is: what the app would download is
// what decides about the plugin.

// maxPartPackages bounds the packages checked for one plugin.
const maxPartPackages = 10

// PackageState says how far the check of a package of a plugin got.
type PackageState uint8

// States of a package a plugin starts. The zero value is a package that was checked (Report is
// set); every other state is a package nobody looked into.
const (
	PackageChecked PackageState = iota
	// PackageAbsent: the registry serves no such package or version.
	PackageAbsent
	// PackageNoAnswer: the registry did not answer, or the download failed.
	PackageNoAnswer
	// PackageNoRelease: the launch names a range or a tag, so which release starts is unknown.
	PackageNoRelease
	// PackageOtherSource: the launch takes it from another registry or index.
	PackageOtherSource
	// PackageLookupsOff: a folder on this computer, and the user did not agree to lookups.
	PackageLookupsOff
	// PackagePastLimit: the plugin starts more packages than purrmit checks.
	PackagePastLimit
)

// Code is the stable name of a state in JSON.
func (s PackageState) Code() string {
	switch s {
	case PackageChecked:
		return "checked"
	case PackageAbsent:
		return "absent"
	case PackageNoAnswer:
		return "no-answer"
	case PackageNoRelease:
		return "no-exact-release"
	case PackageOtherSource:
		return "other-source"
	case PackageLookupsOff:
		return "lookups-off"
	case PackagePastLimit:
		return "past-limit"
	}
	return "unknown"
}

// PartPackage is one package the parts of a plugin start.
type PartPackage struct {
	// Name is the package's name in its registry; "" when the launch names an address, a path or
	// a repository instead, which is not repeated anywhere: it can hold a login. Part is the
	// server or hook that starts it.
	Registry, Name, Part string
	State                PackageState
	// Plugins are the plugins of a project that are this package, as the settings write them.
	Plugins []string
	// Report is the check of the package, set for PackageChecked.
	Report *Report
}

// Verdict is the verdict of the package's check; a package nobody looked into is worth a look.
func (p *PartPackage) Verdict() model.Verdict {
	if p.State != PackageChecked || p.Report == nil {
		return model.VerdictLook
	}
	v := p.Report.Verdict()
	if p.Report.Lists == 0 {
		// The lists were asked and did not answer.
		v = max(v, model.VerdictLook)
	}
	return v
}

// checkPackages checks every package the parts of a plugin start, each release once.
func (r *Report) checkPackages(ctx context.Context, e *env.Env, c *fetch.Client, progress func(Step)) (err error) {
	r.Packages, err = checkStarts(ctx, e, c, packageStarts(r.Parts), r.Local, progress)
	return err
}

// checkStarts checks the packages of the given launches; local is a folder on this computer, whose
// packages are looked up only when the user agreed to lookups.
func checkStarts(ctx context.Context, e *env.Env, c *fetch.Client, starts []packageStart, local bool, progress func(Step)) ([]PartPackage, error) {
	var out []PartPackage
	// seen is where the row of a package stands in out.
	seen := map[string]int{}
	checked := 0
	for _, start := range starts {
		info := launch.Parse(&start.launch)
		id, _ := info.PackageIdentity()
		p := PartPackage{Registry: registryLabel(id.Registry), Name: sanitize.Line(id.PublicName()), Part: start.part}
		key := id.Source()
		switch {
		case info.OtherSource:
			p.State = PackageOtherSource
		case id.Release == launch.ReleaseUnresolved:
			p.State = PackageNoRelease
		}
		if p.State != PackageChecked {
			// Launches nobody can look up are one row only when the row would say the same.
			key = "?" + p.State.Code() + " " + launch.PackageSource(id.Registry, p.Name, "")
			if p.Name == "" {
				key += p.Part + start.plugin
			}
		}
		if start.plugin != "" {
			p.Plugins = []string{start.plugin}
		}
		if i, have := seen[key]; have {
			out[i].Plugins = append(out[i].Plugins, p.Plugins...)
			continue
		}
		seen[key] = len(out)
		switch {
		case p.State != PackageChecked:
		case local && !c.LookupsOn():
			p.State = PackageLookupsOff
		case checked >= maxPartPackages:
			p.State = PackagePastLimit
		default:
			checked++
			var err error
			if p.State, p.Report, err = partPackage(ctx, e, c, id, progress); err != nil {
				return nil, err
			}
		}
		out = append(out, p)
	}
	return out, nil
}

// packageStart is a launch of a package and the part it belongs to.
type packageStart struct {
	launch model.Launch
	part   string
	// plugin is the plugin of a project that is the package, "" for a launch of a part.
	plugin string
}

// packageStarts lists the packages the parts of a plugin start, in the order of the parts.
func packageStarts(parts []model.Extension) []packageStart {
	var out []packageStart
	for i := range parts {
		for _, l := range launch.Packages(&parts[i]) {
			out = append(out, packageStart{launch: l, part: parts[i].Name})
		}
	}
	return out
}

func registryLabel(registry string) string {
	if registry == launch.RegistryPyPI {
		return "PyPI"
	}
	return "npm"
}

// partPackage checks one package; the error is only a cancelled check.
func partPackage(ctx context.Context, e *env.Env, c *fetch.Client, id launch.Identity, progress func(Step)) (PackageState, *Report, error) {
	kind := fetch.KindNPM
	if id.Registry == launch.RegistryPyPI {
		kind = fetch.KindPyPI
	}
	rep, err := runPackage(ctx, e, c, fetch.Link{Kind: kind, Name: id.Name, Version: id.Version}, c.LookupsOn(), progress)
	if err == nil {
		return PackageChecked, rep, nil
	}
	if ctx.Err() != nil {
		return 0, nil, &Failure{State: StateCancelled, Err: ctx.Err()}
	}
	var f *Failure
	if errors.As(err, &f) && (f.State == StateNotFound || f.State == StateRemoved) {
		return PackageAbsent, nil, nil
	}
	return PackageNoAnswer, nil, nil
}
