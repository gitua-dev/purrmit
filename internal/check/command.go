package check

import (
	"bytes"
	"path"
	"regexp"
	"strings"

	"github.com/gitua-dev/purrmit/internal/launch"
	"github.com/gitua-dev/purrmit/internal/model"
)

// NoCommand says why a package check could not determine a launch command.
type NoCommand uint8

const (
	NoCommandNone NoCommand = iota + 1
	NoCommandSeveral
	NoCommandUnread
)

// Code is the stable name of the reason.
func (n NoCommand) Code() string {
	switch n {
	case NoCommandNone:
		return "none"
	case NoCommandSeveral:
		return "several"
	case NoCommandUnread:
		return "unread"
	}
	return ""
}

// Command names are passed to package runners, including npx, which can invoke a shell.
// Reject names with shell syntax, paths or flags.
var (
	commandName   = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9_.-]*$`)
	pythonVersion = regexp.MustCompile(`^[0-9][A-Za-z0-9._+!-]*$`)
)

func chooseCommand[V any](commands map[string]V, preferred string) (string, NoCommand) {
	switch {
	case len(commands) == 0:
		return "", NoCommandNone
	case len(commands) == 1:
		for name := range commands {
			return name, 0
		}
	}
	if _, ok := commands[preferred]; ok {
		return preferred, 0
	}
	return "", NoCommandSeveral
}

func unscoped(name string) string {
	if _, base, ok := strings.Cut(name, "/"); ok {
		return base
	}
	return name
}

func npmCommand(doc *pkgDoc) (cmd *model.Launch, program string, no NoCommand) {
	preferred := unscoped(doc.name)
	name, why := chooseCommand(doc.bin, preferred)
	if why != 0 {
		return nil, "", why
	}
	if !commandName.MatchString(name) || doc.bin[name] == "" {
		return nil, "", NoCommandNone
	}
	spec := doc.name + "@" + doc.version
	// npx runs a package's only program, or the one named like the package, by itself. Naming it
	// apart from the package (-p) would write a line that says less to a reader: only the registry
	// knows whose program that is.
	cmd = &model.Launch{Command: "npx", Args: []string{"-y", spec}}
	if id, ok := launch.PackageIdentity(cmd); !ok || id.Release != launch.ReleaseExact {
		return nil, "", NoCommandNone
	}
	if name != preferred {
		program = name
	}
	return cmd, program, 0
}

func pypiCommand(doc *pkgDoc, bundle *model.Bundle) (*model.Launch, NoCommand) {
	preferred := launch.NormalizePyPIName(doc.name)
	if !commandName.MatchString(doc.name) || !pythonVersion.MatchString(doc.version) {
		return nil, NoCommandUnread
	}
	for _, file := range bundle.Files {
		dir := path.Dir(file.Path)
		dist, ok := strings.CutSuffix(dir, ".dist-info")
		if !ok || path.Base(file.Path) != "entry_points.txt" || strings.Contains(dir, "/") {
			continue
		}
		sep := strings.LastIndexByte(dist, '-')
		if sep < 0 || launch.NormalizePyPIName(dist[:sep]) != preferred {
			continue
		}
		script, why := chooseCommand(entryPoints(file.Data), preferred)
		if why != 0 {
			return nil, why
		}
		if !commandName.MatchString(script) {
			return nil, NoCommandNone
		}
		args := []string{script + "@" + doc.version}
		if script != preferred {
			args = []string{"--from", doc.name + "==" + doc.version, script}
		}
		return &model.Launch{Command: "uvx", Args: args}, 0
	}
	return nil, NoCommandUnread
}

// entryPoints reads only [console_scripts]. Entry point names are case-sensitive.
func entryPoints(data []byte) map[string]struct{} {
	data = bytes.TrimPrefix(data, []byte("\xef\xbb\xbf"))
	out := map[string]struct{}{}
	console := false
	for raw := range bytes.SplitSeq(data, []byte{'\n'}) {
		line := strings.TrimSpace(string(raw))
		if line == "" || strings.HasPrefix(line, "#") || strings.HasPrefix(line, ";") {
			continue
		}
		if strings.HasPrefix(line, "[") {
			console = line == "[console_scripts]"
			continue
		}
		if !console {
			continue
		}
		name, target, ok := strings.Cut(line, "=")
		if name = strings.TrimSpace(name); ok && name != "" && strings.TrimSpace(target) != "" {
			out[name] = struct{}{}
		}
	}
	return out
}
