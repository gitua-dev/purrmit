package check

import (
	"context"
	"errors"
	"strings"

	"github.com/gitua-dev/purrmit/internal/env"
	"github.com/gitua-dev/purrmit/internal/fetch"
	"github.com/gitua-dev/purrmit/internal/model"
	"github.com/gitua-dev/purrmit/internal/sanitize"
)

// serverCheck checks a server found in a repository or a folder. What an app
// would start is the package the manifest publishes, so when the registry has it and names this
// repository as its source, the report is the check of that package, exactly as a link to it
// would give. Otherwise the report is the check of the files, and Server.Launch says why purrmit
// did not reach what an app would start.
func serverCheck(ctx context.Context, e *env.Env, c *fetch.Client, o *origin, bundle *model.Bundle, t thing, progress func(Step)) (*Report, error) {
	m := t.server
	full := o.full(t.dir)
	srv := &Server{Manifest: m.file, Registry: m.registry, Package: m.name}
	files := func(launch Launch, cause error) (*Report, error) {
		srv.Launch = launch
		sub := Narrow(bundle, t.dir)
		markEntries(sub, packageEntries(sub))
		r := o.report(e, full, model.Extension{
			Kind: model.KindLocalServer, Name: thingName(t, o.root(), full), Description: m.description,
			Bundle: sub,
		})
		r.Server = srv
		if launch == LaunchRegistryDown {
			// The lists are about the package, which could not be looked up.
			r.Lists = 0
			r.Missing = append(r.Missing, missing(FactLists, m.registry, cause))
		}
		return o.finish(ctx, e, c, r, progress)
	}
	switch {
	case o.local != "":
		return files(LaunchLocal, nil)
	case m.name == "":
		return files(LaunchNoPackage, nil)
	}

	kind := fetch.KindNPM
	if m.registry == "PyPI" {
		kind = fetch.KindPyPI
	}
	pkg := fetch.Link{Kind: kind, Name: m.name}
	progress(StepFacts)
	doc, err := packageDoc(ctx, c, fetch.UserCheck, pkg)
	if err != nil {
		var gone *fetch.RemovedError
		switch {
		case ctx.Err() != nil:
			return nil, &Failure{State: StateCancelled, Err: ctx.Err()}
		case errors.As(err, &gone), errors.Is(err, fetch.ErrNotFound), errors.Is(err, fetch.ErrNotALink):
			return files(LaunchUnpublished, nil)
		}
		return files(LaunchRegistryDown, err)
	}
	from, ok := fetch.RepositoryLink(doc.repository)
	switch {
	case !ok:
		return files(LaunchNoRepo, nil)
	case !strings.EqualFold(from.Owner, o.link.Owner) || !strings.EqualFold(from.Repo, o.link.Repo):
		srv.OtherRepo = sanitize.Line("github.com/" + from.Owner + "/" + from.Repo)
		return files(LaunchOtherRepo, nil)
	}

	r, err := packageReport(ctx, e, c, pkg, doc, Narrow(bundle, t.dir), progress)
	if err != nil {
		return nil, err
	}
	srv.Launch = LaunchPackage
	r.Server = srv
	r.Address = sanitize.Line(o.shown(full))
	return r, nil
}
