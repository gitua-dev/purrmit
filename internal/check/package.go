package check

import (
	"context"
	"errors"
	"sort"
	"strings"
	"time"

	"github.com/gitua-dev/purrmit/internal/checks"
	"github.com/gitua-dev/purrmit/internal/env"
	"github.com/gitua-dev/purrmit/internal/fetch"
	"github.com/gitua-dev/purrmit/internal/inventory"
	"github.com/gitua-dev/purrmit/internal/launch"
	"github.com/gitua-dev/purrmit/internal/model"
	"github.com/gitua-dev/purrmit/internal/sanitize"
	"github.com/gitua-dev/purrmit/internal/verdict"
)

// A package link check reads the release metadata and archive, then adds open-list and
// registry findings. It checks the program an app would start with npx or uvx, even
// if the package shows no signs of being an MCP server. The report says when it does
// not look like a server. What the lists report matters more than that classification.

// serverSDKsNPM are the npm dependencies that make a package look like an MCP server: any
// package of the official scope, and the two common frameworks.
var serverSDKsNPM = map[string]bool{"fastmcp": true, "mcp-framework": true}

const officialNPMScope = "@modelcontextprotocol/"

// serverSDKsPyPI are the PyPI requirements that make a package look like an MCP server.
var serverSDKsPyPI = map[string]bool{"mcp": true, "fastmcp": true}

// pkgDoc is the registry document of one version, the same for npm and PyPI.
type pkgDoc struct {
	name, version, archive, description string
	published, created                  *time.Time
	previous                            string
	previousPublished                   *time.Time
	deprecated                          *string
	yanked                              bool
	yankedReason                        string
	owner, ci                           string
	serverSigns                         bool
	launch                              model.Launch
	// repository is the source repository the document names ("" when none).
	repository string
	deps       int
	bin        map[string]string
	mcpName    string
	wheel      bool
	pureWheel  bool
}

func registryOf(k fetch.Kind) (name, ecosystem, site string) {
	if k == fetch.KindPyPI {
		return "PyPI", fetch.EcosystemPyPI, "pypi.org"
	}
	return "npm", fetch.EcosystemNPM, "npmjs.com"
}

func runPackage(ctx context.Context, e *env.Env, c *fetch.Client, link fetch.Link, lookups bool, progress func(Step)) (*Report, error) {
	progress(StepDownload)
	doc, err := packageDoc(ctx, c, fetch.UserCheck, link)
	if err != nil {
		var gone *fetch.RemovedError
		if ctx.Err() == nil && (errors.As(err, &gone) || errors.Is(err, fetch.ErrNotFound)) {
			return packageGone(ctx, e, c, link, gone, lookups)
		}
		return nil, packageFail(ctx, link.Kind, err)
	}
	return packageReport(ctx, e, c, link, doc, nil, progress)
}

// packageReport checks the version of a package a registry document describes: its archive read
// like any bundle, the record of the program an app would start, the downloads, the lists and the
// registry findings. link names the registry and the package.
func packageReport(ctx context.Context, e *env.Env, c *fetch.Client, link fetch.Link, doc *pkgDoc, repo *model.Bundle, progress func(Step)) (*Report, error) {
	reg, eco, _ := registryOf(link.Kind)
	fail := func(err error) error { return packageFail(ctx, link.Kind, err) }
	progress(StepDownload)
	if doc.archive == "" {
		// A release with no file to download: nothing is served to check.
		return nil, &Failure{State: StateRemoved, Registry: reg}
	}
	bundle, _, err := c.PackageArchive(ctx, fetch.UserCheck, doc.archive)
	if err != nil {
		return nil, fail(err)
	}

	progress(StepRead)
	markEntries(bundle, packageEntries(bundle))
	start := doc.launch
	r := &Report{
		Address: packageAddress(link),
		Ext: model.Extension{
			ID: "check:" + strings.ToLower(reg) + ":" + doc.name + "@" + doc.version, Kind: model.KindLocalServer,
			Name: sanitize.Line(doc.name), Description: sanitize.Line(doc.description), Launch: &start, Bundle: bundle,
		},
		Package: &Package{
			Registry: reg, Name: sanitize.Line(doc.name), Version: sanitize.Line(doc.version),
			Published: doc.published, LooksLikeServer: doc.serverSigns,
			Previous: sanitize.Line(doc.previous), PreviousPublished: doc.previousPublished,
			PureWheel: doc.pureWheel, Dependencies: doc.deps,
		},
		Publisher: &Publisher{Owner: sanitize.Line(doc.owner), Created: doc.created, CI: sanitize.Line(doc.ci)},
		FilesRead: len(bundle.Files),
		Truncated: bundle.Truncated,
		Unread:    bundle.Unread,
		source:    launch.PackageSource(reg, doc.name, doc.version),
	}
	for name := range doc.bin {
		r.programs = append(r.programs, launch.ProgramSource(reg, doc.name, strings.TrimPrefix(doc.version, "v"), name))
	}
	sort.Strings(r.programs)
	switch {
	case link.Kind == fetch.KindNPM:
		r.Command, r.Program, r.NoCommand = npmCommand(doc)
	case doc.wheel:
		r.Command, r.NoCommand = pypiCommand(doc, bundle)
	default:
		r.NoCommand = NoCommandUnread
	}
	if link.Version == "" || link.Version == "latest" {
		// The link named no release: what was checked is the newest one, which is also what an
		// unpinned launch of the package starts. A pre-install check can match such a launch by name.
		r.newest = launch.PackageSource(reg, doc.name, "")
	}
	inventory.Examine(e, &r.Ext)

	progress(StepFacts)
	facts := checks.RegistryFacts{
		Deprecated: doc.deprecated, Yanked: doc.yanked, YankedReason: doc.yankedReason,
		Published: doc.published, Previous: doc.previous, PreviousPublished: doc.previousPublished, Now: e.Now(),
	}
	if link.Kind == fetch.KindNPM {
		n, err := c.NPMWeeklyDownloads(ctx, fetch.UserCheck, doc.name)
		switch {
		case err == nil:
			r.Publisher.Downloads = &n
		case ctx.Err() != nil:
			return nil, &Failure{State: StateCancelled, Err: ctx.Err()}
		case !lookupsOff(err):
			r.Missing = append(r.Missing, missing(FactDownloads, reg, err))
		}
	}
	res, err := c.OSVQuery(ctx, fetch.UserCheck, eco, osvName(link.Kind, doc.name), doc.version)
	switch {
	case err == nil:
		facts.Malicious = res.Malicious
		for _, v := range res.Vulnerable {
			facts.Vulnerable = append(facts.Vulnerable, checks.Advisory{ID: v.ID, Aliases: v.Aliases})
		}
		switch {
		case len(res.Malicious) > 0 || len(res.Vulnerable) > 0:
			r.Lists = ListsFound
		case res.Incomplete:
			r.Missing = append(r.Missing, Missing{Fact: FactLists, Why: WhyIncomplete, Service: "OSV"})
		default:
			r.Lists = ListsClean
		}
	case ctx.Err() != nil:
		return nil, &Failure{State: StateCancelled, Err: ctx.Err()}
	case lookupsOff(err):
		r.Lists = ListsOff
	default:
		r.Missing = append(r.Missing, missing(FactLists, "OSV", err))
	}
	r.readKeys(ctx, c, doc.mcpName, repo)
	if ctx.Err() != nil {
		return nil, &Failure{State: StateCancelled, Err: ctx.Err()}
	}
	r.Ext.Findings = append(r.Ext.Findings, checks.RegistryFindings(facts)...)
	r.Ext.Judgement = verdict.Check(&r.Ext)
	r.At = e.Now()
	return r, nil
}

// packageFail is the state of a package check that could not finish.
func packageFail(ctx context.Context, k fetch.Kind, err error) error {
	if ctx.Err() != nil {
		return &Failure{State: StateCancelled, Err: ctx.Err()}
	}
	reg, _, site := registryOf(k)
	f := failure(err)
	f.Registry = reg
	if f.Host == "" {
		f.Host = site
	}
	return f
}

// packageGone handles a package the registry does not serve: missing, unpublished, or replaced by
// npm's placeholder. With lookups on the lists are asked about the name (every version): a
// package taken down for being malicious is still worth naming as such to whoever was sent its
// link. Otherwise the check cannot finish.
func packageGone(ctx context.Context, e *env.Env, c *fetch.Client, link fetch.Link, gone *fetch.RemovedError, lookups bool) (*Report, error) {
	reg, eco, _ := registryOf(link.Kind)
	state := StateNotFound
	if gone != nil {
		state = StateRemoved
	}
	f := &Failure{State: state, Registry: reg, Placeholder: gone != nil && gone.Placeholder}
	if gone == nil && link.Version != "" {
		// The package may well be there without this version: no word about the package as a
		// whole, and no list entry of some other version presented as this one.
		f.Version = sanitize.Line(link.Version)
		return nil, f
	}
	if !lookups {
		f.ListsOff = state == StateRemoved
		return nil, f
	}
	res, err := c.OSVQuery(ctx, fetch.UserCheck, eco, osvName(link.Kind, link.Name), "")
	if ctx.Err() != nil {
		return nil, &Failure{State: StateCancelled, Err: ctx.Err()}
	}
	if err != nil || len(res.Malicious) == 0 {
		return nil, f
	}
	if gone == nil {
		gone = &fetch.RemovedError{Registry: reg}
	}
	name := sanitize.Line(link.Name)
	r := &Report{
		Address: packageAddress(link),
		Ext:     model.Extension{ID: "check:" + strings.ToLower(reg) + ":" + link.Name, Kind: model.KindLocalServer, Name: name},
		Package: &Package{Registry: reg, Name: name, Version: sanitize.Line(link.Version), Removed: gone},
		Lists:   ListsFound,
		source:  launch.PackageSource(reg, link.Name, link.Version),
	}
	inventory.Examine(e, &r.Ext)
	r.Ext.Findings = append(r.Ext.Findings, checks.RegistryFindings(checks.RegistryFacts{Malicious: res.Malicious, Now: e.Now()})...)
	r.Ext.Judgement = verdict.Check(&r.Ext)
	r.At = e.Now()
	return r, nil
}

func packageDoc(ctx context.Context, c *fetch.Client, purpose fetch.Purpose, link fetch.Link) (*pkgDoc, error) {
	if link.Kind == fetch.KindPyPI {
		p, err := c.PyPIPackage(ctx, purpose, link.Name, link.Version)
		if err != nil {
			return nil, err
		}
		archive := pypiArchive(p.Files)
		d := &pkgDoc{
			name: p.Name, version: p.Version, archive: archive.URL, description: p.Summary,
			wheel:     archive.Kind == "bdist_wheel",
			pureWheel: isPureWheel(archive),
			published: p.Uploaded, created: p.FirstUploaded, previous: p.PreviousVersion,
			previousPublished: p.PreviousUploaded, yanked: p.Yanked, yankedReason: p.YankedReason,
			owner:      p.Organization,
			launch:     model.Launch{Command: "uvx", Args: []string{p.Name + "==" + p.Version}},
			repository: p.RepositoryURL, deps: len(p.RequiresDist),
		}
		if d.owner == "" && len(p.Owners) > 0 {
			d.owner = p.Owners[0]
		}
		for _, req := range p.RequiresDist {
			d.serverSigns = d.serverSigns || serverSDKsPyPI[req]
		}
		return d, nil
	}
	p, err := c.NPMPackage(ctx, purpose, link.Name, link.Version)
	if err != nil {
		return nil, err
	}
	d := &pkgDoc{
		name: p.Name, version: p.Version, archive: p.TarballURL, description: p.Description,
		published: p.Published, created: p.Created, previous: p.PreviousVersion,
		previousPublished: p.PreviousPublished, deprecated: p.Deprecated, ci: p.TrustedPublisher,
		serverSigns: p.MCPName != "", bin: p.Bin, mcpName: p.MCPName,
		launch:     model.Launch{Command: "npx", Args: []string{"-y", p.Name + "@" + p.Version}},
		repository: p.RepositoryURL, deps: len(p.Dependencies),
	}
	// Who published: the scope owns a scoped name; else the account that published this version,
	// unless that was a CI (trusted publishing), then the first maintainer.
	switch {
	case strings.HasPrefix(p.Name, "@"):
		d.owner, _, _ = strings.Cut(p.Name, "/")
	case p.Publisher != "" && p.TrustedPublisher == "":
		d.owner = p.Publisher
	case len(p.Maintainers) > 0:
		d.owner = p.Maintainers[0]
	}
	for _, dep := range p.Dependencies {
		d.serverSigns = d.serverSigns || serverSDKsNPM[dep] || strings.HasPrefix(dep, officialNPMScope)
	}
	return d, nil
}

func isPureWheel(f fetch.PyPIFile) bool {
	return f.Kind == "bdist_wheel" && strings.HasSuffix(f.Filename, "-none-any.whl")
}

// pypiArchive prefers a wheel for any platform, else any wheel, else
// the source archive. A zero file when the release has no file.
func pypiArchive(files []fetch.PyPIFile) fetch.PyPIFile {
	var wheel, sdist fetch.PyPIFile
	for _, f := range files {
		switch {
		case isPureWheel(f):
			return f
		case f.Kind == "bdist_wheel" && wheel.URL == "":
			wheel = f
		case f.Kind == "sdist" && sdist.URL == "":
			sdist = f
		}
	}
	if wheel.URL != "" {
		return wheel
	}
	return sdist
}

// packageAddress is the page of the package as the user knows it.
func packageAddress(link fetch.Link) string {
	if link.Kind == fetch.KindPyPI {
		a := "pypi.org/project/" + link.Name
		if link.Version != "" {
			a += "/" + link.Version
		}
		return sanitize.Line(a)
	}
	a := "npmjs.com/package/" + link.Name
	if link.Version != "" {
		a += "/v/" + link.Version
	}
	return sanitize.Line(a)
}

// osvName is the name OSV lists a package under: PyPI names in their normalized form.
func osvName(k fetch.Kind, name string) string {
	reg, _, _ := registryOf(k)
	return launch.PackageKey(reg, name)
}
