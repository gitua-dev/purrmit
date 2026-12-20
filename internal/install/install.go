// Package install decides what an install from a checked link writes, the same for every app,
// and where each app stands before it. It reads no file and
// writes none: internal/actions turns a Request into the plan of each app's file and carries it
// out, internal/writeui builds the Request from a check report and the user's answers.
package install

import (
	"path"
	"strings"

	"github.com/gitua-dev/purrmit/internal/clients"
	"github.com/gitua-dev/purrmit/internal/knowledge"
	"github.com/gitua-dev/purrmit/internal/launch"
	"github.com/gitua-dev/purrmit/internal/model"
)

// The apps purrmit installs into.
const (
	ClaudeCode    model.ClientID = "claude-code"
	ClaudeDesktop model.ClientID = "claude-desktop"
	VSCode        model.ClientID = "vscode"
	Codex         model.ClientID = "codex"
)

// Apps lists the apps purrmit installs into, in the order step 2 shows them.
var Apps = []model.ClientID{ClaudeCode, ClaudeDesktop, VSCode, Codex}

// Writes reports whether purrmit installs into app at all.
func Writes(app model.ClientID) bool {
	for _, a := range Apps {
		if a == app {
			return true
		}
	}
	return false
}

// TakesSkills reports whether purrmit installs skills into app: the apps with a skill folder of
// the user's own. Claude Desktop takes skills from the account, VS Code has no folder of
// its own purrmit writes.
func TakesSkills(app model.ClientID) bool { return app == ClaudeCode || app == Codex }

// Request is one install the user confirmed: the same thing for every app it goes to.
type Request struct {
	// ID ties the history rows of the install together («Скасувати встановлення»).
	ID     string
	Server *Server
	Skill  *Skill
}

// Server is a server to install from a package.
type Server struct {
	// Name is the name wanted (ServerName); an app whose file has it for another thing gets the
	// next free one (FreeName).
	Name string
	// Launch is the pinned command and its arguments, folder arguments included, without any
	// wrapper of an app (LaunchFor adds it).
	Launch model.Launch
	// Package is the release installed.
	Package launch.Identity
	// Vars are the variables to set; a Var with an empty Value is not written («Поставити
	// без ключа»). Secret ones are keys: VS Code never gets their value.
	Vars []Var
}

// Var is one variable of the server's environment.
type Var struct {
	Name   string
	Value  string
	Secret bool
}

// Skill is a skill folder to install.
type Skill struct {
	// Name is the folder's name in the app's skill folder.
	Name string
	// Files are every file to write, text and binary, with paths relative to the folder
	// (forward slashes, already checked by the archive reader).
	Files []model.BundleFile
	// Text are the text files alone, as the check read them: an installed folder with the same
	// text files is the same skill (SkillStatus).
	Text []model.BundleFile
}

// maxName bounds a server's name.
const maxName = 40

// ServerName is the name a server is installed under: the reference entry's ID when the
// package is in the reference, else the package's name without its npm scope, lower-cased, with
// every character outside [a-z0-9_-] turned into "-".
func ServerName(pkg string, ref *knowledge.Entry) string {
	if ref != nil && ref.ID != "" {
		return cleanName(ref.ID)
	}
	if i := strings.LastIndex(pkg, "/"); i >= 0 {
		pkg = pkg[i+1:]
	}
	return cleanName(pkg)
}

// SkillName is the folder name a skill is installed under: the name of the folder it was checked
// in, cleaned like a server's name; "skill" when nothing is left.
func SkillName(dir string) string {
	base := path.Base(strings.ReplaceAll(dir, `\`, "/"))
	if base == "." || base == "/" {
		base = ""
	}
	return cleanName(base)
}

func cleanName(s string) string {
	var b strings.Builder
	dash := false
	for _, r := range strings.ToLower(s) {
		ok := r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || r == '_' || r == '-'
		switch {
		case ok:
			b.WriteRune(r)
			dash = r == '-'
		case !dash && b.Len() > 0:
			b.WriteByte('-')
			dash = true
		}
	}
	out := strings.Trim(b.String(), "-")
	if len(out) > maxName {
		out = strings.TrimRight(out[:maxName], "-")
	}
	if out == "" {
		return "server"
	}
	return out
}

// FreeName is want, or want-2, want-3, ... the first that taken does not hold.
func FreeName(want string, taken func(string) bool) string {
	if !taken(want) {
		return want
	}
	for n := 2; ; n++ {
		name := want + "-" + itoa(n)
		if !taken(name) {
			return name
		}
	}
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var d []byte
	for ; n > 0; n /= 10 {
		d = append([]byte{byte('0' + n%10)}, d...)
	}
	return string(d)
}

// FolderArgs are the arguments that give a server of the reference the chosen folder:
// the folder itself for a server whose positional arguments are folders, else the first folder
// flag and the folder. Nil when the reference names no folder argument.
func FolderArgs(ref *knowledge.Entry, folder string) []string {
	switch {
	case ref == nil || folder == "":
		return nil
	case ref.FolderArgs == "rest":
		return []string{folder}
	case len(ref.FolderFlags) > 0:
		return []string{ref.FolderFlags[0], folder}
	}
	return nil
}

// FolderChoice says how step 1 asks about folders for a server of the reference.
type FolderChoice uint8

const (
	// FolderNone: the reference names no folder argument; the choices are «Поставити» / «Не
	// ставити».
	FolderNone FolderChoice = iota
	// FolderOneOrHome: one folder, or the whole home folder.
	FolderOneOrHome
	// FolderRequired: the server takes its folder through a flag; one must be chosen.
	FolderRequired
)

// Folders says how step 1 asks about folders.
func Folders(ref *knowledge.Entry) FolderChoice {
	switch {
	case ref == nil || ref.Access[model.LineFiles.Code()].Level != knowledge.LevelFolders:
		return FolderNone
	case ref.FolderArgs == "rest":
		return FolderOneOrHome
	case len(ref.FolderFlags) > 0:
		return FolderRequired
	}
	return FolderNone
}

// LaunchFor is the launch as app's entry writes it on goos: Claude Code on native Windows starts
// npx through `cmd /c` (its own documentation asks for it); every other launch as it is.
// launch.Parse reads the wrapper through, so the scan knows what it starts. ok is false
// when the launch needs the wrapper and an argument holds a character cmd.exe would read itself:
// then nothing is written for that app.
func LaunchFor(app model.ClientID, goos string, l model.Launch) (out model.Launch, ok bool) {
	out = model.Launch{Command: l.Command, Args: append([]string(nil), l.Args...)}
	if !Wrapped(app, goos, l) {
		return out, true
	}
	for _, a := range l.Args {
		if !launch.CmdVerbatim(a) {
			return model.Launch{}, false
		}
	}
	return model.Launch{Command: "cmd", Args: append([]string{"/c", l.Command}, l.Args...)}, true
}

// Wrapped reports whether app's entry starts the launch through `cmd /c` on goos.
func Wrapped(app model.ClientID, goos string, l model.Launch) bool {
	return app == ClaudeCode && goos == "windows" && l.Command == "npx"
}

// State is where an app stands before an install (step 2).
type State uint8

const (
	// CanTake: the app does not have the thing; it can be ticked.
	CanTake State = iota + 1
	// Same: the app has the same release (or the same files) at the user's level: not tickable.
	Same
	// Replace: the app has another release, or an unpinned launch, of the package at the user's
	// level: ticking it replaces the package argument (Status.Record is that record).
	Replace
	// Occupied: a skill folder of the name holds other files: not tickable.
	Occupied
	// NoSkills: the app takes no skills from purrmit.
	NoSkills
	// ReadOnly: an app purrmit does not write in this version.
	ReadOnly
	// OtherSource: the app has the package in an entry whose environment or arguments steer
	// where the package comes from or how it starts: purrmit does not replace it.
	OtherSource
)

// Status is an app's state for a request.
type Status struct {
	App   model.ClientID
	State State
	// Record is the installed record the state is about (Same, Replace, Occupied, OtherSource);
	// nil else.
	Record *model.Extension
	// Was is the release the replaced record starts ("" for an unpinned launch).
	Was string
	// Off is set when Record is turned off in the app itself (Same: «уже стоїть, вимкнений»).
	Off bool
}

// active reports a record an install compares with: one the app has at the user's level. A
// record purrmit took out lives in purrmit's store, not in the app, and is left out.
func active(ext *model.Extension) bool {
	return ext.Scope == model.ScopeUser && ext.Parent == "" && ext.State != model.StateDisabledByPurrmit
}

// SameProgram compares two launches of the same package against the
// command selected from the checked release. npmCommand names an explicit
// bin only when it is the sole bin, which npx also runs implicitly.
func SameProgram(got, checked launch.Identity) bool {
	if got.NamedProgram == checked.NamedProgram {
		return true
	}
	if checked.Registry == launch.RegistryNpm {
		if checked.NamedProgram != "" {
			return got.NamedProgram == ""
		}
		return got.NamedProgram == path.Base(checked.Name)
	}
	return checked.NamedProgram == "" && got.NamedProgram == launch.NormalizePyPIName(checked.Name)
}

// ServerStatus is where app stands for a server of the package id. A record of the same package
// on another registry is another package. Among several records of the package the most
// telling wins: the same release, then one purrmit must not replace, then one to replace.
func ServerStatus(app *clients.AppResult, id launch.Identity) Status {
	st := Status{App: app.Spec.ID, State: CanTake}
	if !Writes(app.Spec.ID) {
		st.State = ReadOnly
		return st
	}
	key := launch.PackageKey(id.Registry, id.Name)
	for i := range app.Extensions {
		ext := &app.Extensions[i]
		if !active(ext) || ext.Kind != model.KindLocalServer || ext.Launch == nil {
			continue
		}
		got, ok := launch.PackageIdentity(ext.Launch)
		if !ok || got.Registry != id.Registry || launch.PackageKey(got.Registry, got.Name) != key {
			continue
		}
		steered := launch.Steered(ext.Launch)
		switch {
		case !steered && got.Release == launch.ReleaseExact && got.Version == id.Version && SameProgram(got, id):
			return Status{App: st.App, State: Same, Record: ext, Off: ext.State == model.StateDisabled}
		case steered:
			if st.State != OtherSource {
				st = Status{App: st.App, State: OtherSource, Record: ext}
			}
		case st.State == CanTake:
			st = Status{App: st.App, State: Replace, Record: ext}
			if got.Release == launch.ReleaseExact {
				st.Was = got.Version
			}
		}
	}
	return st
}

// SkillStatus is where app stands for a skill installed as name: a user skill of that folder
// name with the same text files is the same skill; with other files the folder is occupied.
func SkillStatus(app *clients.AppResult, s *Skill) Status {
	st := Status{App: app.Spec.ID, State: CanTake}
	switch {
	case !Writes(app.Spec.ID):
		st.State = ReadOnly
		return st
	case !TakesSkills(app.Spec.ID):
		st.State = NoSkills
		return st
	}
	for i := range app.Extensions {
		ext := &app.Extensions[i]
		if ext.Kind != model.KindSkill || !active(ext) || len(ext.AlsoIn) > 0 {
			continue
		}
		if !strings.EqualFold(path.Base(strings.ReplaceAll(ext.File, `\`, "/")), s.Name) {
			continue
		}
		if ext.Bundle != nil && sameText(ext.Bundle.Files, s.Text) {
			return Status{App: st.App, State: Same, Record: ext, Off: ext.State == model.StateDisabled}
		}
		return Status{App: st.App, State: Occupied, Record: ext}
	}
	return st
}

// sameText compares two sets of text files by path and content, a BOM and CRLF ignored, as the
// content digest of a folder does.
func sameText(a, b []model.BundleFile) bool {
	if len(a) != len(b) {
		return false
	}
	byPath := make(map[string][]byte, len(a))
	for _, f := range a {
		byPath[f.Path] = normalizeText(f.Data)
	}
	for _, f := range b {
		got, ok := byPath[f.Path]
		if !ok || string(got) != string(normalizeText(f.Data)) {
			return false
		}
	}
	return true
}

func normalizeText(data []byte) []byte {
	s := strings.TrimPrefix(string(data), "\xef\xbb\xbf")
	return []byte(strings.ReplaceAll(s, "\r\n", "\n"))
}
