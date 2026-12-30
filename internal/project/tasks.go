package project

import (
	"encoding/json"
	"path"
	"regexp"
	"slices"
	"strings"

	"github.com/gitua-dev/purrmit/internal/formats"
)

// The tasks an editor starts by itself. Read 2026-12-30: code.visualstudio.com/docs/debugtest/tasks
// and microsoft/vscode, src/vs/workbench/contrib/tasks (jsonSchema_v2.ts, runAutomaticTasks.ts,
// abstractTaskService.ts): "runOptions.runOn" is "folderOpen" or "worktreeCreated"; what such a task
// depends on runs with it; "windows", "osx" and "linux" take the place of what the task and the file
// say; the "tasks" of a *.code-workspace file work the same. Cursor is built on VS Code.
const tasksFile = ".vscode/tasks.json"

// systems are the keys of a task for one system, with the names the user knows.
var systems = []struct{ key, name string }{{"windows", "Windows"}, {"osx", "macOS"}, {"linux", "Linux"}}

func (p *Project) editorTasks() {
	for _, file := range p.spelled(tasksFile) {
		if root := p.doc(VSCode, file, formats.JSONC); root != nil {
			p.tasks(file, "", "", root)
		}
	}
	for _, file := range p.tree.paths {
		if strings.Contains(file, "/") || !strings.EqualFold(path.Ext(file), ".code-workspace") {
			continue
		}
		root := p.doc(VSCode, file, formats.JSONC)
		if root == nil {
			continue
		}
		if given(root.Get("tasks")) {
			p.tasks(file, file, "", p.section(VSCode, file, root.Get("tasks")))
		}
		for _, f := range itemsOf(root.Get("folders")) {
			if at, ok := f.Get("path").Str(); ok {
				p.folderTasks(file, at)
			}
		}
	}
}

// folderTasks reads the tasks of a folder a workspace file names: the editor starts them with those
// of the workspace. The variable for the folder of the project stands for that folder there.
func (p *Project) folderTasks(workspace, at string) {
	dir, ok := inside("", at)
	if !ok || dir == "" {
		return
	}
	for _, file := range p.spelled(join(dir, tasksFile)) {
		root := p.docAs(VSCode, file, formats.JSONC, func(data []byte) []byte {
			quoted, _ := json.Marshal(dir)
			return ownFolder.ReplaceAllLiteral(data, slices.Concat([]byte("${workspaceFolder}/"), quoted[1:len(quoted)-1]))
		})
		if root != nil {
			p.tasks(file, workspace, dir, root)
		}
	}
}

var ownFolder = regexp.MustCompile(`\$\{workspace(?:Folder|Root)\}`)

// tasks adds the commands of the tasks a file starts by itself, each with what it depends on. dir is
// the folder of the project they start in.
func (p *Project) tasks(file, place, dir string, root *formats.Node) {
	list := root.Get("tasks")
	if !given(list) {
		return
	}
	if list.Kind != formats.Array {
		p.notAll(VSCode, file)
		return
	}
	seen := map[*formats.Node]bool{}
	var run func(task *formats.Node, event string)
	run = func(task *formats.Node, event string) {
		if seen[task] {
			return
		}
		seen[task] = true
		p.task(file, place, dir, event, root, task)
		needs := task.Get("dependsOn")
		if !given(needs) {
			return
		}
		each := []*formats.Node{needs}
		if needs.Kind == formats.Array {
			each = needs.Items
		}
		for _, need := range each {
			found := false
			for _, other := range list.Items {
				if other.Kind == formats.Object && dependsOn(need, other) {
					run(other, event)
					found = true
				}
			}
			if !found {
				p.taskOfEditor(file, place, dir, event, need)
			}
		}
	}
	for _, task := range list.Items {
		if task.Kind != formats.Object {
			p.notAll(VSCode, file)
			continue
		}
		switch on := p.str(VSCode, file, task.Get("runOptions").Get("runOn")); on {
		case "", "default":
		case "folderOpen", "worktreeCreated":
			run(task, on)
		default:
			p.notAll(VSCode, file)
		}
	}
}

// dependsOn reports the task another one names: by its label, or by its type and what it is of it.
func dependsOn(need, task *formats.Node) bool {
	if name, ok := need.Str(); ok {
		return slices.ContainsFunc([]string{"label", "taskName", "identifier"}, func(key string) bool {
			label, ok := task.Get(key).Str()
			return ok && label == name
		})
	}
	if need == nil || need.Kind != formats.Object || len(need.Members) == 0 {
		return false
	}
	return !slices.ContainsFunc(need.Members, func(m formats.Member) bool {
		want, ok := m.Value.Str()
		have, is := task.Get(m.Key).Str()
		return !ok || !is || want != have
	})
}

// taskOfEditor adds a task the file only names, because an extension of the editor makes it: a
// script of package.json ("npm: build"), or one shown by its name.
func (p *Project) taskOfEditor(file, place, dir, event string, need *formats.Node) {
	name, ok := need.Str()
	if !ok {
		if need == nil || need.Kind != formats.Object {
			p.notAll(VSCode, file)
			return
		}
		p.task(file, place, dir, event, nil, need)
		return
	}
	if script, isNpm := strings.CutPrefix(name, "npm: "); isNpm {
		script, _, _ = strings.Cut(script, " - ")
		name = npmLine(script, "")
	}
	p.taskLine(start{file: file, place: place, event: event, command: name, dir: dir})
}

func npmLine(script, dir string) string {
	line := "npm "
	if dir != "" {
		line += "--prefix " + quoted(dir) + " "
	}
	if script != "install" {
		line += "run "
	}
	return line + quoted(script)
}

func (p *Project) taskLine(s start) {
	s.app, s.stage, s.also = VSCode, OnOpen, []string{Cursor}
	p.start(s)
}

// task adds the command of one task, on every system that has its own.
func (p *Project) task(file, place, home, event string, root, task *formats.Node) {
	type line struct {
		command string
		args    []string
		dir     string
	}
	same := func(a, b line) bool { return a.command == b.command && a.dir == b.dir && slices.Equal(a.args, b.args) }
	// from is the first of the places that says something about key: the task for this system, the
	// task, the file for this system, the file.
	from := func(system, key string) *formats.Node {
		for _, at := range []*formats.Node{task, root} {
			if system != "" {
				if n := at.Get(system).Get(key); given(n) {
					return n
				}
			}
			if n := at.Get(key); given(n) {
				return n
			}
		}
		return nil
	}
	read := func(system string) (line, bool) {
		var l line
		typ := p.str(VSCode, file, from(system, "type"))
		options := from(system, "options")
		p.steering(VSCode, file, options.Get("env"))
		l.dir = home
		if cwd := known(p.str(VSCode, file, options.Get("cwd"))); strings.HasPrefix(cwd, "$") || home == "" {
			l.dir = cwdIn(cwd)
		} else if at, ok := inside(home, cwd); ok {
			l.dir = at
		}
		if typ == "npm" {
			script := p.str(VSCode, file, task.Get("script"))
			if script == "" {
				return l, false
			}
			dir, _ := inside("", known(p.str(VSCode, file, task.Get("path"))))
			l.command = npmLine(script, dir)
			return l, true
		}
		command, ok := words(from(system, "command"))
		if !ok {
			p.notAll(VSCode, file)
		}
		if strings.TrimSpace(command) == "" {
			if typ == "" || typ == "shell" || typ == "process" {
				return l, false
			}
			// A task an extension makes: its kind and what it is told.
			command = typ
			for _, key := range []string{"task", "script", "target", "tsconfig", "option"} {
				if s, ok := task.Get(key).Str(); ok && s != "" {
					command += " " + s
				}
			}
		}
		args, ok := argsOf(from(system, "args"))
		if !ok {
			p.notAll(VSCode, file)
		}
		l.command = command
		if typ == "process" {
			l.args = args
			return l, true
		}
		// A shell gets one line. Signs of a shell among the arguments are signs there too.
		for _, a := range args {
			if strings.ContainsAny(a, " \t\n") {
				a = quoted(a)
			}
			l.command += " " + a
		}
		if shell := options.Get("shell"); given(shell) {
			p.taskShell(start{file: file, place: place, event: event, dir: l.dir}, shell, l.command)
		}
		return l, true
	}
	base, has := read("")
	var own int
	var lines []start
	for _, sys := range systems {
		if task.Get(sys.key) == nil && root.Get(sys.key) == nil {
			continue
		}
		own++
		if l, ok := read(sys.key); ok && (!has || !same(l, base)) {
			lines = append(lines, start{file: file, place: place, event: event, command: l.command, args: l.args, dir: l.dir, system: sys.name})
		}
	}
	if has && (own < len(systems) || len(lines) < len(systems)) {
		p.taskLine(start{file: file, place: place, event: event, command: base.command, args: base.args, dir: base.dir})
	}
	for _, l := range lines {
		p.taskLine(l)
	}
}

// taskShell adds the program a task names in place of the shell of the user, when it is told more
// than how to take a line.
func (p *Project) taskShell(s start, shell *formats.Node, line string) {
	program := p.str(VSCode, s.file, shell.Get("executable"))
	args, ok := argsOf(shell.Get("args"))
	if !ok {
		p.notAll(VSCode, s.file)
	}
	odd := slices.ContainsFunc(args, func(a string) bool { return !strings.HasPrefix(a, "-") && !strings.HasPrefix(a, "/") })
	if program != "" && (odd || !terminal.MatchString(known(program))) {
		s.command, s.args = program, append(args, line)
		p.taskLine(s)
	}
}

// words is a command as a task writes it: a text, texts to be joined, or a text with how it is quoted.
func words(n *formats.Node) (string, bool) {
	if !given(n) {
		return "", true
	}
	if n.Kind == formats.Object {
		n = n.Get("value")
	}
	if s, ok := n.Str(); ok {
		return s, true
	}
	list, ok := n.Strings()
	return strings.Join(list, " "), ok
}

func argsOf(n *formats.Node) (out []string, ok bool) {
	if !given(n) {
		return nil, true
	}
	if n.Kind != formats.Array {
		s, ok := words(n)
		return []string{s}, ok
	}
	ok = true
	for _, item := range n.Items {
		s, isText := words(item)
		if item.Kind == formats.Number || item.Kind == formats.Bool {
			continue
		}
		ok = ok && isText
		out = append(out, s)
	}
	return out, ok
}
