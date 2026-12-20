package fetch

import (
	"context"
	"encoding/json"
	"net/url"
	"time"
)

// githubRepoURL is the address of a repository's API document.
func githubRepoURL(owner, repo string) string {
	return "https://api.github.com/repos/" + url.PathEscape(owner) + "/" + url.PathEscape(repo)
}

// GitHubRepo is what the API tells about a repository.
type GitHubRepo struct {
	// FullName is "owner/repo" as GitHub spells it (the capitalisation of the real repository).
	FullName      string
	DefaultBranch string
	Archived      bool
	// Created and Pushed are nil when the document does not say (an empty repository has no
	// pushed_at).
	Created *time.Time
	Pushed  *time.Time
	// OwnerType is "User" or "Organization".
	OwnerType string
}

// GitHubRepository asks the GitHub API about a repository. It is the document of the pasted
// thing, so it runs under UserCheck even with lookups off. A missing or private repository is a
// *NotFoundError; past the unauthenticated request limit the error is a *RateLimitedError with
// the reset time.
func (c *Client) GitHubRepository(ctx context.Context, p Purpose, owner, repo string) (*GitHubRepo, error) {
	if !reGitHubOwner.MatchString(owner) || !reGitHubRepo.MatchString(repo) || repo == "." || repo == ".." {
		return nil, ErrNotALink
	}
	if err := c.gate(p, classOwn); err != nil {
		return nil, err
	}
	data, err := c.readJSON(ctx, request{method: "GET", url: githubRepoURL(owner, repo), accept: "application/vnd.github+json"}, MaxJSONBytes)
	if err != nil {
		return nil, err
	}
	var doc struct {
		FullName      string  `json:"full_name"`
		DefaultBranch string  `json:"default_branch"`
		Archived      *bool   `json:"archived"`
		CreatedAt     string  `json:"created_at"`
		PushedAt      *string `json:"pushed_at"`
		Owner         struct {
			Type string `json:"type"`
		} `json:"owner"`
	}
	if err := json.Unmarshal(data, &doc); err != nil || doc.DefaultBranch == "" || doc.Archived == nil {
		return nil, badBody("api.github.com")
	}
	out := &GitHubRepo{
		FullName: doc.FullName, DefaultBranch: doc.DefaultBranch, Archived: *doc.Archived,
		Created: parseTime(doc.CreatedAt), OwnerType: doc.Owner.Type,
	}
	if doc.PushedAt != nil {
		out.Pushed = parseTime(*doc.PushedAt)
	}
	return out, nil
}
