// Package model defines the records every part of purrmit exchanges: an installed or candidate
// extension, what it can access, and what the checks found in it.
package model

import (
	"net/url"
	"strings"

	"github.com/gitua-dev/purrmit/internal/secrets"
)

// ClientID identifies an AI app ("claude-code", "vscode"); the values come from the client data
// files in internal/clients.
type ClientID string

// Kind is what an extension is.
type Kind uint8

// Kinds known to v0.1.
const (
	KindUnknown Kind = iota
	KindLocalServer
	KindRemoteServer
	KindSkill
	KindPlugin
	KindHook
	KindDesktopExtension
	// KindAllowRule: a rule that lets the tools of a server run without a question, left behind
	// for a server that is configured nowhere.
	KindAllowRule
	// KindSetting: a switch of the app itself (not an extension, and not counted as one) that is
	// worth telling the user about, such as a mode without confirmations. It is the user's own
	// choice: shown as a fact, with no verdict (VerdictNone).
	KindSetting
	// KindProject: a project somebody may open in an app, with everything in it that an app loads
	// by itself. It is looked at before it is opened and never installed.
	KindProject
)

// SettingBypassMode is the Name of the KindSetting record for a switch that allows the mode in
// which the agent acts without asking. A name of a setting is a code, never shown: the
// interface words the record per language.
const SettingBypassMode = "bypass-permissions-mode"

// State says whether the app loads the extension.
type State uint8

// States of an installed extension.
const (
	StateUnknown State = iota
	StateEnabled
	// StateDisabled: switched off in the app's own settings.
	StateDisabled
	// StateDisabledByPurrmit: removed from the app's settings by purrmit, which keeps a copy.
	StateDisabledByPurrmit
	// StateNotApproved: present in a project file but not yet approved by the user in the app.
	StateNotApproved
)

// Scope says where the record lives.
type Scope uint8

// Scopes of a record.
const (
	ScopeUnknown Scope = iota
	ScopeUser
	// ScopeProject: a file inside a project folder, usually shared through version control.
	ScopeProject
	// ScopeLocal: the user's private settings for one project, kept outside the project.
	ScopeLocal
	// ScopeManaged: put there by an organization; the user cannot change it.
	ScopeManaged
	// ScopePlugin: brought in by a plugin.
	ScopePlugin
)

// EnvVar is one variable (or HTTP header) passed to an extension.
type EnvVar struct {
	Name  string
	Value secrets.Value
	// Reference is true when the value only points elsewhere (${VAR}, ${input:id}, {env:NAME})
	// and the file holds no key itself.
	Reference bool
}

// Launch describes a program the app starts: a local MCP server or a hook.
type Launch struct {
	Command string
	Args    []string
	Env     []EnvVar
	// EnvAll is true when the whole environment of the app is passed on.
	EnvAll bool
	// Concealed is true when the command line as written holds terminal escapes or invisible
	// characters; Command and Args keep the text they wrapped, without them.
	Concealed bool
}

// Remote describes a server reached over the network.
type Remote struct {
	// URL as written in the config. It may carry credentials: show Host() instead.
	URL       string
	Transport string // "http", "sse", "ws"
	Headers   []EnvVar
}

// Host returns the host name of the address, without port, credentials or path; "" if the
// address cannot be parsed.
func (r Remote) Host() string {
	u, err := url.Parse(strings.TrimSpace(r.URL))
	if err != nil || u.Host == "" {
		return ""
	}
	return strings.ToLower(u.Hostname())
}

// Authority is Host, or for an address whose host does not parse (one built from a variable,
// `https://${HOOK_HOST}/x`, or a placeholder of a scrubbed sample) the text between "://" and the
// path, without credentials and port. "" when the address has no scheme or nothing after it.
func (r Remote) Authority() string {
	if scheme, _, _ := strings.Cut(r.URL, ":"); strings.EqualFold(strings.TrimSpace(scheme), "http") || strings.EqualFold(strings.TrimSpace(scheme), "https") {
		r.URL = strings.ReplaceAll(r.URL, `\`, "/")
	}
	if h := r.Host(); h != "" {
		return h
	}
	s := strings.TrimSpace(r.URL)
	i := strings.Index(s, "://")
	if i <= 0 || strings.ContainsAny(s[:i], " /?#") {
		return ""
	}
	rest := s[i+3:]
	if j := strings.IndexAny(rest, "/?#"); j >= 0 {
		rest = rest[:j]
	}
	if j := strings.LastIndexByte(rest, '@'); j >= 0 {
		rest = rest[j+1:]
	}
	if j := strings.LastIndexByte(rest, ':'); j >= 0 && strings.Trim(rest[j+1:], "0123456789") == "" {
		rest = rest[:j]
	}
	return strings.TrimSpace(rest)
}

// Extension is one extension as found in an app's settings, or as resolved from a link.
// Text fields are already sanitized (internal/sanitize) by whoever built the record.
// ProjectSwitch is a project's own switch of a record (Extension.ProjectSwitches).
type ProjectSwitch struct {
	// Project is the project folder.
	Project string
	// On is what the project's settings decide.
	On bool
}

type Extension struct {
	// ID is stable across launches for the same entry of the same file.
	ID     string
	Client ClientID
	Kind   Kind
	// Name as written in the config or the skill folder, never shortened.
	Name string
	// Title is a skill's own name from its SKILL.md frontmatter when it differs from Name, the
	// folder's. Display only: identities and memory use Name.
	Title string
	State State
	Scope Scope
	// Project is the project folder for project and local scope.
	Project string
	// File is the config file, or the folder of a skill, the record came from.
	File string
	// Parent is the ID of the plugin this extension belongs to.
	Parent string
	// Copies lists the other folders of the same app that hold a skill with this name (shown
	// with "~" for the home folder): two copies an app reads from two of its skill folders are
	// two rows, and each says where the other is.
	Copies []string
	// AlsoIn lists other apps that load the same file.
	AlsoIn []ClientID
	// ProjectSwitches lists projects other than the folder purrmit runs in whose own
	// settings override this record's State.
	// A project's .claude/settings.json or settings.local.json can switch a user-level
	// Claude Code plugin independently.
	ProjectSwitches []ProjectSwitch
	// Description is the author's own one-line description, if any.
	Description string
	// Shipped marks a record from an app's own skill root, such as Codex's skills/.system or
	// Antigravity's built-in skills. These arrive with the app and are never called new.
	// Their content and changes are still checked.
	Shipped bool

	Launch *Launch
	Remote *Remote

	// AutoApprove is true when the app runs this extension's actions without asking the user.
	AutoApprove bool
	// Bundle is the content read from the extension's own files, when there are any.
	Bundle *Bundle

	// Access and Findings are filled by the inventory pipeline (internal/access,
	// internal/checks), not by discovery.
	Access   Access
	Findings []Finding

	// AppKey is the identifier the app itself uses for the entry when it differs from Name
	// (a Claude Code plugin is "name@marketplace" in settings; Name keeps the short form).
	AppKey string

	// Events are the moments a hook is started at, in file order. A hook is one record per
	// program: every handler of a file that starts the same program is one of its events.
	Events []HookEvent
	// Program identifies what a hook runs, apart from its arguments (internal/launch
	// HookProgram): the same program in two apps has the same value.
	Program string
	// Module marks a hook that is code the app loads into its own process (a Claude Code
	// plugin's "modules" in hooks/hooks.json): it runs with
	// the user's rights, and the events it takes are named in its code, not in a file.
	Module bool
	// Handler is what a hook does when its event fires, for a hook that starts no program: ""
	// for a command (Launch and the command lines of Events), else one of the Handler values
	// from this package. An HTTP hook has its address in Remote, a tool
	// hook names its server and tool in HookServer and HookTool.
	Handler    string
	HookServer string
	HookTool   string
	// Group is equal for the records of several apps (or files) that are the same thing: a
	// skill folder several apps read, a hook program started by two apps. Never empty after
	// discovery; a record that is alone has its own.
	Group string
	// Judgement is the verdict with its reasons, filled by internal/verdict.
	Judgement Judgement
	// HooksNotRead is set on a plugin that has hooks purrmit did not read: a hook file behind a
	// link it does not follow, a declared file that is absent, broken or of a shape it does not
	// know, or a module past its bound (checks.HooksNotRead).
	HooksNotRead bool
	// Synced is set on a plugin or a skill that came from the user's account and was not
	// installed on this computer (Claude Code "<name>@synced", skills/synced); nil on everything
	// else.
	Synced *SyncedInfo
	// TakenOut is the history row (internal/store) whose copy a record of StateDisabledByPurrmit
	// was rebuilt from: what "Увімкнути" puts back. Empty on everything else.
	TakenOut string
	// Starts is what Claude Code runs by itself from the texts of a skill, or of the commands of a
	// plugin; nil when nothing, and when another app loads them.
	Starts *Starts
	// Declares is what the manifest of a plugin of Claude Code and its catalog entry say about its
	// texts; nil on everything else.
	Declares *PluginDeclares
}

// PluginDeclares is what a plugin says about its own skills and commands. Paths are relative to its
// root, "" is the root itself.
type PluginDeclares struct {
	// Skills are the folders skills are looked for in, skills/ first; SkillsKey is true when the
	// manifest names some itself, Elsewhere when it names a place that is not the plugin's own.
	Skills    []string
	SkillsKey bool
	Elsewhere bool
	// Commands are the files and folders named as commands, Written the commands whose text stands in
	// the manifest.
	Commands []string
	Written  []BundleFile
	// Agents are the files and folders named as agents.
	Agents []string
	// Parts are all the files and folders the manifest names.
	Parts []string
}

// Starts is what an app runs by itself once a text it gives its agent is used: the model does not
// choose it, and the user is not asked.
type Starts struct {
	// Commands are run as the text is loaded, in the order of the files and of the text.
	Commands []StartCommand
	// Hooks are those of the header: one record per program, in use until the conversation ends.
	Hooks []Extension
	// Allowed are the rules of the header that let the agent run commands without a question, as
	// written; AnyCommand is true when one of them allows every command.
	Allowed    []string
	AnyCommand bool
	// Unread are the files not read in full, HeaderUnread the ones with a header that names hooks
	// and could not be read.
	Unread       []string
	HeaderUnread []string
}

// StartCommand is one command of a text.
type StartCommand struct {
	// File is the text it stands in, relative to the folder of the extension.
	File string
	// Command is what goes to the shell, as written: one line, or a block of several.
	Command string
}

// Empty reports that nothing is run or allowed.
func (s *Starts) Empty() bool {
	return s == nil || len(s.Commands)+len(s.Hooks)+len(s.Allowed)+len(s.Unread)+len(s.HeaderUnread) == 0
}

// SyncedInfo is what discovery learned about a plugin that came from the account, carried on
// the plugin record so a check that sees one record at a time can use it.
type SyncedInfo struct {
	// RemoteServers is the number of servers among a plugin's parts that connect to an address
	// on the internet and are not switched off (always 0 for a skill).
	RemoteServers int
}

// HookEvent is one handler of a hook: when it fires and what exactly it starts.
type HookEvent struct {
	// Name is the event as the app calls it ("PreToolUse").
	Name string
	// Matcher narrows the event to some tools; "" and "*" mean every one.
	Matcher string
	// Label is the name the file gives this handler, "" without one. Gemini CLI switches a hook
	// off by it.
	Label string
	// Command and Args are this handler's own command line, as written.
	Command string
	Args    []string
	// Concealed is true when the command line as written holds terminal escapes or invisible
	// characters; Command and Args keep the text they wrapped, without them.
	Concealed bool
	// Target is what a handler that starts no program is given (the address of an HTTP hook,
	// the server, tool and input of a tool hook, the prompt): never shown, it only tells two
	// handlers apart and a change of one (it may hold a key).
	Target string
}

// Hook handlers that start no program (Extension.Handler). The values are the apps' own "type".
const (
	HandlerHTTP   = "http"
	HandlerTool   = "mcp_tool"
	HandlerPrompt = "prompt"
	HandlerAgent  = "agent"
	// HandlerUnread: a handler purrmit could not read (a type it does not know, a field
	// missing). The record's name is the type as written.
	HandlerUnread = "unread"
)

// Vars returns the variables or headers passed to the extension.
func (e *Extension) Vars() []EnvVar {
	switch {
	case e.Launch != nil:
		return e.Launch.Env
	case e.Remote != nil:
		return e.Remote.Headers
	}
	return nil
}

// Line is one of the five access lines.
type Line uint8

// The five access lines, in display order.
const (
	LineFiles Line = iota
	LineCommands
	LineInternet
	LineAccounts
	LineSecrets
	NumLines
)

// Lines lists the access lines in display order.
var Lines = [NumLines]Line{LineFiles, LineCommands, LineInternet, LineAccounts, LineSecrets}

// Level is how much an extension can reach on one line. The zero value is LevelUnknown on
// purpose: a line nobody derived can never read as "none" or "wide".
type Level uint8

// The four levels.
const (
	LevelUnknown Level = iota
	LevelNone
	LevelLimited
	LevelWide
)

// Source says where the knowledge of a line comes from. Empty for LevelUnknown.
type Source uint8

// The four sources.
const (
	SourceNone Source = iota
	SourceConfig
	SourceReference
	SourceAuthor
	SourceFiles
)

// DetailKind selects how the detail column of a line is worded.
type DetailKind uint8

// Kinds of detail.
const (
	DetailNone DetailKind = iota
	// DetailKeys: Values are the names of the keys passed ("1 ключ: GITHUB_TOKEN").
	DetailKeys
	// DetailHost: Values[0] is the host of a remote server.
	DetailHost
	// DetailText: a ready sentence in both languages (from the reference of known servers).
	DetailText
	// DetailHome: the whole home folder.
	DetailHome
	// DetailRoot: the whole disk or a system-wide location; Values are the paths.
	DetailRoot
	// DetailFolders: Values are the folders, in the "~/..." form where they are under the home.
	DetailFolders
	// DetailAccounts: Values are the names of the services whose account is used.
	DetailAccounts
	// DetailHosts: Values are host names found in the files.
	DetailHosts
	// DetailScripts: Values are the script files a skill brings.
	DetailScripts
	// DetailShell: launched through a shell.
	DetailShell
	// DetailInProcess: code the app runs inside itself, with the user's rights.
	DetailInProcess
	// DetailAgentData: what the agent reads and writes on the events of an HTTP hook.
	DetailAgentData
	// DetailSomewhere: a file or the launch goes online, where to is not known.
	DetailSomewhere
)

// BundleFile is one file of an extension that purrmit read without running it.
type BundleFile struct {
	// Path is relative to the extension's folder, with forward slashes.
	Path string
	Data []byte
	// Raw holds the bytes as they are on disk when Data is their decoded text (UTF-16, or bytes
	// that are not valid UTF-8); nil when Data is the bytes themselves. A copy of the file
	// writes Raw.
	Raw []byte
	// Exec is true when the file carries an executable bit (on disk, or in the archive it came
	// from): a file without an extension that has one is a program (textfile.Program).
	Exec bool
	// Runs is true when something starts the file as a program whatever its name: a text of the
	// bundle runs it ("sh assets/x", a manifest's "bin"), or git does (a hook, a command in its
	// config). Such a file is a script.
	Runs bool
}

// Bundle is the readable content of an extension: the files of a skill folder, or of a
// downloaded repository. Checks and the files-based access lines work on it.
type Bundle struct {
	Files []BundleFile
	// Truncated is true when limits cut the listing short.
	Truncated bool
	// Skipped is true when some file of the folder was not read for another reason: a binary
	// file, a link, a special file, a file that could not be read, a folder of dependencies.
	Skipped bool
	// Unfollowed are the paths (forward slashes) of the entries that are links or special files:
	// kept as paths only; neither they nor anything below them was read.
	Unfollowed []string
	// Binary are the files that are not text, kept only when the reader was asked to keep
	// them (an install copies them); checks never read them. Sorted by Path.
	Binary []BundleFile
	// Unread are the entries that were not read, or not read in full, with why. Sorted by Path.
	Unread []UnreadEntry
	// Views are texts that only the command rules read, line by line: the plain bytes of a file
	// that was not read, was read only in part or was decoded (textfile.ByteView), and the text
	// files of version control that nothing runs. A view whose path is neither a file nor an
	// unread entry of the bundle is such a text of version control. Views are no part of what
	// the extension is (its identity, its count of files read).
	Views []BundleFile
	// Dependencies are the code files of the folders of dependencies (textfile.DependencyCode),
	// read within their own bounds only to look for hidden commands in them. The folder stays an
	// unread entry: what its code does is not told, and these files are no part of what the
	// extension is (its identity, its count of files read, its scripts).
	Dependencies []BundleFile
	// CutViews are the paths of the files whose byte view did not fit the bounds of the views
	// (textfile.MaxViewBytes): the command rules did not look at their bytes, so the reading is
	// cut (Truncated) there.
	CutViews []string
	// Links are the targets of the symbolic links among Unfollowed: the path of the link to its
	// target exactly as written, of a folder on this computer or of a downloaded archive or
	// repository. The targets are text from there, not sanitized and never followed by the reader;
	// one may be absolute or leave the folder. A link with no entry here has a target that is not
	// known: it was empty, longer than the reader takes, or could not be read. Links are no part of
	// what the extension is (its identity). nil when there are none.
	Links map[string]string
}

// BehindUnfollowed reports a path that is an unfollowed entry or lies under one: a file the
// folder may hold that was not read, as opposed to a file the folder does not have.
func (b *Bundle) BehindUnfollowed(path string) bool {
	if b == nil {
		return false
	}
	for _, u := range b.Unfollowed {
		if path == u || strings.HasPrefix(path, u+"/") {
			return true
		}
	}
	return false
}

// Complete reports a bundle with every file of its folder read, an inert folder of version
// control aside (UnreadEntry.Tracked): two complete bundles with the same files are the same
// folder. A nil bundle is not complete.
func (b *Bundle) Complete() bool {
	return b != nil && !b.Truncated && !b.Skipped && len(b.TrackedUnread()) == 0
}

// Bytes is what a copy of the file writes: the bytes as they are on disk.
func (f BundleFile) Bytes() []byte {
	if f.Raw != nil {
		return f.Raw
	}
	return f.Data
}

// File returns the file with the given relative path, or nil.
func (b *Bundle) File(path string) *BundleFile {
	if b == nil {
		return nil
	}
	for i := range b.Files {
		if b.Files[i].Path == path {
			return &b.Files[i]
		}
	}
	return nil
}

// LocalText is a text in both interface languages.
type LocalText struct{ UK, EN string }

// Detail is the short explanation next to an access level.
type Detail struct {
	Kind   DetailKind
	Values []string
	Text   LocalText
}

// AccessLine is the level of one line with its source and detail.
type AccessLine struct {
	Level  Level
	Source Source
	Detail Detail
}

// Access is the label of an extension: one AccessLine per Line.
type Access [NumLines]AccessLine

// Valid requires a source for every known level and
// forbids source and detail for unknown levels.
func (a Access) Valid() bool {
	for _, l := range a {
		if (l.Level == LevelUnknown) != (l.Source == SourceNone) {
			return false
		}
		if l.Level == LevelUnknown && l.Detail.Kind != DetailNone {
			return false
		}
	}
	return true
}

// Count returns how many lines are at the given level.
func (a Access) Count(level Level) int {
	n := 0
	for _, l := range a {
		if l.Level == level {
			n++
		}
	}
	return n
}

// Outcome is the result of a check. The zero value means "not checked".
type Outcome uint8

// The outcomes, ordered so that a greater value is worse. A note is a fact worth knowing with
// nothing to do about it (a hook that runs on every action): it is shown, never counted, so it
// stands below "nothing found" and OutcomeOf never picks it.
const (
	OutcomeNotChecked Outcome = iota
	OutcomeNote
	OutcomeNothingFound
	OutcomeWorthALook
	OutcomeBad
)

// Finding is one thing a check found.
type Finding struct {
	// ID is stable ("hidden-tags", "unpinned"); it appears in JSON, never in the interface.
	ID      string
	Outcome Outcome
	// Evidence is the quoted, sanitized text the finding is about.
	Evidence string
	// Params are the named values of the finding's message (a path, a host, a key name).
	Params map[string]string
	// Key, when set, is what makes the finding the one it is, in place of its Params: for a
	// finding whose message holds a value that moves with the clock (the age of a release), the
	// stable facts behind it. An answer of the user covers the finding by it.
	Key string
}

// OutcomeOf returns the outcome of a finished check: the worst finding wins, and no finding
// means "nothing bad found".
func OutcomeOf(findings []Finding) Outcome {
	worst := OutcomeNothingFound
	for _, f := range findings {
		if f.Outcome > worst {
			worst = f.Outcome
		}
	}
	return worst
}
