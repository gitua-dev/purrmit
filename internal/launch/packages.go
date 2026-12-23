package launch

import (
	"reflect"
	"slices"

	"github.com/gitua-dev/purrmit/internal/model"
)

// maxPackageDepth bounds the shells inside shells looked through for a package.
const maxPackageDepth = 4

// Packages are the launches of npm and PyPI packages a record comes to: its own launch, every
// command of the lines a hook runs, and what a shell in between is asked to run. A package started
// through a shell line is the same package as one started directly. Each launch carries the
// variables it would inherit, since one of them may name another registry. Nil when it starts none.
func Packages(ext *model.Extension) []model.Launch {
	var out []model.Launch
	add := func(l model.Launch) {
		if !slices.ContainsFunc(out, func(o model.Launch) bool { return reflect.DeepEqual(o, l) }) {
			out = append(out, l)
		}
	}
	var walk func(l model.Launch, depth int)
	line := func(commands []model.Launch, env []model.EnvVar, all bool, depth int) {
		env = slices.Clone(env)
		for _, l := range commands {
			if l.Command == "" {
				// `export NAME=value` holds for the commands after it.
				env = append(env, l.Env...)
				continue
			}
			l.Env = append(slices.Clone(env), l.Env...)
			l.EnvAll = l.EnvAll || all
			walk(l, depth)
		}
	}
	walk = func(l model.Launch, depth int) {
		info := Parse(&l)
		if _, ok := info.PackageIdentity(); ok {
			add(l)
			return
		}
		if depth >= maxPackageDepth {
			return
		}
		children := info.Indirect()
		if info.ShellCommand != "" && !info.Encoded {
			commands, _ := CheckedCommands(info.ShellCommand, nil, info.Positional)
			children = append(children, commands...)
		}
		line(children, l.Env, l.EnvAll, depth+1)
	}
	if len(ext.Events) == 0 {
		if ext.Launch != nil {
			walk(*ext.Launch, 0)
		}
		return out
	}
	var env []model.EnvVar
	all := false
	if ext.Launch != nil {
		env, all = ext.Launch.Env, ext.Launch.EnvAll
	}
	for _, ev := range ext.Events {
		if ev.Command == "" {
			continue
		}
		commands, _ := CheckedCommands(ev.Command, ev.Args, nil)
		line(commands, env, all, 0)
	}
	return out
}

// PublicName is the name of the package when a registry could hold it, and "" when what stands in
// its place is something else: an address, a path, a repository. Those can carry a login or a key,
// so nobody shows or stores them as a name.
func (id Identity) PublicName() string {
	re := reNpmName
	if id.Registry == RegistryPyPI {
		re = rePyPIName
	}
	if !re.MatchString(id.Name) {
		return ""
	}
	return id.Name
}
