package fetch

import (
	"errors"
	"net/http"
	"reflect"
	"testing"
)

// These tests cover the facts shown by a package check and how it handles packages a
// registry no longer serves.

func TestNPMPackagePublisherAndDependencies(t *testing.T) {
	c, _ := replayClient(t)
	got, err := c.NPMPackage(ctxBG, UserCheck, "@modelcontextprotocol/server-filesystem", "")
	if err != nil {
		t.Fatal(err)
	}
	if got.Description != "MCP server for filesystem access" {
		t.Errorf("description: %q", got.Description)
	}
	// Published by trusted publishing from GitHub Actions: the name is the CI's, not a person's.
	if got.Publisher != "GitHub Actions" || got.TrustedPublisher != "github" {
		t.Errorf("publisher: %q, trusted %q", got.Publisher, got.TrustedPublisher)
	}
	if len(got.Maintainers) != 6 || got.Maintainers[0] != "jspahrsummers" {
		t.Errorf("maintainers: %v", got.Maintainers)
	}
	want := []string{"@modelcontextprotocol/node", "@modelcontextprotocol/server", "diff", "minimatch", "zod"}
	if !reflect.DeepEqual(got.Dependencies, want) {
		t.Errorf("dependencies: %v", got.Dependencies)
	}
	if got.MCPName != "io.github.modelcontextprotocol/server-filesystem" {
		t.Errorf("mcpName: %q", got.MCPName)
	}

	old, err := c.NPMPackage(ctxBG, UserCheck, "@modelcontextprotocol/server-github", "")
	if err != nil {
		t.Fatal(err)
	}
	if old.Publisher != "jspahrsummers" || old.TrustedPublisher != "" || old.MCPName != "" {
		t.Errorf("server-github: publisher %q, trusted %q, mcpName %q", old.Publisher, old.TrustedPublisher, old.MCPName)
	}
	if !r6bHas(old.Dependencies, "@modelcontextprotocol/sdk") {
		t.Errorf("server-github dependencies: %v", old.Dependencies)
	}
}

func r6bHas(list []string, s string) bool {
	for _, v := range list {
		if v == s {
			return true
		}
	}
	return false
}

func TestNPMPackageRemoved(t *testing.T) {
	c, _ := replayClient(t)
	for _, tc := range []struct {
		name        string
		placeholder bool
		unpublished string
	}{
		{"postmark-mcp", false, "2025-09-25T03:31:54.381Z"},
		{"mcp-server-github", true, ""},
	} {
		for _, version := range []string{"", "1.0.16"} {
			_, err := c.NPMPackage(ctxBG, UserCheck, tc.name, version)
			var gone *RemovedError
			if !errors.As(err, &gone) || !errors.Is(err, ErrRemoved) {
				t.Errorf("%s@%q: %v, want a RemovedError", tc.name, version, err)
				continue
			}
			if errors.Is(err, ErrNotFound) || errors.Is(err, ErrRegistryDown) {
				t.Errorf("%s: removed must not read as not found or as a registry down: %v", tc.name, err)
			}
			if gone.Placeholder != tc.placeholder || gone.Registry != "npm" {
				t.Errorf("%s: %+v", tc.name, gone)
			}
			if tc.unpublished == "" {
				if gone.Unpublished != nil {
					t.Errorf("%s: unpublished %v", tc.name, gone.Unpublished)
				}
			} else {
				eqTime(t, tc.name+" unpublished", gone.Unpublished, tc.unpublished)
			}
		}
	}
}

// A package whose author published a "0.0.1-security" of their own is not npm's placeholder:
// only npm's own account publishes that.
func TestNPMPlaceholderNeedsNPMItself(t *testing.T) {
	doc := `{"name":"x","dist-tags":{"latest":"0.0.1-security"},"time":{"0.0.1-security":"2026-01-01T00:00:00Z"},` +
		`"versions":{"0.0.1-security":{"description":"security holding package","_npmUser":{"name":"mallory"},` +
		`"dist":{"tarball":"https://registry.npmjs.org/x/-/x-0.0.1-security.tgz"}}}}`
	two := `{"name":"x","dist-tags":{"latest":"0.0.1-security"},"time":{},` +
		`"versions":{"0.0.1-security":{"_npmUser":{"name":"npm"}},"1.0.0":{"_npmUser":{"name":"mallory"}}}}`
	for _, body := range []string{doc, two} {
		c := clientFor(t, roundTripFunc(func(r *http.Request) (*http.Response, error) { return reply(r, 200, body), nil }), Options{Lookups: true})
		if _, err := c.NPMPackage(ctxBG, UserCheck, "x", ""); errors.Is(err, ErrRemoved) {
			t.Errorf("%s: read as removed", body)
		}
	}
	// An unpublished document without the "unpublished" record is not readable, not removed.
	c := clientFor(t, roundTripFunc(func(r *http.Request) (*http.Response, error) {
		return reply(r, 200, `{"name":"x","time":{"created":"2026-01-01T00:00:00Z"}}`), nil
	}), Options{Lookups: true})
	if _, err := c.NPMPackage(ctxBG, UserCheck, "x", ""); !errors.Is(err, ErrRegistryDown) {
		t.Errorf("no versions, no unpublished: %v", err)
	}
}

func TestPyPIPackageOwnersAndRequirements(t *testing.T) {
	c, _ := replayClient(t)
	got, err := c.PyPIPackage(ctxBG, UserCheck, "mcp-server-fetch", "")
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"dsp", "jspahrsummers", "cliffhall", "olaservo"}; !reflect.DeepEqual(got.Owners, want) {
		t.Errorf("owners: %v", got.Owners)
	}
	if got.Organization != "" {
		t.Errorf("organization: %q", got.Organization)
	}
	if got.Summary == "" {
		t.Error("no summary")
	}
	if got.FirstUploaded == nil || got.Uploaded == nil || !got.FirstUploaded.Before(*got.Uploaded) {
		t.Errorf("first upload %v, this release %v", got.FirstUploaded, got.Uploaded)
	}
	want := []string{"beautifulsoup4", "httpx", "markdownify", "mcp", "protego", "pydantic", "readabilipy", "requests"}
	if !reflect.DeepEqual(got.RequiresDist, want) {
		t.Errorf("requires: %v", got.RequiresDist)
	}
}

func TestRequirementNames(t *testing.T) {
	got := requirementNames([]string{
		"httpx[socks]>=0.27", "mcp<3,>=2.3; python_version >= '3.10'", "Fast_MCP (>=2)", "  zope.interface",
		"", ";", "mcp>=1",
	})
	want := []string{"fast-mcp", "httpx", "mcp", "zope-interface"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %v", got)
	}
}
