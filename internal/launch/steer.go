package launch

import (
	"strings"

	"github.com/gitua-dev/purrmit/internal/model"
)

// What a launch resolves from is part of what was checked: a
// variable or an argument that steers where a package runner takes the package from, or how the
// runtime that runs it starts, is never asked for or written by an install, and an installed
// entry that sets one is not replaced. The rule is wider than Info.OtherSource, which only says
// the package is not the public one: PATH or NODE_OPTIONS leave the package as it is but not what
// runs it.

// steeringPrefixes are the variable name prefixes that steer a package runner or a runtime
// (compared in lower case: Windows names are case-insensitive, npm reads its settings in any
// case).
var steeringPrefixes = []string{"npm_config_", "yarn_", "pnpm_", "uv_", "pip_", "python", "ld_", "dyld_", "docker_", "xdg_", "bun_", "deno_"}

// steeringNames are whole variable names that steer a runner or a runtime (lower case).
var steeringNames = map[string]bool{
	"perl5opt": true, "rubyopt": true, "java_tool_options": true,
	"node_options": true, "node_path": true, "path": true, "home": true, "pathext": true,
	"comspec": true, "userprofile": true, "appdata": true, "localappdata": true,
	"xdg_config_home": true, "xdg_cache_home": true, "xdg_data_home": true,
}

// SteeringVar reports a variable name that steers where a package comes from or how its runtime
// starts.
func SteeringVar(name string) bool {
	low := strings.ToLower(name)
	if steeringNames[low] || InjectionVar(low) {
		return true
	}
	for _, p := range steeringPrefixes {
		if strings.HasPrefix(low, p) {
			return true
		}
	}
	return false
}

// InjectionVar identifies settings that can load code or redirect a package
// source. Ordinary environment overrides still restrict installation.
func InjectionVar(name string) bool {
	low := strings.ToLower(name)
	switch low {
	case "path", "node_path", "npm_config_script_shell", "npm_config_prefix", "npm_config_globalconfig",
		"uv_config_file", "pip_config_file", "node_options", "ld_preload", "ld_library_path", "ld_audit",
		"pythonpath", "pythonstartup", "pythonhome", "perl5opt", "perl5lib",
		"rubyopt", "rubylib", "java_tool_options", "_java_options", "jdk_java_options",
		"bash_env", "env", "npm_config_node_options", "npm_config_userconfig", "dotnet_startup_hooks", "git_ssh_command", "bun_config_registry":
		return true
	}
	if strings.HasPrefix(low, "dyld_") {
		return true
	}
	if strings.Contains(low, "registry") || strings.Contains(low, "index") {
		for _, prefix := range []string{"npm_config_", "yarn_", "pnpm_", "uv_", "pip_"} {
			if strings.HasPrefix(low, prefix) {
				return true
			}
		}
	}
	return false
}

// steeringArgs are the options of npx, uvx and pipx that steer the source of the package, add
// other packages to it or pick its runtime, by runner. A spelling with "=" counts the same.
var steeringArgs = map[Runner]map[string]bool{
	RunnerNpm: {
		"--registry": true, "--userconfig": true, "--globalconfig": true, "--node-options": true,
		"--prefix": true, "--cache": true, "--script-shell": true, "-w": true, "--workspace": true,
	},
	RunnerPyPI: {
		"--index": true, "--index-url": true, "--extra-index-url": true, "--default-index": true,
		"--find-links": true, "-i": true, "-f": true, "--with": true, "--with-requirements": true,
		"--with-editable": true, "--python": true, "--pip-args": true, "--index-strategy": true,
		"--config-file": true, "--constraints": true, "--overrides": true, "--no-index": true,
		"--directory": true, "--project": true, "--cache-dir": true,
	},
}

// SteeringArg reports an argument of a launch by runner that steers where its package comes
// from, adds another package or picks the runtime. uvx's -p (--python) counts; npx's -p
// is --package and does not.
func SteeringArg(r Runner, arg string) bool {
	flags := steeringArgs[r]
	if flags == nil {
		return false
	}
	name, _, _ := strings.Cut(arg, "=")
	switch {
	case flags[name]:
		return true
	case r == RunnerPyPI && arg == "-p":
		return true
	case r == RunnerNpm && strings.HasPrefix(name, "--@"):
		// --@scope:registry=URL
		return true
	}
	return false
}

// Steered reports a launch whose source or runtime is steered by its environment or its
// arguments: an install neither writes one nor replaces the release of one. The
// arguments read are those before the package's own (Info.Rest is the package's).
func Steered(l *model.Launch) bool {
	return Parse(l).Steered
}
