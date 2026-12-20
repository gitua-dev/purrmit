package fetch

import (
	"bytes"
	"context"
	"encoding/json"
	"strings"
)

// OSV ecosystem names as the service spells them.
const (
	EcosystemNPM  = "npm"
	EcosystemPyPI = "PyPI"
)

const osvQueryURL = "https://api.osv.dev/v1/query"

const (
	// maxOSVPages bounds how many pages of one query are read. OSV pages a query that has more
	// than 1000 records or runs past 20 seconds (https://google.github.io/osv.dev/post-v1-query/).
	maxOSVPages = 5
	// maxOSVToken bounds a page token that is believed.
	maxOSVToken = 4 << 10
)

// OSVVuln is one known vulnerability.
type OSVVuln struct {
	// ID is the identifier in the database that listed it (GHSA-..., PYSEC-...).
	ID string
	// Aliases are the same issue under other names (CVE-...).
	Aliases []string
}

// OSVResult is what the open lists know about a package (and version).
type OSVResult struct {
	// Malicious are the identifiers that start with "MAL-": the package is known malicious.
	Malicious []string
	// Vulnerable are all the other entries: known vulnerable, not malicious.
	Vulnerable []OSVVuln
	// Incomplete is true when the answer was still paged after maxOSVPages pages: what is listed
	// is not everything the database knows.
	Incomplete bool
}

// Clean is true when the lists know nothing bad about the query. An incomplete answer is never
// clean: the pages that were not read may hold the bad entry.
func (r OSVResult) Clean() bool {
	return !r.Incomplete && len(r.Malicious) == 0 && len(r.Vulnerable) == 0
}

// osvQuery is the request body. The field order is part of the contract with the replay test.
type osvQuery struct {
	Package struct {
		Name      string `json:"name"`
		Ecosystem string `json:"ecosystem"`
	} `json:"package"`
	Version   string `json:"version,omitempty"`
	PageToken string `json:"page_token,omitempty"`
}

// OSVQuery asks the OSV database about a package, for one version when version is not empty.
// ecosystem is EcosystemNPM or EcosystemPyPI. It is a list lookup: with lookups off it returns
// ErrLookupsOff for every purpose, without a request.
//
// An answer that OSV pages (a next_page_token in it) is asked for again with that token, at most
// maxOSVPages pages in all; if a token is still there after the last one the result is marked
// Incomplete and is not Clean.
func (c *Client) OSVQuery(ctx context.Context, p Purpose, ecosystem, name, version string) (*OSVResult, error) {
	if (ecosystem != EcosystemNPM && ecosystem != EcosystemPyPI) || name == "" || len(name) > 214 ||
		(version != "" && !reVersion.MatchString(version)) || strings.ContainsAny(name, "\x00\r\n") {
		return nil, ErrNotALink
	}
	if err := c.gate(p, classList); err != nil {
		return nil, err
	}
	var q osvQuery
	q.Package.Name, q.Package.Ecosystem, q.Version = name, ecosystem, version
	out := &OSVResult{}
	for page := 0; page < maxOSVPages; page++ {
		body, err := json.Marshal(q)
		if err != nil {
			return nil, ErrNotALink
		}
		data, err := c.readJSON(ctx, request{method: "POST", url: osvQueryURL, body: body, accept: "application/json"}, MaxJSONBytes)
		if err != nil {
			return nil, err
		}
		next, err := out.addPage(data)
		if err != nil {
			return nil, err
		}
		if next == "" {
			return out, nil
		}
		if next == q.PageToken || len(next) > maxOSVToken {
			return nil, badBody("api.osv.dev")
		}
		q.PageToken = next
	}
	out.Incomplete = true
	return out, nil
}

// addPage reads one page of an answer into the result and returns the token of the next page,
// "" when this was the last. The top level must be a JSON object ("{}" is the answer for
// "nothing known"): "null", an array or a string is not an answer.
func (r *OSVResult) addPage(data []byte) (string, error) {
	if t := bytes.TrimSpace(data); len(t) == 0 || t[0] != '{' {
		return "", badBody("api.osv.dev")
	}
	var resp struct {
		Vulns []struct {
			ID        string   `json:"id"`
			Aliases   []string `json:"aliases"`
			Withdrawn string   `json:"withdrawn"`
		} `json:"vulns"`
		NextPageToken string `json:"next_page_token"`
	}
	if err := json.Unmarshal(data, &resp); err != nil {
		return "", badBody("api.osv.dev")
	}
	for _, v := range resp.Vulns {
		if v.ID == "" {
			return "", badBody("api.osv.dev")
		}
		if v.Withdrawn != "" {
			continue
		}
		if strings.HasPrefix(v.ID, "MAL-") {
			r.Malicious = append(r.Malicious, v.ID)
			continue
		}
		r.Vulnerable = append(r.Vulnerable, OSVVuln{ID: v.ID, Aliases: v.Aliases})
	}
	return resp.NextPageToken, nil
}
