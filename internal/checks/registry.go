package checks

import (
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/gitua-dev/purrmit/internal/model"
	"github.com/gitua-dev/purrmit/internal/sanitize"
)

// The findings from registries and open lists are
// known-malicious, known-vulnerable, deprecated and fresh-release. The facts are gathered by the
// caller (internal/check for a link, and the lookups of installed extensions); these functions
// only judge them, so a link and an installed extension get the same findings from the same
// facts.

// FreshReleaseWindow is the age under which a release is "just out".
const FreshReleaseWindow = 72 * time.Hour

// Parameter names of the registry findings.
const (
	ParamID           = "id"            // known-malicious: the list's identifiers, joined
	ParamIDs          = "ids"           // known-vulnerable: the identifiers shown, joined
	ParamMore         = "more"          // known-vulnerable: how many more there are
	ParamHours        = "hours"         // fresh-release: the age of the release in whole hours
	ParamPrevious     = "previous"      // fresh-release: the version to offer instead
	ParamPreviousDate = "previous_date" // fresh-release: its release time, RFC 3339
	ParamYanked       = "yanked"        // deprecated: "1" when the release was yanked (PyPI)
)

// shownAdvisories is how many identifiers a known-vulnerable finding names before "and N more".
const shownAdvisories = 5

// maxNoteRunes bounds the author's note a deprecated finding quotes.
const maxNoteRunes = 300

// Advisory is one entry of an open list of vulnerabilities.
type Advisory struct {
	ID      string
	Aliases []string
}

// RegistryFacts is what the registry and the open lists said about one version of a package.
// A fact not obtained is left empty: it gives no finding.
type RegistryFacts struct {
	// Malicious are the identifiers of the list of malicious packages (OSV "MAL-...").
	Malicious []string
	// Vulnerable are the other entries of the lists for the version.
	Vulnerable []Advisory
	// Deprecated is the author's deprecation text; nil when not deprecated ("" is deprecated
	// without a text).
	Deprecated *string
	// Yanked is a PyPI release the author pulled, with the reason ("" when none).
	Yanked       bool
	YankedReason string
	// Published is when the version came out; nil when unknown.
	Published *time.Time
	// Previous is the newest earlier release fit to be offered instead, and when it came out.
	Previous          string
	PreviousPublished *time.Time
	// Now is the time of the check.
	Now time.Time
}

// RegistryFindings judges the facts of a package's version.
func RegistryFindings(f RegistryFacts) []model.Finding {
	var out []model.Finding
	if ids := cleanIDs(f.Malicious); len(ids) > 0 {
		out = append(out, model.Finding{ID: KnownMalicious, Outcome: model.OutcomeBad,
			Params: map[string]string{ParamID: strings.Join(ids, ", ")}})
	}
	if ids := advisoryNames(f.Vulnerable); len(ids) > 0 {
		params := map[string]string{}
		if len(ids) > shownAdvisories {
			params[ParamMore] = strconv.Itoa(len(ids) - shownAdvisories)
			ids = ids[:shownAdvisories]
		}
		params[ParamIDs] = strings.Join(ids, ", ")
		out = append(out, model.Finding{ID: KnownVulnerable, Outcome: model.OutcomeWorthALook, Params: params})
	}
	switch {
	case f.Yanked:
		out = append(out, model.Finding{ID: Deprecated, Outcome: model.OutcomeWorthALook,
			Evidence: MaskText(note(f.YankedReason)), Params: map[string]string{ParamYanked: "1"}})
	case f.Deprecated != nil:
		// A registry's note is text its author wrote: masked like any quote.
		out = append(out, model.Finding{ID: Deprecated, Outcome: model.OutcomeWorthALook, Evidence: MaskText(note(*f.Deprecated))})
	}
	if f.Published != nil {
		age := f.Now.Sub(*f.Published)
		if age < FreshReleaseWindow {
			params := map[string]string{ParamHours: strconv.Itoa(max(0, int(age/time.Hour)))}
			if f.Previous != "" {
				params[ParamPrevious] = sanitize.Line(f.Previous)
				if f.PreviousPublished != nil {
					params[ParamPreviousDate] = f.PreviousPublished.UTC().Format(time.RFC3339)
				}
			}
			// The age in the message moves with the clock; the release does not: it is known by
			// when it came out (and what is offered instead), so an answer holds until it changes.
			key := "published=" + f.Published.UTC().Format(time.RFC3339) + "\x01previous=" + params[ParamPrevious]
			out = append(out, model.Finding{ID: FreshRelease, Outcome: model.OutcomeWorthALook, Params: params, Key: key})
		}
	}
	return out
}

// cleanIDs sanitizes identifiers, drops empty ones and repeats, and sorts them: the lists answer
// in no fixed order, and the same set must make the same finding.
func cleanIDs(ids []string) []string {
	var out []string
	seen := map[string]bool{}
	for _, id := range ids {
		id = sanitize.Line(id)
		if id == "" || seen[id] {
			continue
		}
		seen[id] = true
		out = append(out, id)
	}
	sort.Strings(out)
	return out
}

// advisoryNames names each advisory the way people search for it: its CVE when it has one, else
// its own identifier.
func advisoryNames(list []Advisory) []string {
	names := make([]string, 0, len(list))
	for _, a := range list {
		name := a.ID
		for _, alias := range a.Aliases {
			if strings.HasPrefix(alias, "CVE-") {
				name = alias
				break
			}
		}
		names = append(names, name)
	}
	return cleanIDs(names)
}

// note is the author's text as a finding quotes it: one clean line, cut at maxNoteRunes.
func note(s string) string {
	s = strings.Join(strings.Fields(sanitize.Line(s)), " ")
	if utf8.RuneCountInString(s) <= maxNoteRunes {
		return s
	}
	r := []rune(s)
	return string(r[:maxNoteRunes]) + "…"
}

// FromLists reports whether a registry finding comes from the open lists (OSV); the others come
// from the registry's own document of the package. A lookup replaces each half only when the
// service behind it answered.
func FromLists(id string) bool { return id == KnownMalicious || id == KnownVulnerable }

// FromRegistry reports whether a finding comes from the registry and the open lists (the findings
// of RegistryFindings): a new lookup replaces them on an installed record.
func FromRegistry(id string) bool {
	switch id {
	case KnownMalicious, KnownVulnerable, Deprecated, FreshRelease:
		return true
	}
	return false
}
