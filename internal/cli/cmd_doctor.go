package cli

import (
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/gitua-dev/purrmit/internal/actions"
	"github.com/gitua-dev/purrmit/internal/clients"
	"github.com/gitua-dev/purrmit/internal/env"
	"github.com/gitua-dev/purrmit/internal/i18n"
	"github.com/gitua-dev/purrmit/internal/present"
	"github.com/gitua-dev/purrmit/internal/sanitize"
)

// doctorVars are the variables that move an app's files; `doctor` says only whether each is set.
// Their values never appear in the output.
var doctorVars = []string{"CLAUDE_CONFIG_DIR", "CODEX_HOME", "GEMINI_CLI_HOME", "XDG_CONFIG_HOME"}

// runDoctor prints which paths were looked at for every known app and what was there, in a form
// that can be pasted into a bug report: no file content, no variable value, no user name.
func runDoctor(inv *invocation) int {
	loc := inv.loc
	e := inv.env
	apps := clients.Discover(e)
	red := newRedactor(e)

	inv.println(loc.T(i18n.DoctorTitle))
	header := i18n.DoctorSystem
	if e.IsWSL() {
		header = i18n.DoctorSystemWSL
	}
	inv.println(loc.T(header, i18n.Args{"version": Version, "os": e.OS, "arch": e.Arch()}))

	statusWidth := 0
	for _, m := range []*i18n.Msg{i18n.DoctorFound, i18n.DoctorMissing, i18n.DoctorUnreadable, i18n.DoctorBroken} {
		statusWidth = max(statusWidth, present.Width(loc.T(m)))
	}
	statusWidth += 3

	for i := range apps {
		app := &apps[i]
		inv.println()
		inv.println(sanitize.Line(app.Spec.Name))
		seen := map[string]bool{}
		// The projects an app lists besides the working folder: a real machine has dozens,
		// and their names are nobody's business in a bug report. Paths with nothing there
		// are counted, the rest is shown with the folder replaced by a number.
		projects := map[string]int{}
		emptyPaths := 0
		for _, l := range app.Looked {
			if seen[l.Path] {
				continue
			}
			seen[l.Path] = true
			if l.Project != "" {
				if projects[l.Project] == 0 {
					projects[l.Project] = len(projects) + 1
				}
				if l.Status == clients.LookMissing {
					emptyPaths++
					continue
				}
			}
			inv.println("  ", present.Pad(lookStatus(loc, l.Status), statusWidth), doctorPath(loc, red, app, l, projects[l.Project]))
		}
		for _, prog := range app.OnPath {
			// The program by name only: its folder may carry the user's name.
			inv.println("  ", present.Pad(lookStatus(loc, clients.LookFound), statusWidth), loc.T(i18n.DoctorOnPath, i18n.Args{"program": sanitize.Line(prog)}))
		}
		if emptyPaths > 0 {
			inv.println("  ", present.Pad(lookStatus(loc, clients.LookMissing), statusWidth),
				loc.T(i18n.DoctorOtherProjects, i18n.Args{"projects": len(projects), "paths": emptyPaths}))
		}
	}

	inv.println()
	var states []string
	for _, name := range doctorVars {
		msg := i18n.DoctorVarUnset
		if e.Getenv(name) != "" {
			msg = i18n.DoctorVarSet
		}
		states = append(states, loc.T(msg, i18n.Args{"name": name}))
	}
	inv.println(loc.T(i18n.DoctorVars, i18n.Args{"vars": strings.Join(states, " · ")}))
	// Copies the cleanup at every start could not delete so far (doctor itself deletes nothing).
	if n := actions.Leftovers(e); n > 0 {
		inv.println(loc.T(i18n.DoctorLeftovers, i18n.Args{"n": n}))
	}
	// What no history row names (its row lost): never deleted by purrmit on its own, so the
	// user learns where it lies.
	if left := actions.Unnamed(e); len(left) > 0 {
		inv.println(loc.T(i18n.DoctorUnnamed, i18n.Args{"n": len(left), "path": red.path(e.StateDir())}))
	}
	return ExitOK
}

func lookStatus(loc i18n.Loc, s clients.LookStatus) string {
	switch s {
	case clients.LookFound:
		return loc.T(i18n.DoctorFound)
	case clients.LookMissing:
		return loc.T(i18n.DoctorMissing)
	case clients.LookUnreadable:
		return loc.T(i18n.DoctorUnreadable)
	case clients.LookBroken:
		return loc.T(i18n.DoctorBroken)
	}
	return ""
}

// doctorPath is the redacted path of a looked-at file; a broken file also names its line. project
// is the number of the listed project the file is in (0: none), shown instead of its folder.
func doctorPath(loc i18n.Loc, red redactor, app *clients.AppResult, l clients.Looked, project int) string {
	shown := red.path(l.Path)
	if project > 0 {
		rest := strings.TrimPrefix(l.Path, l.Project)
		shown = "<project " + strconv.Itoa(project) + ">" + sanitize.Line(filepath.ToSlash(rest))
	}
	if l.Status != clients.LookBroken {
		return shown
	}
	if l.Line > 0 {
		return loc.T(i18n.DoctorBrokenAt, i18n.Args{"path": shown, "line": l.Line})
	}
	for _, p := range app.Problems {
		if p.File == l.Path && p.Line > 0 {
			return loc.T(i18n.DoctorBrokenAt, i18n.Args{"path": shown, "line": p.Line})
		}
	}
	return shown
}

// redactor turns a path into one that is safe to paste into a bug report.
type redactor struct {
	env *env.Env
	// longNames match anywhere in a path, ignoring case; shortNames (under three letters) only as
	// a whole folder name, so that a user called "al" does not turn every "al" into <user>.
	longNames, shortNames *regexp.Regexp
}

func newRedactor(e *env.Env) redactor {
	r := redactor{env: e}
	var long, short []string
	for _, name := range e.UserNames() {
		if utf8.RuneCountInString(name) >= 3 {
			long = append(long, regexp.QuoteMeta(name))
		} else {
			short = append(short, regexp.QuoteMeta(name))
		}
	}
	// Longest first, so that a name that contains another one is replaced as a whole.
	sort.Slice(long, func(i, j int) bool { return len(long[i]) > len(long[j]) })
	if len(long) > 0 {
		r.longNames = regexp.MustCompile(`(?i)` + strings.Join(long, "|"))
	}
	if len(short) > 0 {
		r.shortNames = regexp.MustCompile(`(?i)(^|[/\\])(?:` + strings.Join(short, "|") + `)([/\\]|$)`)
	}
	return r
}

// path shows a path under a relocation variable as $NAME/..., a path under the home folder from
// "~", a system path from its own root, and replaces the user's name everywhere else by <user>.
func (r redactor) path(p string) string {
	head, rest := r.split(p)
	// Clean first: a name split by hidden characters must be whole again before it is looked for.
	rest = sanitize.Line(rest)
	if r.longNames != nil {
		rest = r.longNames.ReplaceAllString(rest, "<user>")
	}
	if r.shortNames != nil {
		// A match consumes the separator after the name, so neighbours need another pass.
		for range 3 {
			rest = r.shortNames.ReplaceAllString(rest, "${1}<user>${2}")
		}
	}
	return head + rest
}

// split cuts a path into the head that is shown as it is ("$NAME" or "~", never searched for a
// user name: a name such as "home" would otherwise eat $GEMINI_CLI_HOME) and the rest.
func (r redactor) split(p string) (head, rest string) {
	for _, name := range doctorVars {
		value := r.env.Getenv(name)
		if value == "" {
			continue
		}
		value = filepath.Clean(value)
		if tail, ok := strings.CutPrefix(p, value); ok && (tail == "" || tail[0] == filepath.Separator) {
			return "$" + name, tail
		}
	}
	shown := r.env.ShowPath(r.trimSysRoot(p))
	if tail, ok := strings.CutPrefix(shown, "~"); ok && (tail == "" || tail[0] == '/') {
		return "~", tail
	}
	return "", shown
}

// trimSysRoot drops the sandbox prefix that tests (and `scripts/sandbox.sh`) put before system
// paths. On a real machine SysRoot is empty.
func (r redactor) trimSysRoot(p string) string {
	root := r.env.SysRoot
	if root == "" {
		return p
	}
	if rest, ok := strings.CutPrefix(p, root+string(filepath.Separator)); ok {
		return string(filepath.Separator) + rest
	}
	return p
}
