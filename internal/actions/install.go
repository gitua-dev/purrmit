package actions

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"
	"slices"
	"sort"
	"strings"

	"github.com/gitua-dev/purrmit/internal/clients"
	"github.com/gitua-dev/purrmit/internal/env"
	"github.com/gitua-dev/purrmit/internal/formats"
	"github.com/gitua-dev/purrmit/internal/install"
	"github.com/gitua-dev/purrmit/internal/launch"
	"github.com/gitua-dev/purrmit/internal/model"
	"github.com/gitua-dev/purrmit/internal/skillpath"
	"github.com/gitua-dev/purrmit/internal/store"
	"github.com/gitua-dev/purrmit/internal/writer"
)

// An install adds a server entry to the app's user-level config or updates the package
// argument of another installed release of the same package. It writes a skill into the
// app's own skill folder. Each app gets one Change and history row. A shared install ID
// lets «Скасувати встановлення» undo them together.
// Undo deletes an added entry by name, so history keeps no variable values.

// Errors of an install.
var (
	// ErrNoPackageArg: the installed release cannot be replaced, because its package argument is
	// not where purrmit can find it.
	ErrNoPackageArg = errors.New("actions: the package argument of the installed release is not found")
	// ErrExists: a skill folder of the name is there already.
	ErrExists = errors.New("actions: a folder of that name is there already")
	// ErrOtherSource: the installed entry or a variable supplied for the install changes
	// where the package comes from or how it starts. The install neither writes a new
	// entry nor replaces the existing one.
	ErrOtherSource = errors.New("actions: the entry steers where its package comes from")
	// ErrCmdChars: the launch requires `cmd /c`, and an argument contains a character cmd.exe
	// interprets itself. Nothing is written for that app.
	ErrCmdChars = errors.New("actions: an argument cannot pass through cmd /c as it is")
)

// Installed is what an install planned for one app, for the screens.
type Installed struct {
	App model.ClientID
	// Name is the name assigned to the entry or folder. It can differ from the requested
	// name if that name is already taken.
	Name string
	// File is the settings file written, or the skill folder.
	File string
}

// Installed returns what an install plans; nil for any other change.
func (c *Change) Installed() *Installed { return c.installed }

// PrepareInstall plans installing r into app. replace is the record of another release of the
// same package the app has at the user's level (install.Replace); nil adds a new entry.
func PrepareInstall(e *env.Env, r *install.Request, app model.ClientID, replace *model.Extension) (*Change, error) {
	switch {
	case !install.Writes(app):
		return nil, ErrNotOffered
	case r.Skill != nil:
		if !install.TakesSkills(app) || replace != nil {
			return nil, ErrNotOffered
		}
		return installSkill(e, r, app)
	case r.Server != nil && replace != nil:
		return replaceRelease(e, r, app, replace)
	case r.Server != nil:
		return installServer(e, r, app)
	}
	return nil, ErrNotOffered
}

// serverFile is the file a server of the user's level is installed into: the first file of the
// app's list that is there, else the first of the list (created by the write).
func serverFile(e *env.Env, app model.ClientID) (string, clients.FileSpec, []byte, error) {
	paths, spec := clients.ServerFiles(e, app, "user")
	if app == install.ClaudeCode {
		paths, spec = appPaths(e, app, "mcp", "user")
	}
	if len(paths) == 0 || spec.ServersKey == "" {
		return "", spec, nil, ErrNotOffered
	}
	for _, p := range paths {
		data, err := writer.Read(e, p)
		if err != nil {
			return "", spec, nil, err
		}
		if data != nil {
			return p, spec, data, nil
		}
	}
	return paths[0], spec, nil, nil
}

// installServer plans adding a server entry.
func installServer(e *env.Env, r *install.Request, app model.ClientID) (*Change, error) {
	s := r.Server
	for _, v := range s.Vars {
		if launch.SteeringVar(v.Name) {
			return nil, ErrOtherSource
		}
	}
	if launch.Steered(&s.Launch) {
		return nil, ErrOtherSource
	}
	l, ok := install.LaunchFor(app, e.OS, s.Launch)
	if !ok {
		return nil, ErrCmdChars
	}
	file, spec, before, err := serverFile(e, app)
	if err != nil {
		return nil, err
	}
	format, ok := spec.ParseFormat()
	if !ok {
		return nil, ErrNotOffered
	}
	var root *formats.Node
	if before != nil {
		doc, err := formats.Parse(before, format)
		if err != nil {
			return nil, fmt.Errorf("%w: the file does not parse: %w", writer.ErrUnsafe, err)
		}
		root = doc.Root
	}
	servers := at(root, writer.Keys(spec.ServersKey))
	if servers != nil && servers.Kind != formats.Object {
		return nil, fmt.Errorf("%w: %s is not a map", writer.ErrUnsafe, spec.ServersKey)
	}
	name := install.FreeName(s.Name, func(k string) bool { return at(servers, writer.Keys(k)) != nil })
	entry := writer.Keys(spec.ServersKey, name)

	var edits []writer.Edit
	var inputs []string
	switch {
	case format == formats.TOML:
		edits = []writer.Edit{writer.AppendText(tomlServer(spec.ServersKey, name, l, s.Vars))}
	case app == install.VSCode:
		var value *writer.Value
		value, inputs, edits = vscodeServer(root, name, l, s.Vars)
		edits = append([]writer.Edit{writer.Set(entry, value)}, edits...)
	default:
		edits = []writer.Edit{writer.Set(entry, jsonServer(app, l, s.Vars))}
	}
	plan, err := writer.Make(file, format, before, edits...)
	if err != nil {
		return nil, err
	}
	after, err := parseAfter(plan)
	if err != nil {
		return nil, err
	}
	masked := varNames(s.Vars)
	u := undoFile{
		Version: undoVersion, App: string(app), Role: clients.RoleServer, Scope: model.ScopeUser.Code(),
		File: file, Format: formatName(format), Entry: pathOf(entry), Masked: masked, Inputs: inputs,
	}
	if len(inputs) > 0 {
		// Keep each new input's digest so undo removes it only if it is unchanged.
		// Also remember whether the input list was created by this install.
		u.InputDigests = map[string]string{}
		if list := at(after, writer.Keys("inputs")); list != nil && list.Kind == formats.Array {
			for _, it := range list.Items {
				if id, ok := it.Get("id").Str(); ok && slices.Contains(inputs, id) {
					u.InputDigests[id] = treeDigest(it)
				}
			}
		}
		u.InputsNew = at(root, writer.Keys("inputs")) == nil
	}
	if format != formats.TOML && (servers == nil || allMadeFor(e, file, servers, writer.Keys(spec.ServersKey))) {
		// The server map purrmit makes goes with the last entry purrmit put into it; the config file
		// stays.
		u.Created = pathOf(writer.Keys(spec.ServersKey))
	}
	data, err := json.Marshal(u)
	if err != nil {
		return nil, err
	}
	row := store.HistoryRow{
		App: string(app), Kind: model.KindLocalServer.Code(), Name: name, Scope: model.ScopeUser.Code(),
		File: e.TildePath(file), Action: store.ActionInstall, How: store.HowAdd,
		Digest: maskedDigest(at(after, entry), masked), Install: r.ID,
		Ext: model.MakeID(app, model.ScopeUser, e.TildePath(file), name),
	}
	return &Change{plan: plan, add: &row, copy: data, installed: &Installed{App: app, Name: name, File: file}}, nil
}

// envVars are the variables an entry gets, in the order given: those with a value; for VS Code
// a key gets a reference to its input instead (ref), whether a value was typed or not.
func envVars(vars []install.Var, ref func(install.Var) string) []writer.Member {
	var out []writer.Member
	for _, v := range vars {
		switch {
		case ref != nil && v.Secret:
			out = append(out, writer.Member{Key: v.Name, Value: writer.String(ref(v))})
		case v.Value != "":
			out = append(out, writer.Member{Key: v.Name, Value: writer.String(v.Value)})
		}
	}
	return out
}

// jsonServer builds the Claude Code entry with its "type" or the Claude Desktop entry.
func jsonServer(app model.ClientID, l model.Launch, vars []install.Var) *writer.Value {
	var m []writer.Member
	if app == install.ClaudeCode {
		m = append(m, writer.Member{Key: "type", Value: writer.String("stdio")})
	}
	m = append(m,
		writer.Member{Key: "command", Value: writer.String(l.Command)},
		writer.Member{Key: "args", Value: writer.Strings(l.Args...)},
	)
	if env := envVars(vars, nil); len(env) > 0 {
		m = append(m, writer.Member{Key: "env", Value: writer.Object(env...)})
	}
	return writer.Object(m...)
}

// vscodeServer builds an entry and the inputs VS Code uses to prompt for and protect its
// own keys. purrmit never writes a key value. It reuses an input of the same ID and shape
// and chooses the next free ID when the existing input has a different shape.
func vscodeServer(root *formats.Node, name string, l model.Launch, vars []install.Var) (*writer.Value, []string, []writer.Edit) {
	existing := at(root, writer.Keys("inputs"))
	if existing != nil && existing.Kind != formats.Array {
		existing = nil
	}
	have := map[string]*formats.Node{}
	if existing != nil {
		for _, it := range existing.Items {
			if id, ok := it.Get("id").Str(); ok {
				have[id] = it
			}
		}
	}
	var ids []string
	var newInputs []*writer.Value
	ref := func(v install.Var) string {
		id := install.FreeName(name+"-"+v.Name, func(id string) bool {
			n, ok := have[id]
			return ok && !keyInput(n)
		})
		if _, ok := have[id]; !ok {
			have[id] = &formats.Node{}
			ids = append(ids, id)
			newInputs = append(newInputs, writer.Object(
				writer.Member{Key: "type", Value: writer.String("promptString")},
				writer.Member{Key: "id", Value: writer.String(id)},
				writer.Member{Key: "description", Value: writer.String(v.Name + " (" + name + ")")},
				writer.Member{Key: "password", Value: writer.Bool(true)},
			))
		}
		return "${input:" + id + "}"
	}
	m := []writer.Member{
		{Key: "type", Value: writer.String("stdio")},
		{Key: "command", Value: writer.String(l.Command)},
		{Key: "args", Value: writer.Strings(l.Args...)},
	}
	if env := envVars(vars, ref); len(env) > 0 {
		m = append(m, writer.Member{Key: "env", Value: writer.Object(env...)})
	}
	var edits []writer.Edit
	switch {
	case len(newInputs) == 0:
	case at(root, writer.Keys("inputs")) == nil:
		edits = append(edits, writer.Set(writer.Keys("inputs"), writer.Array(newInputs...)))
	case existing == nil:
		// "inputs" is there but is not a list: not touched, the plan's verification refuses.
		edits = append(edits, writer.Append(writer.Keys("inputs"), newInputs[0]))
	default:
		for _, in := range newInputs {
			edits = append(edits, writer.Append(writer.Keys("inputs"), in))
		}
	}
	return writer.Object(m...), ids, edits
}

// keyInput reports an input VS Code asks a key through: a hidden prompt.
func keyInput(n *formats.Node) bool {
	t, _ := n.Get("type").Str()
	p := n.Get("password")
	return t == "promptString" && p != nil && p.Kind == formats.Bool && p.Bool
}

// tomlServer builds Codex's entry and an env table if it has variables.
func tomlServer(serversKey, name string, l model.Launch, vars []install.Var) string {
	var b strings.Builder
	fmt.Fprintf(&b, "[%s.%s]\ncommand = %s\nargs = [", serversKey, name, tomlString(l.Command))
	for i, a := range l.Args {
		if i > 0 {
			b.WriteString(", ")
		}
		b.WriteString(tomlString(a))
	}
	b.WriteString("]\n")
	if env := envVars(vars, nil); len(env) > 0 {
		fmt.Fprintf(&b, "\n[%s.%s.env]\n", serversKey, name)
		for _, v := range vars {
			if v.Value != "" {
				fmt.Fprintf(&b, "%s = %s\n", v.Name, tomlString(v.Value))
			}
		}
	}
	return b.String()
}

// tomlString is a TOML basic string.
func tomlString(s string) string {
	var b strings.Builder
	b.WriteByte('"')
	for _, r := range s {
		switch {
		case r == '"' || r == '\\':
			b.WriteByte('\\')
			b.WriteRune(r)
		case r == '\n':
			b.WriteString(`\n`)
		case r == '\t':
			b.WriteString(`\t`)
		case r == '\r':
			b.WriteString(`\r`)
		case r < 0x20 || r == 0x7f:
			fmt.Fprintf(&b, `\u%04X`, r)
		default:
			b.WriteRune(r)
		}
	}
	b.WriteByte('"')
	return b.String()
}

// varNames are the names of the keys of an install, sorted: what the digest masks.
func varNames(vars []install.Var) []string {
	out := make([]string, 0, len(vars))
	for _, v := range vars {
		if v.Secret {
			out = append(out, v.Name)
		}
	}
	sort.Strings(out)
	return slices.Compact(out)
}

// maskedDigest is the tree digest of an entry with the values of the named variables of its
// "env" left out.
func maskedDigest(entry *formats.Node, names []string) string {
	return treeDigest(maskEnv(entry, names))
}

func maskEnv(entry *formats.Node, names []string) *formats.Node {
	if entry == nil || entry.Kind != formats.Object || len(names) == 0 {
		return entry
	}
	out := *entry
	out.Members = slices.Clone(entry.Members)
	for i, m := range out.Members {
		if m.Key != "env" || m.Value == nil || m.Value.Kind != formats.Object {
			continue
		}
		env := *m.Value
		env.Members = slices.Clone(m.Value.Members)
		for j, v := range env.Members {
			if slices.Contains(names, v.Key) {
				env.Members[j].Value = &formats.Node{Kind: formats.String, Text: "\x00masked"}
			}
		}
		out.Members[i].Value = &env
	}
	return &out
}

// replaceRelease plans setting the package argument of an installed release to the new one
// and leaves the other fields alone. The undo puts the old arguments back (HowArgs).
func replaceRelease(e *env.Env, r *install.Request, app model.ClientID, ext *model.Extension) (*Change, error) {
	if ext.Client != app || ext.Scope != model.ScopeUser || ext.State == model.StateDisabledByPurrmit {
		return nil, ErrNotOffered
	}
	rl, ok := rule(ext)
	if !ok || rl.locate == nil {
		return nil, ErrNotOffered
	}
	loc, err := rl.locate(e, ext)
	if err != nil {
		return nil, err
	}
	before, doc, err := readDoc(e, loc)
	if err != nil {
		return nil, err
	}
	entry := at(doc.Root, loc.entry)
	command, _ := entry.Get("command").Str()
	args, isList := entry.Get("args").Strings()
	if !isList {
		return nil, ErrNoPackageArg
	}
	current := &model.Launch{Command: command, Args: args, Env: envNames(entry)}
	if launch.Steered(current) {
		return nil, ErrOtherSource
	}
	i, spec := packageArg(current, r.Server.Package)
	if i < 0 || !sameRunner(current, i, spec, r.Server) {
		return nil, ErrNoPackageArg
	}
	array := append(slices.Clone(loc.entry), writer.K("args"))
	text, err := writer.StringArrayText(doc, array)
	if err != nil {
		return nil, err
	}
	plan, err := writer.Make(loc.file, loc.format, before, writer.Set(append(slices.Clone(array), writer.I(i)), writer.String(spec)))
	if err != nil {
		return nil, err
	}
	after, err := formats.Parse(plan.After, plan.Format)
	if err != nil {
		return nil, err
	}
	written, err := writer.StringArrayText(after, array)
	if err != nil {
		return nil, err
	}
	u := undoOf(ext, loc)
	u.Args, u.ArgsText, u.Command = pathOf(array), text, digest(command)
	data, err := json.Marshal(u)
	if err != nil {
		return nil, err
	}
	row := rowOf(e, ext, store.ActionInstall, store.HowArgs, digest(written))
	row.Install = r.ID
	name := ext.Name
	return &Change{plan: plan, add: &row, copy: data, deps: loc.deps, installed: &Installed{App: app, Name: name, File: loc.file}}, nil
}

// envNames are the names of an entry's variables (its "env" map), without their values.
func envNames(entry *formats.Node) []model.EnvVar {
	env := entry.Get("env")
	if env == nil || env.Kind != formats.Object {
		return nil
	}
	out := make([]model.EnvVar, 0, len(env.Members))
	for _, m := range env.Members {
		out = append(out, model.EnvVar{Name: m.Key})
	}
	return out
}

// specPrefixes are the spellings of an option that carries the package spec in the same argument.
var specPrefixes = []string{"--package=", "--from=", "--spec="}

// packageArg finds the first argument that names the package in id. A later command
// with the same name stays untouched. It returns the argument index and a replacement
// for the release in id using the launch's spelling:
// "name@1.2.3" for npm and for a bare uvx package, "name==1.2.3" where the launch used "==", a
// range or --from; an option spelled with "=" (--package=, --from=) and Python extras
// ("name[cli]") stay. -1 when no argument names it.
func packageArg(l *model.Launch, id launch.Identity) (int, string) {
	info := launch.Parse(l)
	if info.Registry != id.Registry || launch.PackageKey(info.Registry, info.Package) != launch.PackageKey(id.Registry, id.Name) {
		return -1, ""
	}
	for i, a := range l.Args {
		prefix, spec := "", a
		for _, p := range specPrefixes {
			if strings.HasPrefix(a, p) {
				prefix, spec = p, a[len(p):]
				break
			}
		}
		afterFrom := prefix == "--from=" || prefix == "--spec=" || i > 0 && (l.Args[i-1] == "--from" || l.Args[i-1] == "--spec")
		if id.Registry == launch.RegistryNpm {
			name := spec
			if at := strings.LastIndexByte(spec, '@'); at > 0 {
				name = spec[:at]
			}
			if name != info.Package {
				continue
			}
			return i, prefix + name + "@" + id.Version
		}
		head, op := spec, ""
		if j := strings.IndexAny(spec, "=<>~!@"); j >= 0 {
			head, op = spec[:j], spec[j:]
		}
		name := head
		if k := strings.IndexByte(head, '['); k > 0 {
			name = head[:k]
		}
		if name == "" || launch.PackageKey(id.Registry, name) != launch.PackageKey(id.Registry, info.Package) {
			continue
		}
		if strings.HasPrefix(op, "@") && !afterFrom {
			return i, prefix + head + "@" + id.Version
		}
		if op == "" && !afterFrom {
			return i, prefix + head + "@" + id.Version
		}
		return i, prefix + head + "==" + id.Version
	}
	return -1, ""
}

// sameRunner reports whether the launch, with argument i set to spec, starts what the check
// checked: the same package at exactly the release installed, from the public registry,
// running the same program as the checked launch (the package's own when it names none). A
// launch that runs another program of the package (`uvx --from pkg tool`, `npx -p pkg tool`) is
// not replaced: the new release may not have that program.
func sameRunner(l *model.Launch, i int, spec string, s *install.Server) bool {
	next := &model.Launch{Command: l.Command, Args: slices.Clone(l.Args), Env: l.Env}
	next.Args[i] = spec
	got, ok := launch.PackageIdentity(next)
	if !ok || launch.Steered(next) || got.Release != launch.ReleaseExact || got.Version != s.Package.Version ||
		got.Registry != s.Package.Registry || launch.PackageKey(got.Registry, got.Name) != launch.PackageKey(s.Package.Registry, s.Package.Name) {
		return false
	}
	checked := s.Package
	if named := launch.Parse(&s.Launch).NamedProgram; named != "" {
		checked.NamedProgram = named
	}
	return install.SameProgram(got, checked)
}

// skillWrite writes a skill folder: into a hidden folder next to its place first, then renamed
// into place, so the app's folder never holds half a skill.
type skillWrite struct {
	dir   string
	files []model.BundleFile
}

// installSkill plans writing a skill folder into the app's own skill folder.
func installSkill(e *env.Env, r *install.Request, app model.ClientID) (*Change, error) {
	base, err := skillBase(e, app)
	if err != nil {
		return nil, err
	}
	if err := ownFolder(e, base); err != nil {
		return nil, err
	}
	// Check again after check.Installable: reject names that resolve to the same file
	// on any supported system.
	paths := make([]string, len(r.Skill.Files))
	for i, f := range r.Skill.Files {
		paths[i] = f.Path
	}
	if p := skillpath.Problem(paths); p != "" {
		return nil, fmt.Errorf("%w: the skill's file names %s", writer.ErrUnsafe, p)
	}
	for _, f := range r.Skill.Files {
		if !filepath.IsLocal(filepath.FromSlash(f.Path)) || strings.Contains(f.Path, `\`) {
			return nil, fmt.Errorf("%w: %q", writer.ErrUnsafe, f.Path)
		}
	}
	dir := filepath.Join(base, r.Skill.Name)
	switch _, err := e.Lstat(dir); {
	case err == nil:
		return nil, ErrExists
	case !errors.Is(err, fs.ErrNotExist):
		return nil, err
	}
	token := strings.ToLower(rand.Text())[:16]
	u := undoFile{
		Version: undoVersion, App: string(app), Role: clients.RoleSkill, Scope: model.ScopeUser.Code(),
		File: dir, Moved: filepath.Join(movedDir(e), token, r.Skill.Name),
	}
	data, err := json.Marshal(u)
	if err != nil {
		return nil, err
	}
	row := store.HistoryRow{
		App: string(app), Kind: model.KindSkill.Code(), Name: r.Skill.Name, Scope: model.ScopeUser.Code(),
		File: e.TildePath(dir), Action: store.ActionInstall, How: store.HowAdd,
		Digest: filesDigest(r.Skill.Files), Install: r.ID,
	}
	return &Change{skill: &skillWrite{dir: dir, files: r.Skill.Files}, add: &row, copy: data,
		installed: &Installed{App: app, Name: r.Skill.Name, File: dir}}, nil
}

// skillBase is the app's own folder of user skills.
func skillBase(e *env.Env, app model.ClientID) (string, error) {
	switch app {
	case install.ClaudeCode:
		dir, ok := e.Expand("{env:CLAUDE_CONFIG_DIR} || {home}/.claude")
		if !ok {
			return "", ErrNotOffered
		}
		return filepath.Join(dir, "skills"), nil
	case install.Codex:
		paths, _ := appPaths(e, app, "skills", "user")
		if len(paths) == 0 {
			return "", ErrNotOffered
		}
		return paths[0], nil
	}
	return "", ErrNotOffered
}

// do writes the folder. Files are readable by the user alone and never executable.
func (s *skillWrite) do(e *env.Env) error {
	if _, err := e.Lstat(s.dir); !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("%w: %s", writer.ErrChanged, s.dir)
	}
	parent := filepath.Dir(s.dir)
	if err := ownFolder(e, parent); err != nil {
		return err
	}
	if err := e.MkdirAll(parent, 0o700); err != nil {
		return fmt.Errorf("%w: %s: %w", refused(err), parent, err)
	}
	tmp := filepath.Join(parent, ".purrmit-"+strings.ToLower(rand.Text())[:12])
	fail := func(err error, at string) error {
		_ = e.RemoveTree(tmp, parent)
		return fmt.Errorf("%w: %s: %w", refused(err), at, err)
	}
	if err := e.MkdirAll(tmp, 0o700); err != nil {
		return fail(err, tmp)
	}
	for _, f := range s.files {
		p := filepath.Join(tmp, filepath.FromSlash(f.Path))
		if err := e.MkdirAll(filepath.Dir(p), 0o700); err != nil {
			return fail(err, p)
		}
		if err := e.WriteFileAtomic(p, f.Data, 0o600); err != nil {
			return fail(err, p)
		}
	}
	if err := e.Rename(tmp, s.dir); err != nil {
		return fail(err, s.dir)
	}
	return nil
}

// ownFolder checks that dir, and every folder above it up to the home folder, is a folder of its
// own and not a link: an app's skill folder that links to a shared one would hand the
// skill to every app that reads it. A folder not there yet is fine (it is created). Outside the
// home folder every folder up to the root is checked.
func ownFolder(e *env.Env, dir string) error {
	home := filepath.Clean(e.Home)
	for p := filepath.Clean(dir); ; {
		if p == home {
			return nil
		}
		parent := filepath.Dir(p)
		if parent == p {
			return nil
		}
		info, err := e.Lstat(p)
		switch {
		case errors.Is(err, fs.ErrNotExist):
		case err != nil:
			return err
		case info.Mode()&(fs.ModeSymlink|fs.ModeIrregular) != 0:
			return fmt.Errorf("%w: %s", writer.ErrLink, p)
		case !info.IsDir():
			return fmt.Errorf("%w: not a folder: %s", writer.ErrUnsafe, p)
		}
		p = parent
	}
}

// filesDigest is the digest of a set of files by path and exact content.
func filesDigest(files []model.BundleFile) string {
	lines := make([]string, 0, len(files))
	for _, f := range files {
		sum := sha256.Sum256(f.Data)
		lines = append(lines, f.Path+"\x01"+hex.EncodeToString(sum[:]))
	}
	sort.Strings(lines)
	return digest(strings.Join(lines, "\x00"))
}

// Limits of reading back an installed skill folder for its undo.
const (
	maxSkillFiles = 5000
	maxSkillBytes = 50 << 20
)

// folderDigest reads a folder back the way filesDigest saw its files; "" when it holds a link or
// anything but folders and files, or more than the limits: then it is not the folder purrmit
// wrote.
func folderDigest(e *env.Env, dir string) string {
	var files []model.BundleFile
	var total int64
	var walk func(abs, rel string) bool
	walk = func(abs, rel string) bool {
		entries, err := e.ReadDir(abs)
		if err != nil {
			return false
		}
		for _, entry := range entries {
			p, r := filepath.Join(abs, entry.Name()), entry.Name()
			if rel != "" {
				r = rel + "/" + entry.Name()
			}
			info, err := e.Lstat(p)
			switch {
			case err != nil:
				return false
			case info.IsDir():
				if !walk(p, r) {
					return false
				}
			case info.Mode().IsRegular():
				total += info.Size()
				if len(files) >= maxSkillFiles || total > maxSkillBytes {
					return false
				}
				// Use the install's own size limit for undo so each installed file is read in full.
				data, err := e.ReadFileLimit(p, maxSkillBytes)
				if err != nil {
					return false
				}
				files = append(files, model.BundleFile{Path: r, Data: data})
			default:
				return false
			}
		}
		return true
	}
	if !walk(dir, "") {
		return ""
	}
	return filesDigest(files)
}

// undoAdd plans the undo of an install that added an entry or a folder: the entry is deleted
// (with the VS Code inputs it added), the folder moved into purrmit's store. Changed since (its
// digest differs) is ErrConflict unless the user confirms «Прибрати все одно?».
func undoAdd(e *env.Env, id string, row store.HistoryRow, u *undoFile, replace bool) (*Change, error) {
	if u.Role == clients.RoleSkill {
		switch _, err := e.Lstat(u.File); {
		case errors.Is(err, fs.ErrNotExist):
			return &Change{undo: id}, nil
		case err != nil:
			return nil, err
		}
		if err := ownFolder(e, filepath.Dir(u.File)); err != nil {
			return nil, err
		}
		seen := folderDigest(e, u.File)
		if !replace && seen != row.Digest {
			return nil, ErrConflict
		}
		if _, err := e.Lstat(u.Moved); !errors.Is(err, fs.ErrNotExist) {
			return nil, ErrUndone
		}
		// Bind undo to the folder as observed now. If it changes before the move,
		// leave it in place and ask again.
		verify := func(e *env.Env, at string) error {
			if err := ownFolder(e, filepath.Dir(u.File)); err != nil {
				return err
			}
			if folderDigest(e, at) != seen {
				return fmt.Errorf("%w: %s", writer.ErrChanged, u.File)
			}
			return nil
		}
		return &Change{move: &moveOp{from: u.File, to: u.Moved, verify: verify}, undo: id}, nil
	}
	format, _ := u.format()
	before, err := writer.Read(e, u.File)
	if err != nil {
		return nil, err
	}
	if before == nil {
		return &Change{undo: id}, nil
	}
	doc, err := formats.Parse(before, format)
	if err != nil {
		return nil, fmt.Errorf("%w: the file does not parse: %w", writer.ErrUnsafe, err)
	}
	entry := at(doc.Root, u.entry())
	if entry == nil {
		return &Change{undo: id}, nil
	}
	if !replace && maskedDigest(entry, u.Masked) != row.Digest {
		return nil, ErrConflict
	}
	edits := []writer.Edit{writer.Delete(u.entry())}
	if created, _ := u.Created.writer(); len(created) > 0 && onlyHolds(at(doc.Root, created), u.entry()[len(created):]) {
		edits = []writer.Edit{writer.Delete(created)}
	}
	if len(u.Inputs) > 0 {
		edits = append(edits, inputsOut(doc.Root, u)...)
	}
	plan, err := writer.Make(u.File, format, before, edits...)
	if err != nil {
		return nil, err
	}
	return &Change{plan: plan, undo: id}, nil
}

// inputsOut finds VS Code inputs added by an install by ID. It deletes only an input that is
// still exactly as the install wrote it and that nothing but the entry being deleted refers to
// (another server may have been given the same prompt since). The list goes too when the install
// created it and nothing else is left in it.
func inputsOut(root *formats.Node, u *undoFile) []writer.Edit {
	list := at(root, writer.Keys("inputs"))
	if list == nil || list.Kind != formats.Array {
		return nil
	}
	refs := inputRefs(root, at(root, u.entry()), list)
	var drop []int
	for i, it := range list.Items {
		id, ok := it.Get("id").Str()
		switch {
		case !ok || !slices.Contains(u.Inputs, id):
		case u.InputDigests == nil || u.InputDigests[id] != treeDigest(it):
			// Changed by the user since, or written by a version that kept no digest: kept.
		case refs["${input:"+id+"}"]:
		default:
			drop = append(drop, i)
		}
	}
	if len(drop) == 0 {
		return nil
	}
	if len(drop) == len(list.Items) && u.InputsNew {
		return []writer.Edit{writer.Delete(writer.Keys("inputs"))}
	}
	var out []writer.Edit
	for _, i := range drop {
		out = append(out, writer.Delete(writer.Path{writer.K("inputs"), writer.I(i)}))
	}
	return out
}

// inputRefs are the references to inputs ("${input:id}") in every string of the file but those
// of skip (the entry being deleted) and of the list of inputs itself.
func inputRefs(root, skip, list *formats.Node) map[string]bool {
	out := map[string]bool{}
	var walk func(n *formats.Node)
	walk = func(n *formats.Node) {
		if n == nil || n == skip || n == list {
			return
		}
		switch n.Kind {
		case formats.String:
			for rest := n.Text; ; {
				i := strings.Index(rest, "${input:")
				if i < 0 {
					break
				}
				j := strings.IndexByte(rest[i:], '}')
				if j < 0 {
					break
				}
				out[rest[i:i+j+1]] = true
				rest = rest[i+j+1:]
			}
		case formats.Object:
			for _, m := range n.Members {
				walk(m.Value)
			}
		case formats.Array:
			for _, it := range n.Items {
				walk(it)
			}
		}
	}
	walk(root)
	return out
}

// InstallRows are the rows of an install still done, newest first: what «Скасувати
// встановлення» undoes.
func InstallRows(e *env.Env, id string) ([]store.HistoryRow, error) {
	h, err := store.LoadHistory(e)
	if err != nil {
		return nil, err
	}
	var out []store.HistoryRow
	for _, row := range h.Rows {
		if row.Install == id && row.State == store.StateDone {
			out = append(out, row)
		}
	}
	slices.Reverse(out)
	return out, nil
}

// InstallFolder checks a folder for a server install using the rules for narrowing.
// It accepts an absolute path to an existing folder, with "~" standing for the home
// directory, and returns the folder as written in the entry. An invalid folder
// returns ErrNoFolder.
func InstallFolder(e *env.Env, folder string) (string, error) {
	path, _, err := narrowPath(e, folder)
	return path, err
}

// InstallFile is the file an install of a server into app writes, or the folder a skill goes
// into, for the words of a failure; "" when the app takes none.
func InstallFile(e *env.Env, app model.ClientID, skill bool) string {
	if skill {
		base, err := skillBase(e, app)
		if err != nil {
			return ""
		}
		return base
	}
	paths, spec := clients.ServerFiles(e, app, "user")
	if app == install.ClaudeCode {
		paths, spec = appPaths(e, app, "mcp", "user")
	}
	if len(paths) == 0 || spec.ServersKey == "" {
		return ""
	}
	for _, p := range paths {
		if _, err := e.Lstat(p); !errors.Is(err, fs.ErrNotExist) {
			return p
		}
	}
	return paths[0]
}
