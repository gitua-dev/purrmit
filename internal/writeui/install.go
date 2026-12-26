package writeui

import (
	"crypto/rand"
	"errors"
	"path/filepath"
	"slices"
	"strings"
	"unicode"

	"github.com/gitua-dev/purrmit/internal/actions"
	"github.com/gitua-dev/purrmit/internal/check"
	"github.com/gitua-dev/purrmit/internal/checks"
	"github.com/gitua-dev/purrmit/internal/clients"
	"github.com/gitua-dev/purrmit/internal/env"
	"github.com/gitua-dev/purrmit/internal/install"
	"github.com/gitua-dev/purrmit/internal/knowledge"
	"github.com/gitua-dev/purrmit/internal/launch"
	"github.com/gitua-dev/purrmit/internal/model"
	"github.com/gitua-dev/purrmit/internal/present"
	"github.com/gitua-dev/purrmit/internal/store"
	"github.com/gitua-dev/purrmit/internal/tui"
	"github.com/gitua-dev/purrmit/internal/verdict"
)

// Installing from a checked link: the report of the check becomes an
// install.Request, the same for every app; internal/actions plans each app's file. What is
// installed is exactly what was checked: the pinned command of the report and the files
// of its bundle, nothing downloaded again.

func newInstaller(e *env.Env) *tui.Installer {
	return &tui.Installer{
		Offer: func(r *check.Report) tui.InstallOffer { return installOffer(r) },
		Folder: func(typed string) (string, error) {
			folder, err := actions.InstallFolder(e, typed)
			if err != nil {
				return "", &tui.WriteError{Fail: tui.FailNoFolder, Path: typed, Err: err}
			}
			return folder, nil
		},
		Targets: func(r *check.Report, c tui.InstallChoice, apps []clients.AppResult) []tui.InstallTarget {
			return installTargets(e, r, c, apps)
		},
		Prepare: func(r *check.Report, c tui.InstallChoice, ticked []tui.InstallTarget) (*tui.Install, error) {
			return prepareInstall(e, r, c, ticked)
		},
		Rows: func(id string) ([]store.HistoryRow, error) {
			rows, err := actions.InstallRows(e, id)
			if err != nil {
				return nil, &tui.WriteError{Fail: tui.FailHistory, Err: err}
			}
			return rows, nil
		},
	}
}

// errNotInstallable: the report offers no install (the interface never asks then).
var errNotInstallable = errors.New("writeui: the report offers no install")

func installOffer(r *check.Report) tui.InstallOffer {
	o := tui.InstallOffer{Not: r.Installable()}
	if o.Not != 0 {
		return o
	}
	if r.Ext.Kind == model.KindSkill {
		o.Name = install.SkillName(r.Ext.Name)
		o.Unread = present.UnreadInstalled(r.Ext.Bundle)
		return o
	}
	id, ok := launch.PackageIdentity(r.Command)
	if !ok {
		o.Not = check.NotLaunch
		return o
	}
	ref := knowledge.LookupPackage(launch.Info{Registry: id.Registry, Package: id.Name})
	o.Name = install.ServerName(id.Name, ref)
	o.Folders = folderAsk(install.Folders(ref))
	for _, k := range installKeys(r) {
		if k.Secret || k.Required {
			o.Keys = append(o.Keys, k)
		}
	}
	o.Previous = previousLink(r)
	return o
}

// installKeys are the variables of the check an install may set: not one that steers where the
// package comes from or how it starts, which the check still lists as a fact.
func installKeys(r *check.Report) []check.Key {
	var out []check.Key
	for _, k := range r.Keys {
		if !launch.SteeringVar(k.Name) {
			out = append(out, k)
		}
	}
	return out
}

func folderAsk(c install.FolderChoice) tui.FolderAsk {
	switch c {
	case install.FolderOneOrHome:
		return tui.FolderAskOneOrHome
	case install.FolderRequired:
		return tui.FolderAskRequired
	}
	return tui.FolderAskNone
}

// previousLink is the link of the release before a fresh one, when the check found the
// release fresh and the registry named the one before it.
func previousLink(r *check.Report) string {
	if r.Package == nil {
		return ""
	}
	for _, f := range r.Ext.Findings {
		if f.ID != checks.FreshRelease {
			continue
		}
		prev := f.Params[checks.ParamPrevious]
		if prev == "" {
			return ""
		}
		if strings.EqualFold(r.Package.Registry, launch.RegistryPyPI) {
			return "https://pypi.org/project/" + r.Package.Name + "/" + prev + "/"
		}
		return "https://www.npmjs.com/package/" + r.Package.Name + "/v/" + prev
	}
	return ""
}

// request is the install of what r checked with the user's answers c. A new install gets a new
// ID; a retry keeps the ID it is given.
func request(e *env.Env, r *check.Report, c tui.InstallChoice) (*install.Request, error) {
	if r.Installable() != 0 {
		return nil, errNotInstallable
	}
	id := c.ID
	if id == "" {
		id = "inst-" + strings.ToLower(rand.Text())[:16]
	}
	if r.Ext.Kind == model.KindSkill {
		b := r.Ext.Bundle
		// A copy writes the bytes as they are, not the text decoded for the checks.
		files := make([]model.BundleFile, 0, len(b.Files)+len(b.Binary))
		for _, f := range b.Files {
			files = append(files, model.BundleFile{Path: f.Path, Data: f.Bytes()})
		}
		files = append(files, b.Binary...)
		return &install.Request{ID: id, Skill: &install.Skill{
			Name: install.SkillName(r.Ext.Name), Files: files, Text: slices.Clone(b.Files),
		}}, nil
	}
	pkg, ok := launch.PackageIdentity(r.Command)
	if !ok {
		return nil, errNotInstallable
	}
	if pkg.NamedProgram == "" {
		pkg.NamedProgram = r.Program
	}
	ref := knowledge.LookupPackage(launch.Info{Registry: pkg.Registry, Package: pkg.Name})
	folder := c.Folder
	if c.Home {
		folder = e.Home
	}
	l := model.Launch{Command: r.Command.Command, Args: append(slices.Clone(r.Command.Args), install.FolderArgs(ref, folder)...)}
	var vars []install.Var
	for _, k := range installKeys(r) {
		vars = append(vars, install.Var{Name: k.Name, Value: c.Values[k.Name], Secret: k.Secret})
	}
	return &install.Request{ID: id, Server: &install.Server{
		Name: install.ServerName(pkg.Name, ref), Launch: l, Package: pkg, Vars: vars,
	}}, nil
}

// cleanValues trims what surrounds each typed value (a pasted key often ends in a line break)
// and refuses a value with a control character or a line break inside it.
func cleanValues(in map[string]string) (map[string]string, bool) {
	out := make(map[string]string, len(in))
	for name, v := range in {
		v = strings.TrimFunc(v, unicode.IsSpace)
		for _, r := range v {
			if unicode.IsControl(r) || r == '\u2028' || r == '\u2029' {
				return nil, false
			}
		}
		out[name] = v
	}
	return out, true
}

// installTargets is step 2: every app on this computer, the apps purrmit installs into first.
// An app that can take the thing is planned once without any value typed, to name what it gets
// and to find a file that cannot take it before the user ticks it.
func installTargets(e *env.Env, r *check.Report, c tui.InstallChoice, apps []clients.AppResult) []tui.InstallTarget {
	req, err := request(e, r, tui.InstallChoice{ID: "step-2", Folder: c.Folder, Home: c.Home})
	if err != nil {
		return nil
	}
	var order []*clients.AppResult
	for _, id := range install.Apps {
		for i := range apps {
			if apps[i].Spec.ID == id && apps[i].Present {
				order = append(order, &apps[i])
			}
		}
	}
	for i := range apps {
		if apps[i].Present && !install.Writes(apps[i].Spec.ID) {
			order = append(order, &apps[i])
		}
	}
	out := make([]tui.InstallTarget, 0, len(order))
	for _, app := range order {
		var st install.Status
		if req.Skill != nil {
			st = install.SkillStatus(app, req.Skill)
		} else {
			st = install.ServerStatus(app, req.Server.Package)
		}
		t := tui.InstallTarget{App: st.App, State: installState(st.State), Was: st.Was, Record: st.Record, Off: st.Off}
		if t.State == tui.InstallCan || t.State == tui.InstallReplace {
			c, err := actions.PrepareInstall(e, req, st.App, replaced(t))
			switch {
			case errors.Is(err, actions.ErrExists):
				t.State = tui.InstallOccupied
			case errors.Is(err, actions.ErrOtherSource) && t.State == tui.InstallReplace:
				t.State = tui.InstallOtherSource
			case errors.Is(err, actions.ErrNoPackageArg):
				t.State = tui.InstallOddForm
			case err != nil:
				t.Fail = installError(e, err, st.App, req)
			default:
				t.Name = c.Installed().Name
			}
		}
		out = append(out, t)
	}
	return out
}

func replaced(t tui.InstallTarget) *model.Extension {
	if t.State == tui.InstallReplace {
		return t.Record
	}
	return nil
}

func installState(s install.State) tui.InstallState {
	switch s {
	case install.Same:
		return tui.InstallSame
	case install.Replace:
		return tui.InstallReplace
	case install.Occupied:
		return tui.InstallOccupied
	case install.NoSkills:
		return tui.InstallNoSkills
	case install.ReadOnly:
		return tui.InstallReadOnly
	case install.OtherSource:
		return tui.InstallOtherSource
	}
	return tui.InstallCan
}

// prepareInstall plans the install into every ticked app.
func prepareInstall(e *env.Env, r *check.Report, c tui.InstallChoice, ticked []tui.InstallTarget) (*tui.Install, error) {
	values, ok := cleanValues(c.Values)
	if !ok {
		return nil, &tui.WriteError{Fail: tui.FailKeyChars}
	}
	c.Values = values
	req, err := request(e, r, c)
	if err != nil {
		return nil, &tui.WriteError{Fail: tui.FailOther, Err: err}
	}
	out := &tui.Install{ID: req.ID}
	for _, t := range ticked {
		ch, err := actions.PrepareInstall(e, req, t.App, replaced(t))
		if err != nil {
			out.Apps = append(out.Apps, tui.InstallApp{App: t.App, Err: installError(e, err, t.App, req)})
			continue
		}
		in := ch.Installed()
		p := planOf(e, ch, t.App)
		if rec := replaced(t); rec != nil {
			p.Seen = map[string]map[string]string{rec.ID: verdict.Fingerprint(e, rec)}
		} else {
			p.Added = addedBy(in, req.Skill != nil)
		}
		out.Apps = append(out.Apps, tui.InstallApp{App: t.App, Name: in.Name, Plan: p})
	}
	return out, nil
}

// addedBy finds the record an install added in the scan after it: at the user's level, of the
// name and file the install wrote (a skill: of its folder).
func addedBy(in *actions.Installed, skill bool) func(apps []clients.AppResult) []string {
	file := filepath.Clean(in.File)
	return func(apps []clients.AppResult) []string {
		var ids []string
		for a := range apps {
			if apps[a].Spec.ID != in.App {
				continue
			}
			for i := range apps[a].Extensions {
				ext := &apps[a].Extensions[i]
				if ext.Scope != model.ScopeUser || ext.Parent != "" || filepath.Clean(ext.File) != file {
					continue
				}
				if skill && ext.Kind == model.KindSkill || !skill && ext.Kind == model.KindLocalServer && ext.Name == in.Name {
					ids = append(ids, ext.ID)
				}
			}
		}
		return ids
	}
}

// installError names what the user is told when an app cannot be planned.
func installError(e *env.Env, err error, app model.ClientID, req *install.Request) *tui.WriteError {
	switch {
	case errors.Is(err, actions.ErrExists):
		return &tui.WriteError{Fail: tui.FailExists, Err: err}
	case errors.Is(err, actions.ErrNoPackageArg):
		return &tui.WriteError{Fail: tui.FailUnsafe, Err: err}
	case errors.Is(err, actions.ErrCmdChars):
		return &tui.WriteError{Fail: tui.FailCmdChars, Err: err}
	case errors.Is(err, actions.ErrNotOffered):
		return &tui.WriteError{Fail: tui.FailOther, Err: err}
	}
	return writeError(e, err, actions.InstallFile(e, app, req.Skill != nil))
}
