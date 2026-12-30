// Package inventory assembles what purrmit knows about this computer: the apps, their
// extensions, and for each extension its access label. Screens and plain output both start here,
// so they cannot disagree.
package inventory

import (
	"io/fs"
	"runtime"
	"sync"

	"github.com/gitua-dev/purrmit/internal/access"
	"github.com/gitua-dev/purrmit/internal/actions"
	"github.com/gitua-dev/purrmit/internal/checks"
	"github.com/gitua-dev/purrmit/internal/clients"
	"github.com/gitua-dev/purrmit/internal/env"
	"github.com/gitua-dev/purrmit/internal/model"
	"github.com/gitua-dev/purrmit/internal/store"
)

// Inventory is the result of one scan.
type Inventory struct {
	// Apps holds every known app in display order, present or not.
	Apps []clients.AppResult
}

// Load scans the environment. It reads settings files and nothing else.
func Load(e *env.Env) Inventory { return LoadProgress(e, nil) }

// LoadProgress is Load that reports each app as soon as it is done, in display order, so a
// scan screen can update line by line. progress may be nil.
func LoadProgress(e *env.Env, progress func(app clients.AppResult)) Inventory {
	return newWork(e).load(progress)
}

// load is one scan.
func (w *work) load(progress func(app clients.AppResult)) Inventory {
	e := w.env
	// Finding the files is quick and has to see all apps at once (what several of them load);
	// reading the bundles and running the checks is the slow part, reported app by app.
	apps := clients.Discover(e)
	// What purrmit took out of an app's file is still the user's: it stays in the list, turned
	// off, with the access it had.
	actions.AddTakenOut(e, apps)
	for i := range apps {
		app := &apps[i]
		w.pluginBundles(app.Extensions)
		w.run(app.Extensions)
		gatherPlugins(app)
		if progress != nil {
			progress(*app)
		}
	}
	return Inventory{Apps: apps}
}

// Find is the one record of an app that match reports, found and checked the way a scan does it; nil
// when the app has none. The parts of a plugin are not looked at.
func Find(e *env.Env, app model.ClientID, match func(ext *model.Extension) bool) *model.Extension {
	for _, cl := range clients.Registry {
		if cl.Spec.ID != app {
			continue
		}
		found := clients.DiscoverOne(e, cl).Extensions
		for i := range found {
			if match(&found[i]) {
				newWork(e).one(&found[i])
				return &found[i]
			}
		}
	}
	return nil
}

// gatherPlugins gives every plugin of an app the access of its parts (access.Plugin).
func gatherPlugins(app *clients.AppResult) {
	for i := range app.Extensions {
		plugin := &app.Extensions[i]
		if plugin.Kind != model.KindPlugin {
			continue
		}
		var parts []*model.Extension
		for j := range app.Extensions {
			if j != i && app.Extensions[j].Parent == plugin.ID {
				parts = append(parts, &app.Extensions[j])
			}
		}
		plugin.Access = access.Plugin(plugin.Access, parts)
	}
}

// Present returns the apps found on this computer.
func (inv Inventory) Present() []clients.AppResult {
	var out []clients.AppResult
	for _, a := range inv.Apps {
		if a.Present {
			out = append(out, a)
		}
	}
	return out
}

// ExtensionCount returns the number of extensions over all apps.
func (inv Inventory) ExtensionCount() int {
	n := 0
	for _, a := range inv.Apps {
		n += len(a.Extensions)
	}
	return n
}

// fileMode gives the checks the permission bits of a config file. Windows has no such bits, so
// the question is not asked there.
func fileMode(e *env.Env) func(path string) (fs.FileMode, bool) {
	if e.OS == "windows" {
		return nil
	}
	return func(path string) (fs.FileMode, bool) {
		info, err := e.Stat(path)
		if err != nil {
			return 0, false
		}
		return info.Mode(), true
	}
}

// work reads the bundles and runs the checks of one scan. The text rules are the slow part (a
// few megabytes of skill files take seconds), so the extensions of an app are looked at by
// several workers at once, and a folder that several apps load is read and checked once.
type work struct {
	env     *env.Env
	checks  checks.Context
	mu      sync.Mutex
	bundles map[string]*bundleOnce
	// last is what the scan before used (Memory; empty without one), now what this one uses.
	last, now kept
}

type bundleOnce struct {
	once   sync.Once
	bundle *model.Bundle
}

func newWork(e *env.Env) *work {
	return &work{
		env:     e,
		checks:  checks.Context{Home: e.Home, FileMode: fileMode(e), KnownProgram: knownPrograms(e)},
		bundles: map[string]*bundleOnce{},
		now:     newKept(),
	}
}

// bundle reads the files of a folder once per scan, whoever asks.
func (w *work) bundle(dir string) *model.Bundle {
	w.mu.Lock()
	b, ok := w.bundles[dir]
	if !ok {
		b = &bundleOnce{}
		w.bundles[dir] = b
	}
	w.mu.Unlock()
	b.once.Do(func() { b.bundle = w.settle(bundleKey{dir: dir}, ReadBundle(w.env, dir)) })
	return b.bundle
}

// run fills the bundle, the access label and the findings of every extension. Each worker owns
// the extensions it takes, so the order of the list and of each list of findings stays the same
// as in a run with one worker.
func (w *work) run(exts []model.Extension) {
	workers := min(runtime.GOMAXPROCS(0), len(exts))
	if workers <= 1 {
		for i := range exts {
			w.one(&exts[i])
		}
		return
	}
	next := make(chan int)
	var wg sync.WaitGroup
	for range workers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := range next {
				w.one(&exts[i])
			}
		}()
	}
	for i := range exts {
		next <- i
	}
	close(next)
	wg.Wait()
}

func (w *work) one(ext *model.Extension) {
	if ext.Kind == model.KindSkill && ext.Bundle == nil {
		ext.Bundle = w.bundle(ext.File)
	}
	ctx := w.checks
	ctx.Cache = w.foundIn(ext)
	examine(w.env, ext, ctx)
}

// Examine fills the access label and the findings of one record that already carries what
// discovery or a download gave it (its bundle included): the same steps a scan takes for each
// record, for the one record of a link check.
func Examine(e *env.Env, ext *model.Extension) {
	examine(e, ext, checks.Context{Home: e.Home, BeforeInstall: true})
}

func examine(e *env.Env, ext *model.Extension, ctx checks.Context) {
	ext.Access = access.Derive(ext, access.Context{Home: e.Home})
	ext.Starts = startsOf(ext)
	checks.MaskDerived(ext)
	// The author's own name and description are shown and exported: a key written into
	// them is hidden by the same rule as one a finding quotes. Identities use Name.
	ext.Title, ext.Description = checks.MaskText(ext.Title), checks.MaskText(ext.Description)
	ext.Findings = checks.Run(ext, ctx)
	checks.MarkSending(ext)
	// What a finding quotes is shown and exported as it is: the home folder in it is
	// shortened here, once, for the interface, the plain list and the JSON alike.
	for k := range ext.Findings {
		f := &ext.Findings[k]
		f.Evidence = e.ShowText(f.Evidence)
		for name, value := range f.Params {
			f.Params[name] = e.ShowText(value)
		}
	}
	checks.CountArgumentKeys(ext)
}

// startsOf is what Claude Code runs by itself from the texts of a skill or of a plugin's commands. A
// thing that is checked before it is installed belongs to no app yet, and counts; who knows better has
// filled it in.
func startsOf(ext *model.Extension) *model.Starts {
	if ext.Starts != nil || ext.Client != "" && ext.Client != clients.ClaudeCodeID {
		return ext.Starts
	}
	switch ext.Kind {
	case model.KindSkill:
		return clients.SkillStarts(ext.Bundle)
	case model.KindPlugin:
		return clients.CommandStarts(ext.Bundle, nil)
	}
	return nil
}

// knownPrograms reads the programs remembered checks listed; a memory that cannot be read lists none.
func knownPrograms(e *env.Env) func(string) bool {
	c, _ := store.LoadChecked(e)
	return c.KnownProgram()
}
