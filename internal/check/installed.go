package check

import (
	"context"
	"errors"
	"slices"
	"strconv"
	"sync"
	"time"

	"github.com/gitua-dev/purrmit/internal/checks"
	"github.com/gitua-dev/purrmit/internal/clients"
	"github.com/gitua-dev/purrmit/internal/env"
	"github.com/gitua-dev/purrmit/internal/fetch"
	"github.com/gitua-dev/purrmit/internal/launch"
	"github.com/gitua-dev/purrmit/internal/model"
)

// Installed-package lookups query npm, PyPI and OSV for the same facts and findings as
// a link check (checks.RegistryFindings), without downloading the package. Only public
// package names and versions leave the computer. The requests use fetch.Background,
// which requires user consent.

// lookupWorkers is how many packages are asked about at once.
const lookupWorkers = 4

// Target is one installed record whose launch names a package: Key says which record it is
// (TargetKey), Launch is a copy of its launch, so the lookups never read the scan itself.
type Target struct {
	Key    string
	Launch model.Launch
}

// TargetKey names the record id of the app at index app of a scan.
func TargetKey(app int, id string) string { return strconv.Itoa(app) + "/" + id }

// Lookup is what the registry and the lists said of one record.
type Lookup struct {
	Findings []model.Finding
	// Missing is true when a fact was asked for and not obtained (no connection, a service that
	// did not answer or answered more than purrmit reads, a request limit).
	Missing bool
	// Registry is true when the registry answered for the release (its document, or that it has
	// no such package or took it down); Lists when the open lists answered in full. Only an
	// answered half replaces the findings of an earlier round (Apply): a round that failed never
	// takes a finding away.
	Registry, Lists bool
	// Release is the package and release asked about (ReleaseOf of the target's launch). Apply puts
	// the answer only on a record that starts that release: after a write (a replaced version, an
	// entry put back) the record of the same ID may start another one. Empty: any.
	Release string
}

// Lookups are the answers of one round of lookups.
type Lookups struct {
	// Of holds the answer of every target, by its Key.
	Of map[string]Lookup
	// Packages is how many packages were asked about; Missing how many of them lack a fact.
	Packages, Missing int
	// Unresolved is how many packages were not asked about because their launch does not say
	// which public release it starts (a range, a tag, another registry or index).
	Unresolved int
}

// packageKey names one of the packages a record starts: the record's own key for the first, so a
// record that is started from one package has that key alone.
func packageKey(key string, n int) string {
	if n == 0 {
		return key
	}
	return key + "\x00" + strconv.Itoa(n)
}

// Targets lists the npm and PyPI packages the records of a scan come to start (launch.Packages).
func Targets(apps []clients.AppResult) []Target {
	var out []Target
	for a := range apps {
		for i := range apps[a].Extensions {
			ext := &apps[a].Extensions[i]
			for n, l := range launch.Packages(ext) {
				l.Args = slices.Clone(l.Args)
				l.Env = slices.Clone(l.Env)
				out = append(out, Target{Key: packageKey(TargetKey(a, ext.ID), n), Launch: l})
			}
		}
	}
	return out
}

// pkgKey is one package and release asked about: the version as the launch pins it, "" for the
// newest (an unpinned launch starts the newest release).
type pkgKey struct {
	kind          fetch.Kind
	name, version string
}

// pkgOf is the package a launch starts; ok is false when its release is unresolved. key is the
// name of the question, the same for two spellings of one PyPI name.
func pkgOf(l *model.Launch) (k pkgKey, key string, ok bool) {
	id, _ := launch.PackageIdentity(l)
	if id.Release == launch.ReleaseUnresolved {
		return pkgKey{}, launch.PackageSource(id.Registry, id.Name, ""), false
	}
	k = pkgKey{kind: fetch.KindNPM, name: id.Name, version: id.Version}
	if id.Registry == launch.RegistryPyPI {
		k.kind = fetch.KindPyPI
	}
	return k, id.Source(), true
}

// ReleaseOf names the package and release a launch starts, as a lookup asks about it; false when
// the launch does not start one public release a lookup can ask about.
func ReleaseOf(l *model.Launch) (string, bool) {
	if l == nil {
		return "", false
	}
	_, name, ok := pkgOf(l)
	return name, ok
}

// Merge adds the answers of a later round about other targets (lookups after a write).
func (l *Lookups) Merge(n *Lookups) {
	if n == nil {
		return
	}
	if l.Of == nil {
		l.Of = map[string]Lookup{}
	}
	for k, v := range n.Of {
		l.Of[k] = v
	}
	l.Packages += n.Packages
	l.Missing += n.Missing
	l.Unresolved += n.Unresolved
}

// LookupInstalled asks about every target, each package and version once, a few at a time.
// lookups is the user's answer: with false the client refuses every request and nothing is
// asked. A cancelled ctx stops it; what was not asked has no answer.
func LookupInstalled(ctx context.Context, e *env.Env, targets []Target, lookups bool, version string) *Lookups {
	c := fetch.New(e, fetch.Options{Lookups: lookups, Version: version})
	keys := map[string][]string{}
	var order []pkgKey
	var names []string
	unresolved := map[string]bool{}
	for _, t := range targets {
		k, name, ok := pkgOf(&t.Launch)
		if !ok {
			unresolved[name] = true
			continue
		}
		if _, ok := keys[name]; !ok {
			order = append(order, k)
			names = append(names, name)
		}
		keys[name] = append(keys[name], t.Key)
	}
	answers := make([]Lookup, len(order))
	var wg sync.WaitGroup
	sem := make(chan struct{}, lookupWorkers)
	now := e.Now()
	for i, k := range order {
		wg.Add(1)
		go func() {
			defer wg.Done()
			select {
			case sem <- struct{}{}:
			case <-ctx.Done():
				answers[i] = Lookup{Missing: true}
				return
			}
			defer func() { <-sem }()
			answers[i] = lookupPackage(ctx, c, now, k)
		}()
	}
	wg.Wait()
	out := &Lookups{Of: map[string]Lookup{}, Packages: len(order), Unresolved: len(unresolved)}
	for i := range order {
		if answers[i].Missing {
			out.Missing++
		}
		a := answers[i]
		a.Release = names[i]
		for _, key := range keys[names[i]] {
			out.Of[key] = a
		}
	}
	return out
}

// lookupPackage asks the registry for the document of the package and the lists about its
// version. A package the registry no longer serves is asked about by name: one taken down for
// being malicious is still named so (samples 017, 018).
func lookupPackage(ctx context.Context, c *fetch.Client, now time.Time, k pkgKey) Lookup {
	if ctx.Err() != nil {
		return Lookup{Missing: true}
	}
	_, eco, _ := registryOf(k.kind)
	link := fetch.Link{Kind: k.kind, Name: k.name, Version: k.version}
	doc, err := packageDoc(ctx, c, fetch.Background, link)
	if err != nil {
		var gone *fetch.RemovedError
		if ctx.Err() != nil || (!errors.As(err, &gone) && !errors.Is(err, fetch.ErrNotFound)) {
			return Lookup{Missing: !lookupsOff(err)}
		}
		if gone == nil && k.version != "" {
			// The package may be there without this version: no list entry of another version
			// is presented as this one's.
			return Lookup{Registry: true}
		}
		res, err := c.OSVQuery(ctx, fetch.Background, eco, osvName(k.kind, k.name), "")
		if err != nil {
			return Lookup{Missing: !lookupsOff(err), Registry: true}
		}
		return Lookup{
			Findings: checks.RegistryFindings(checks.RegistryFacts{Malicious: res.Malicious, Now: now}),
			Missing:  res.Incomplete, Registry: true, Lists: !res.Incomplete,
		}
	}
	facts := checks.RegistryFacts{
		Deprecated: doc.deprecated, Yanked: doc.yanked, YankedReason: doc.yankedReason,
		Published: doc.published, Previous: doc.previous, PreviousPublished: doc.previousPublished, Now: now,
	}
	l := Lookup{Registry: true}
	res, err := c.OSVQuery(ctx, fetch.Background, eco, osvName(k.kind, doc.name), doc.version)
	if err != nil {
		l.Missing = !lookupsOff(err)
	} else {
		facts.Malicious = res.Malicious
		for _, v := range res.Vulnerable {
			facts.Vulnerable = append(facts.Vulnerable, checks.Advisory{ID: v.ID, Aliases: v.Aliases})
		}
		l.Missing, l.Lists = res.Incomplete, !res.Incomplete
	}
	l.Findings = checks.RegistryFindings(facts)
	return l
}

// Apply puts the answers on the records of the scan they were asked for. Each half of an answer
// (the registry's document, the open lists) replaces the findings of an earlier round only when
// its service answered; a half that did not answer keeps what an earlier round found and adds
// what this one found anyway. A failed refresh never takes a bad finding away. Judge
// the scan again afterwards (verdict.Session.Judge).
func Apply(apps []clients.AppResult, l *Lookups) {
	if l == nil {
		return
	}
	for a := range apps {
		for i := range apps[a].Extensions {
			ext := &apps[a].Extensions[i]
			// A record that starts several packages has an answer for each. What an earlier round
			// found goes only when all of them were answered: it does not say whose it was.
			var found []model.Finding
			lists, registry, any := true, true, false
			for n, start := range launch.Packages(ext) {
				got, ok := l.Of[packageKey(TargetKey(a, ext.ID), n)]
				if ok && got.Release != "" {
					rel, named := ReleaseOf(&start)
					ok = named && rel == got.Release
				}
				if !ok {
					lists, registry = false, false
					continue
				}
				any = true
				lists, registry = lists && got.Lists, registry && got.Registry
				found = append(found, got.Findings...)
			}
			if !any {
				continue
			}
			answered := func(id string) bool {
				if checks.FromLists(id) {
					return lists
				}
				return registry
			}
			ext.Findings = slices.DeleteFunc(ext.Findings, func(f model.Finding) bool {
				return checks.FromRegistry(f.ID) && answered(f.ID)
			})
			for _, f := range found {
				if !slices.ContainsFunc(ext.Findings, func(old model.Finding) bool { return old.ID == f.ID }) {
					ext.Findings = append(ext.Findings, f)
				}
			}
		}
	}
}
