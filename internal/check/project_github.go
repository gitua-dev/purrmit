package check

import (
	"context"
	"errors"

	"github.com/gitua-dev/purrmit/internal/env"
	"github.com/gitua-dev/purrmit/internal/fetch"
	"github.com/gitua-dev/purrmit/internal/model"
)

// githubSource is a repository over the limits of an archive: its list of files, then the wanted
// ones, all of one commit.
type githubSource struct {
	client  *fetch.Client
	link    fetch.Link
	limits  fetch.FileLimits
	commit  string
	entries map[string]fetch.TreeEntry
}

func (s *githubSource) list(ctx context.Context) (paths, away []string, cut bool, err error) {
	tree, err := s.client.Tree(ctx, fetch.UserCheck, s.link.Owner, s.link.Repo, s.link.Ref)
	if err != nil {
		return nil, nil, false, err
	}
	s.commit, s.entries = tree.Commit, make(map[string]fetch.TreeEntry, len(tree.Entries))
	paths = make([]string, 0, len(tree.Entries))
	for _, e := range tree.Entries {
		s.entries[e.Path] = e
		paths = append(paths, e.Path)
		if e.Kind != fetch.EntryFile {
			away = append(away, e.Path)
		}
	}
	return paths, away, tree.Cut, nil
}

func (s *githubSource) take(ctx context.Context, paths []string, b *model.Bundle) error {
	var want []fetch.TreeEntry
	for _, p := range paths {
		if e, ok := s.entries[p]; ok {
			want = append(want, e)
		} else {
			b.Unread = append(b.Unread, model.UnreadEntry{Path: p, Reason: model.UnreadFailed, Files: 1})
		}
	}
	got, spent, err := s.client.Files(ctx, fetch.UserCheck, s.link.Owner, s.link.Repo, s.commit, want, s.limits)
	if err != nil {
		return err
	}
	s.limits = s.limits.Less(spent)
	b.Files = append(b.Files, got.Files...)
	b.Views = append(b.Views, got.Views...)
	b.Unread = append(b.Unread, got.Unread...)
	for at, to := range got.Links {
		b.Links[at] = to
	}
	return nil
}

// tooBigForThings reports a link to a whole repository that is over the limits of an archive. What
// it holds to install cannot be looked for; what it does to an app that opens it can.
func tooBigForThings(link, used fetch.Link, err error) bool {
	return errors.Is(err, fetch.ErrTooLarge) && link.Skill == "" && link.Via == fetch.ViaNone && used.Path == ""
}

// bigProject checks such a repository as a project.
func bigProject(ctx context.Context, e *env.Env, c *fetch.Client, link, used fetch.Link, progress func(Step)) (*Report, error) {
	progress(StepBig)
	src := &githubSource{client: c, link: used, limits: fetch.DefaultFileLimits()}
	read, err := readProject(ctx, src)
	if err != nil {
		f := failure(err)
		if f.Host == "" {
			f.Host = "github.com"
		}
		return nil, f
	}
	p, err := judgeProject(ctx, e, c, read, false, progress)
	if err != nil {
		return nil, err
	}
	p.Big = true
	o := &origin{link: link, used: used, info: fetch.ArchiveInfo{Commit: src.commit}, pin: src.commit, e: e}
	return o.projectReport(e, p), nil
}
