package project

import (
	"path"
	"regexp"
	"slices"
	"strings"

	"github.com/gitua-dev/purrmit/internal/formats"
	"github.com/gitua-dev/purrmit/internal/sanitize"
)

// Dev containers. Read 2026-12-30: containers.dev/implementors/json_reference and
// containers.dev/implementors/spec: the file is .devcontainer/devcontainer.json, .devcontainer.json
// or .devcontainer/<folder>/devcontainer.json; "initializeCommand" runs on the computer of the user,
// the other commands in the container; a command is a line for a shell, a program with its arguments,
// or an object of several that run side by side.
var containerCommands = []struct {
	key   string
	stage Stage
}{
	{"initializeCommand", OnHost}, {"onCreateCommand", InContainer}, {"updateContentCommand", InContainer},
	{"postCreateCommand", InContainer}, {"postStartCommand", InContainer}, {"postAttachCommand", InContainer},
}

// Reach is what a dev container gets of the computer of the user.
type Reach struct {
	// Paths are the folders and files outside the project it sees.
	Paths []string
	// Docker: it controls the Docker of the user. Open: it runs with nearly all rights.
	Docker, Open bool
}

func (p *Project) containers() {
	const dir = ".devcontainer"
	p.behindLink(DevContainer, dir)
	files := slices.Concat(p.spelled(dir+"/devcontainer.json"), p.spelled(".devcontainer.json"))
	for _, at := range p.tree.below(dir) {
		if parts := strings.Split(at, "/"); len(parts) == 3 && strings.EqualFold(parts[2], "devcontainer.json") {
			files = append(files, at)
		}
	}
	for _, file := range files {
		root := p.doc(DevContainer, file, formats.JSONC)
		if root == nil {
			continue
		}
		place := ""
		if parts := strings.Split(file, "/"); len(parts) == 3 {
			place = parts[1]
		}
		before := len(p.Parts)
		for _, c := range containerCommands {
			n := root.Get(c.key)
			if !given(n) {
				continue
			}
			each := []*formats.Node{n}
			if n.Kind == formats.Object {
				each = each[:0]
				n.Each(func(_ string, v *formats.Node) { each = append(each, v) })
			}
			for _, one := range each {
				p.containerCommand(file, place, c.key, c.stage, one)
			}
		}
		if len(p.Parts) > before {
			p.reach(root)
		}
	}
}

func (p *Project) containerCommand(file, place, key string, stage Stage, n *formats.Node) {
	s := start{app: DevContainer, file: file, place: place, event: key, stage: stage}
	if line, ok := n.Str(); ok {
		s.command = line
		p.start(s)
		return
	}
	list, ok := n.Strings()
	if !ok {
		if given(n) {
			p.notAll(DevContainer, file)
		}
		return
	}
	if len(list) > 0 {
		s.command, s.args = list[0], list[1:]
		p.start(s)
	}
}

var (
	homeRef = regexp.MustCompile(`(?i)^(?:\$\{localEnv:(?:HOME|USERPROFILE)(?::[^}]*)?\})+|^\$HOME\b|^\$\{HOME\}`)
	hostRef = regexp.MustCompile(`(?i)^\$\{localEnv:[^:}]*:([^}]*)\}$`)
)

// reach notes what the container gets of the computer. What another file of it asks for (an image, a
// feature, a compose file) is not read, but for the two features that are about Docker itself.
func (p *Project) reach(root *formats.Node) {
	if is(root, "privileged", true) {
		p.Reach.Open = true
	}
	root.Get("features").Each(func(key string, _ *formats.Node) {
		switch name := strings.ToLower(key); {
		case strings.Contains(name, "docker-outside-of-docker"), strings.Contains(name, "docker-from-docker"):
			p.Reach.Docker = true
		case strings.Contains(name, "docker-in-docker"):
			p.Reach.Open = true
		}
	})
	for _, m := range itemsOf(root.Get("mounts")) {
		source, ok := m.Get("source").Str()
		if s, isText := m.Str(); isText {
			source, ok = mountSource(s), true
		}
		if ok {
			p.sees(source)
		}
	}
	args, _ := root.Get("runArgs").Strings()
	for i, a := range args {
		name, value, inline := strings.Cut(a, "=")
		if !inline && i+1 < len(args) {
			value = args[i+1]
		}
		switch name {
		case "--privileged":
			p.Reach.Open = p.Reach.Open || value != "false" || !inline
		case "-v", "--volume":
			p.sees(volumeSource(value))
		case "--mount":
			p.sees(mountSource(value))
		}
	}
}

func mountSource(s string) string {
	for _, part := range strings.Split(s, ",") {
		if key, value, ok := strings.Cut(strings.TrimSpace(part), "="); ok && (key == "source" || key == "src") {
			return value
		}
	}
	return ""
}

func volumeSource(s string) string {
	// The colon of a variable or of a drive is none between the two folders.
	depth := 0
	for i, c := range s {
		switch {
		case c == '{':
			depth++
		case c == '}':
			depth--
		case c == ':' && depth == 0 && i > 1:
			return s[:i]
		}
	}
	return ""
}

// sees adds one folder or file of the user, unless it is a part of the project or a volume that has
// only a name.
func (p *Project) sees(source string) {
	source = strings.TrimSpace(source)
	if m := hostRef.FindStringSubmatch(source); m != nil {
		source = m[1]
	}
	source = strings.ReplaceAll(homeRef.ReplaceAllLiteralString(source, "~"), `\`, "/")
	if strings.HasSuffix(source, "docker.sock") {
		p.Reach.Docker = true
		return
	}
	if at := AtRoot(source + "/"); at != source+"/" {
		// Below the project, or beside it.
		if source = path.Clean(at); source != ".." && !strings.HasPrefix(source, "../") {
			return
		}
	} else if !strings.HasPrefix(source, "~") && !strings.HasPrefix(source, "/") && (len(source) < 3 || source[1] != ':') && !strings.HasPrefix(source, "..") {
		return
	}
	if source = sanitize.Line(source); !slices.Contains(p.Reach.Paths, source) {
		p.Reach.Paths = append(p.Reach.Paths, source)
	}
}

func itemsOf(n *formats.Node) []*formats.Node {
	if n == nil {
		return nil
	}
	return n.Items
}
