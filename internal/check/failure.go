package check

import (
	"context"
	"errors"
	"time"

	"github.com/gitua-dev/purrmit/internal/fetch"
	"github.com/gitua-dev/purrmit/internal/model"
)

// State identifies why a check could not finish.
type State uint8

// The states.
const (
	// StateNotALink: the text is not a link or anything else purrmit can check.
	StateNotALink State = iota + 1
	// StateUnsupported: a link to a site purrmit does not check.
	StateUnsupported
	// StateNotYet: a kind of link this build cannot check yet (LinkKind says which).
	StateNotYet
	// StateNotFound: no such repository, or a private one, or no such folder in it.
	StateNotFound
	// StateNoConnection: the site could not be reached.
	StateNoConnection
	// StateRateLimited: the site refused for now (Reset says until when, when it said).
	StateRateLimited
	// StateTooLarge: over the limits of a download (Limit says which).
	StateTooLarge
	// StateNothing: no skill, server or plugin behind the link.
	StateNothing
	// StateSeveral: several skills behind the link (Choices); one is checked at a time.
	StateSeveral
	// StateBroken: the site answered with something that cannot be read.
	StateBroken
	// StateCancelled: the user cancelled.
	StateCancelled
	// StateSkillNotFound: the repository holds no skill of the name a skills.sh page or a
	// --skill option gave (Repo, Skill).
	StateSkillNotFound
	// StateNotASkillPage: a page of skills.sh that is not a skill or a repository.
	StateNotASkillPage
	// StateRemoved: the registry serves nothing of the package any more (unpublished, or npm's
	// placeholder for a malicious package: Placeholder), and the lists did not name it.
	StateRemoved
	// StateDemo: the demo knows only its made-up links and looks nothing else up.
	StateDemo
)

// Code is the stable name of a state in JSON.
func (s State) Code() string {
	switch s {
	case StateNotALink:
		return "not-a-link"
	case StateUnsupported:
		return "unsupported-site"
	case StateNotYet:
		return "not-yet"
	case StateNotFound:
		return "not-found"
	case StateNoConnection:
		return "no-connection"
	case StateRateLimited:
		return "rate-limited"
	case StateTooLarge:
		return "too-large"
	case StateNothing:
		return "nothing"
	case StateSeveral:
		return "several"
	case StateBroken:
		return "unreadable-answer"
	case StateCancelled:
		return "cancelled"
	case StateSkillNotFound:
		return "skill-not-found"
	case StateNotASkillPage:
		return "not-a-skill-page"
	case StateRemoved:
		return "removed"
	case StateDemo:
		return "demo"
	}
	return ""
}

// Choice is one of several things behind a link: its name and the link that checks it alone.
type Choice struct {
	Name string
	Link string
	// Kind is what the thing is (a skill, a server).
	Kind model.Kind
}

// Failure is a check that could not finish.
type Failure struct {
	State State
	// Host is the site of a StateUnsupported, StateNoConnection or StateNotFound.
	Host string
	// Reset is when a StateRateLimited ends; zero when the site did not say.
	Reset time.Time
	// Limit is the limit a StateTooLarge went over.
	Limit fetch.LimitKind
	// LinkKind is the kind of a StateNotYet link.
	LinkKind fetch.Kind
	// Choices are the things of a StateSeveral.
	Choices []Choice
	// Repo is "github.com/<o>/<r>" of a StateSkillNotFound or a StateSeveral; Skill the name that
	// was looked for. SameName is set when several skills carry the one name asked for.
	Repo     string
	Skill    string
	SameName string
	// SkillSource is set on a StateUnsupported from an `npx skills add` whose source is not on
	// GitHub.
	SkillSource bool
	// Registry is "npm" or "PyPI" for a package link (StateNotFound, StateRemoved).
	Registry string
	// Placeholder: on a StateRemoved, npm put its placeholder for a malicious package there.
	Placeholder bool
	// Local is the folder of a check of a folder on this computer (shown with "~"): the folder
	// that is not there (StateNotFound), or that holds nothing or several things.
	Local string
	// Version is set on a StateNotFound of a package link that named a version: the package or
	// that version of it is not there.
	Version string
	// Err is the error behind the state, when there is one.
	Err error
	// ListsOff records that the name of a removed package was not looked up by choice.
	ListsOff bool
	// Cut is set on a StateNothing or a StateSeveral of a local folder whose search stopped at
	// the limits of a check: there may be more in the folder than was found.
	Cut bool
	// Unread is set on a StateNothing: the file that would have made the place a skill or a server,
	// there and not readable (its path, spelled for display).
	Unread string
	// Unopened is set on a StateNothing or a StateSeveral of a local folder: a folder in it that
	// could not be opened (its path, spelled for display), so there may be more than was found.
	Unopened string
}

func (f *Failure) Error() string {
	if f.Err != nil {
		return "check: " + f.State.Code() + ": " + f.Err.Error()
	}
	return "check: " + f.State.Code()
}

func (f *Failure) Unwrap() error { return f.Err }

// failure maps an error of internal/fetch to its state.
func failure(err error) *Failure {
	f := &Failure{Err: err}
	var (
		unsupported *fetch.UnsupportedSiteError
		notFound    *fetch.NotFoundError
		noConn      *fetch.NoConnectionError
		limited     *fetch.RateLimitedError
		tooLarge    *fetch.TooLargeError
	)
	switch {
	case errors.Is(err, context.Canceled):
		f.State = StateCancelled
	case errors.Is(err, fetch.ErrNotASkillPage):
		f.State = StateNotASkillPage
	case errors.Is(err, fetch.ErrSkillSourceNotGitHub):
		f.State, f.SkillSource = StateUnsupported, true
	case errors.As(err, &unsupported):
		f.State, f.Host = StateUnsupported, unsupported.Host
	case errors.Is(err, fetch.ErrUnsupportedSite):
		f.State = StateUnsupported
	case errors.As(err, &notFound):
		f.State, f.Host = StateNotFound, siteOf(notFound.Host)
	case errors.Is(err, fetch.ErrNotFound):
		f.State = StateNotFound
	case errors.As(err, &noConn):
		f.State, f.Host = StateNoConnection, siteOf(noConn.Host)
	case errors.Is(err, fetch.ErrNoConnection):
		f.State = StateNoConnection
	case errors.Is(err, fetch.ErrRegistryDown):
		// A timeout or a server error of the site: for the user it is the same as no connection,
		// and so is what to do about it (try again).
		f.State = StateNoConnection
	case errors.As(err, &limited):
		f.State, f.Reset, f.Host = StateRateLimited, limited.Reset, siteOf(limited.Host)
	case errors.Is(err, fetch.ErrRateLimited):
		f.State = StateRateLimited
	case errors.As(err, &tooLarge):
		f.State, f.Limit = StateTooLarge, tooLarge.Limit
	case errors.Is(err, fetch.ErrTooLarge):
		f.State = StateTooLarge
	case errors.Is(err, fetch.ErrNotALink):
		f.State = StateNotALink
	default:
		f.State = StateBroken
	}
	return f
}

// siteOf names the site of a host the way the user knows it: codeload and the API of GitHub are
// github.com.
func siteOf(host string) string {
	switch host {
	case "codeload.github.com", "api.github.com", "raw.githubusercontent.com":
		return "github.com"
	case "registry.npmjs.org", "api.npmjs.org":
		return "npmjs.com"
	case "files.pythonhosted.org":
		return "pypi.org"
	}
	return host
}
