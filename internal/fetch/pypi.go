package fetch

import (
	"context"
	"encoding/json"
	"net/url"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/gitua-dev/purrmit/internal/launch"
)

// pypiDocURL is the address of a project document, or of the document of one release when
// version is not empty.
func pypiDocURL(name, version string) string {
	if version != "" {
		return "https://pypi.org/pypi/" + url.PathEscape(name) + "/" + url.PathEscape(version) + "/json"
	}
	return "https://pypi.org/pypi/" + url.PathEscape(name) + "/json"
}

// PyPIFile is one downloadable file of a release.
type PyPIFile struct {
	// Kind is PyPI's packagetype: "sdist" (source archive) or "bdist_wheel" (wheel).
	Kind     string
	Filename string
	// URL is the address on files.pythonhosted.org.
	URL string
	// Size is the size in bytes; nil when the document does not say.
	Size     *int64
	Uploaded *time.Time
	Yanked   bool
}

// PyPIPackage is what a project document tells about one release: the latest, or the one asked
// for.
type PyPIPackage struct {
	Name string
	// Version is the release the facts belong to (info.version): the latest, or the version
	// asked for.
	Version string
	// Uploaded is when its first file was uploaded; nil when no file says.
	Uploaded *time.Time
	// Yanked is true when the release is yanked, YankedReason PyPI's reason ("" when none).
	Yanked       bool
	YankedReason string
	// PreviousVersion is the newest release uploaded before Version that is not yanked and, unless
	// Version is itself a pre-release, not a pre-release; "" when there is none. The document of
	// one release (a version was asked for) has no list of releases: it is always "" then.
	PreviousVersion  string
	PreviousUploaded *time.Time
	// Files are the files of Version: the source archive and the wheel addresses.
	Files []PyPIFile

	// FirstUploaded is when the first file of any release was uploaded: the age of the project.
	// nil in the document of one release, which lists no other releases.
	FirstUploaded *time.Time
	// Summary is the author's one-line description (info.summary).
	Summary string
	// RequiresDist are the names of the packages Version depends on (info.requires_dist without
	// the version ranges, extras and markers), lower case, sorted, once each.
	RequiresDist []string
	// Organization is the PyPI organization that owns the project; "" when none.
	Organization string
	// Owners are the accounts with the role Owner, then those with Maintainer, in document order.
	Owners []string
	// RepositoryURL is the GitHub repository the project names (info.project_urls, the keys of a
	// source repository first, then info.home_page); "" when it names none on GitHub.
	RepositoryURL string
}

type pypiFile struct {
	PackageType  string  `json:"packagetype"`
	Filename     string  `json:"filename"`
	URL          string  `json:"url"`
	Size         *int64  `json:"size"`
	Uploaded     string  `json:"upload_time_iso_8601"`
	Yanked       bool    `json:"yanked"`
	YankedReason *string `json:"yanked_reason"`
}

type pypiDoc struct {
	Info struct {
		Name         string            `json:"name"`
		Version      string            `json:"version"`
		Yanked       bool              `json:"yanked"`
		YankedReason *string           `json:"yanked_reason"`
		Summary      *string           `json:"summary"`
		RequiresDist []string          `json:"requires_dist"`
		ProjectURLs  map[string]string `json:"project_urls"`
		HomePage     *string           `json:"home_page"`
	} `json:"info"`
	Releases  map[string][]pypiFile `json:"releases"`
	URLs      []pypiFile            `json:"urls"`
	Ownership *struct {
		Organization *string `json:"organization"`
		Roles        []struct {
			Role string `json:"role"`
			User string `json:"user"`
		} `json:"roles"`
	} `json:"ownership"`
}

// PyPIPackage fetches the document of a PyPI project and reads one release of it: the latest
// when version is "", else the named release. For a named release the project document
// supplies release history when available. These are registry documents of the pasted thing,
// so they run under UserCheck even with lookups off. A missing requested project or release
// is a *NotFoundError.
func (c *Client) PyPIPackage(ctx context.Context, p Purpose, name, version string) (*PyPIPackage, error) {
	if len(name) > 100 || !rePyPIName.MatchString(name) || (version != "" && !reVersion.MatchString(version)) {
		return nil, ErrNotALink
	}
	if err := c.gate(p, classOwn); err != nil {
		return nil, err
	}
	data, err := c.readJSON(ctx, request{method: "GET", url: pypiDocURL(name, version), accept: "application/json"}, MaxJSONBytes)
	if err != nil {
		return nil, err
	}
	var doc pypiDoc
	if err := json.Unmarshal(data, &doc); err != nil || doc.Info.Version == "" {
		return nil, badBody("pypi.org")
	}
	out := &PyPIPackage{Name: doc.Info.Name, Version: doc.Info.Version, Yanked: doc.Info.Yanked}
	if out.Name == "" {
		out.Name = name
	}
	if doc.Info.YankedReason != nil {
		out.YankedReason = *doc.Info.YankedReason
	}
	files := doc.URLs
	if len(files) == 0 {
		files = doc.Releases[doc.Info.Version]
	}
	for _, f := range files {
		out.Files = append(out.Files, PyPIFile{
			Kind: f.PackageType, Filename: f.Filename, URL: f.URL, Size: f.Size,
			Uploaded: parseTime(f.Uploaded), Yanked: f.Yanked,
		})
	}
	out.Uploaded = earliestUpload(doc.Releases[doc.Info.Version])
	if out.Uploaded == nil {
		out.Uploaded = earliestUpload(files)
	}
	history := doc
	if version != "" {
		history = c.pypiHistory(ctx, name)
	}
	out.PreviousVersion, out.PreviousUploaded = pypiPrevious(history, out.Version, out.Uploaded)
	for _, files := range history.Releases {
		if t := earliestUpload(files); t != nil && (out.FirstUploaded == nil || t.Before(*out.FirstUploaded)) {
			out.FirstUploaded = t
		}
	}
	if doc.Info.Summary != nil {
		out.Summary = *doc.Info.Summary
	}
	out.RequiresDist = requirementNames(doc.Info.RequiresDist)
	out.RepositoryURL = pypiRepository(doc.Info.ProjectURLs, doc.Info.HomePage)
	if o := doc.Ownership; o != nil {
		if o.Organization != nil {
			out.Organization = *o.Organization
		}
		for _, role := range []string{"Owner", "Maintainer"} {
			for _, r := range o.Roles {
				if r.Role == role && r.User != "" {
					out.Owners = append(out.Owners, r.User)
				}
			}
		}
	}
	return out, nil
}

// pypiHistory is optional for a named release. The caller has already passed the registry gate.
func (c *Client) pypiHistory(ctx context.Context, name string) pypiDoc {
	var doc pypiDoc
	data, err := c.readJSON(ctx, request{method: "GET", url: pypiDocURL(name, ""), accept: "application/json"}, MaxJSONBytes)
	if err != nil || json.Unmarshal(data, &doc) != nil {
		return pypiDoc{}
	}
	return doc
}

// reRequirementName is the project name at the start of a requirement (PEP 508).
var reRequirementName = regexp.MustCompile(`^\s*([A-Za-z0-9][A-Za-z0-9._-]*)`)

// requirementNames reads the project names of requirements such as "httpx[socks]>=0.27" or
// "mcp<3,>=2.3; python_version >= '3.10'", normalized the PEP 503 way (lower case, runs of
// "-", "_" and "." as one "-").
func requirementNames(reqs []string) []string {
	set := map[string]bool{}
	for _, r := range reqs {
		m := reRequirementName.FindStringSubmatch(r)
		if m == nil {
			continue
		}
		set[NormalizePyPIName(m[1])] = true
	}
	if len(set) == 0 {
		return nil
	}
	out := make([]string, 0, len(set))
	for name := range set {
		out = append(out, name)
	}
	sort.Strings(out)
	return out
}

// NormalizePyPIName is the PEP 503 form of a project name (launch.NormalizePyPIName, the one
// definition: the memory of checks and the installed side must agree).
func NormalizePyPIName(name string) string { return launch.NormalizePyPIName(name) }

// earliestUpload is the time of the first file of a release.
func earliestUpload(files []pypiFile) *time.Time {
	var best *time.Time
	for _, f := range files {
		if t := parseTime(f.Uploaded); t != nil && (best == nil || t.Before(*best)) {
			best = t
		}
	}
	return best
}

func pypiPrevious(doc pypiDoc, version string, cur *time.Time) (string, *time.Time) {
	if cur == nil {
		return "", nil
	}
	curPre := isPyPIPreRelease(version)
	best, bestTime := "", (*time.Time)(nil)
	for v, files := range doc.Releases {
		if v == version || len(files) == 0 || allYanked(files) {
			continue
		}
		if isPyPIPreRelease(v) && !curPre {
			continue
		}
		t := earliestUpload(files)
		if t == nil || !t.Before(*cur) {
			continue
		}
		if bestTime == nil || t.After(*bestTime) || (t.Equal(*bestTime) && v > best) {
			best, bestTime = v, t
		}
	}
	return best, bestTime
}

func allYanked(files []pypiFile) bool {
	for _, f := range files {
		if !f.Yanked {
			return false
		}
	}
	return true
}

// rePyPIPre matches the pre-release and development markers of PEP 440 after a number.
var rePyPIPre = regexp.MustCompile(`(?i)\d[._-]?(a|b|c|rc|alpha|beta|pre|preview|dev)[._-]?\d*($|[.+])`)

func isPyPIPreRelease(v string) bool {
	return rePyPIPre.MatchString(v) || strings.Contains(strings.ToLower(v), ".dev")
}

// pypiSourceKeys are the project_urls labels of a source repository, lower case, in the order
// they are trusted.
var pypiSourceKeys = []string{"source", "source code", "repository", "code", "github", "homepage", "home"}

// pypiRepository picks the GitHub repository of a project: a labelled source repository first,
// then the home page; "" when none of them is on GitHub. Other labels (issues, docs) are not read:
// an issue tracker may well sit in another repository.
func pypiRepository(urls map[string]string, home *string) string {
	byKey := make(map[string]string, len(urls))
	for k, v := range urls {
		byKey[strings.ToLower(strings.TrimSpace(k))] = v
	}
	for _, k := range pypiSourceKeys {
		if v, ok := byKey[k]; ok {
			if _, ok := RepositoryLink(v); ok {
				return v
			}
		}
	}
	if home != nil {
		if _, ok := RepositoryLink(*home); ok {
			return *home
		}
	}
	return ""
}
