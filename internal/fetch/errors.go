package fetch

import (
	"errors"
	"fmt"
	"strconv"
	"time"
)

// The errors of this package come in two layers. The sentinels (ErrNotFound and the like) are
// what callers branch on with errors.Is. The typed errors behind them carry what the text of
// that state needs and are reached with errors.As. No text for a user lives here: the
// presentation layer words every state.
var (
	// ErrNotALink: the text is empty, unparsable or hostile.
	ErrNotALink = errors.New("not a link")
	// ErrUnsupportedSite: a web address on a site other than GitHub, npm or PyPI.
	ErrUnsupportedSite = errors.New("unsupported site")
	// ErrNotASkillPage: a page of skills.sh that is not the page of a skill or a repository.
	ErrNotASkillPage = errors.New("not a skill page of skills.sh")
	// ErrSkillSourceNotGitHub: an `npx skills add` command whose source is not on GitHub.
	ErrSkillSourceNotGitHub = errors.New("skill source is not on GitHub")
	// ErrNotFound: the thing does not exist or is private (the answer is the same on purpose).
	ErrNotFound = errors.New("not found or private")
	// ErrRemoved: the registry knows the package but serves nothing of it any more: every
	// version was unpublished, or npm replaced it with its placeholder for a malicious package.
	ErrRemoved = errors.New("package removed from the registry")
	// ErrNoConnection: the host could not be reached at all.
	ErrNoConnection = errors.New("no connection")
	// ErrRateLimited: the service refused further requests for a while.
	ErrRateLimited = errors.New("request limit reached")
	// ErrTooLarge: a download went over one of the hard limits.
	ErrTooLarge = errors.New("too large to check")
	// ErrRegistryDown: a registry answered with a server error, did not answer in time, or sent
	// a body that is not the expected shape.
	ErrRegistryDown = errors.New("registry not working")
	// ErrLookupsOff: the request was not made because lookups are switched off.
	ErrLookupsOff = errors.New("lookups are switched off")
	// ErrBadArchive: the downloaded file is not a readable archive (cut short, corrupt, or not
	// an archive at all).
	ErrBadArchive = errors.New("unreadable archive")
)

// UnsupportedSiteError names the host of an address purrmit does not look at.
type UnsupportedSiteError struct{ Host string }

func (e *UnsupportedSiteError) Error() string { return "unsupported site: " + e.Host }
func (e *UnsupportedSiteError) Is(target error) bool {
	return target == ErrUnsupportedSite
}

// NotFoundError: the host answered that the thing is missing or closed.
type NotFoundError struct {
	// Host is the service that answered, for example "codeload.github.com".
	Host string
}

func (e *NotFoundError) Error() string { return "not found or private on " + e.Host }
func (e *NotFoundError) Is(target error) bool {
	return target == ErrNotFound
}

// RemovedError: the registry knows the package and serves nothing of it (ErrRemoved).
type RemovedError struct {
	// Registry is "npm" or "PyPI".
	Registry string
	// Unpublished is when the last version was unpublished; nil when the registry did not say.
	Unpublished *time.Time
	// Placeholder is true when npm replaced the package with its "security holding package":
	// npm does that to a package it took down as malicious.
	Placeholder bool
}

func (e *RemovedError) Error() string {
	if e.Placeholder {
		return "replaced by the registry's security placeholder on " + e.Registry
	}
	return "unpublished from " + e.Registry
}
func (e *RemovedError) Is(target error) bool {
	return target == ErrRemoved
}

// NoConnectionError: the host could not be reached (DNS failure, refused or unreachable).
type NoConnectionError struct {
	Host  string
	Cause error
}

func (e *NoConnectionError) Error() string { return "no connection to " + e.Host }
func (e *NoConnectionError) Unwrap() error { return e.Cause }
func (e *NoConnectionError) Is(target error) bool {
	return target == ErrNoConnection
}

// RateLimitedError: the service stopped answering for a while.
type RateLimitedError struct {
	Host string
	// Reset is when requests work again; the zero time when the answer did not say.
	Reset time.Time
}

func (e *RateLimitedError) Error() string {
	if e.Reset.IsZero() {
		return "request limit reached on " + e.Host
	}
	return "request limit reached on " + e.Host + " until " + e.Reset.UTC().Format(time.RFC3339)
}
func (e *RateLimitedError) Is(target error) bool {
	return target == ErrRateLimited
}

// LimitKind says which hard limit of a download was crossed.
type LimitKind string

const (
	// LimitCompressed: the compressed stream passed MaxCompressedBytes.
	LimitCompressed LimitKind = "compressed"
	// LimitUnpacked: the unpacked files passed MaxUnpackedBytes.
	LimitUnpacked LimitKind = "unpacked"
	// LimitEntries: the archive holds more than MaxEntries entries.
	LimitEntries LimitKind = "entries"
)

// TooLargeError: the download crossed a hard limit and was stopped.
type TooLargeError struct {
	Limit LimitKind
	// Max is the limit that was crossed, in bytes (LimitCompressed, LimitUnpacked) or entries.
	Max int64
}

func (e *TooLargeError) Error() string {
	return "too large: over the " + string(e.Limit) + " limit of " + strconv.FormatInt(e.Max, 10)
}
func (e *TooLargeError) Is(target error) bool {
	return target == ErrTooLarge
}

// RegistryDownError: a registry did not give a usable answer.
type RegistryDownError struct {
	// Registry is the name to show: "npm", "PyPI", "OSV", "GitHub", "MCP registry".
	Registry string
	Cause    error
}

func (e *RegistryDownError) Error() string {
	if e.Cause == nil {
		return e.Registry + " is not working"
	}
	return fmt.Sprintf("%s is not working: %v", e.Registry, e.Cause)
}
func (e *RegistryDownError) Unwrap() error { return e.Cause }
func (e *RegistryDownError) Is(target error) bool {
	return target == ErrRegistryDown
}

// Causes inside a RegistryDownError.
var (
	// ErrBadBody: the answer is not JSON of the expected shape (an HTML page, a cut-off body, a
	// missing required field).
	ErrBadBody = errors.New("unexpected answer body")
	// ErrBodyTooLarge: a JSON answer is longer than its limit.
	ErrBodyTooLarge = errors.New("answer body too large")
	// ErrRedirectRefused: a service redirected to a host outside the fixed list or to plain HTTP.
	ErrRedirectRefused = errors.New("redirect refused")
)
