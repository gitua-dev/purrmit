// Package tui is the terminal interface of purrmit: first run, home, the list of one app, the
// extension card, search, settings and help: every screen starts with a verdict. The look is a
// shell with a sidebar of five sections, list screens with a preview pane, cards with two tabs.
//
// The interface only shows and asks. It never parses a file and never writes one: the inventory
// comes in through Input.Load already judged (internal/verdict), settings go out through
// Input.Save, the user's answers through Input.Answer and Input.AcceptUpdates, and every later flow (link check, the
// agent skill, card actions, "why it does not work") plugs in through the seams declared in this
// file and the screen registry in screens.go. It never judges: verdicts, reasons and rows are
// worded only by internal/present.
package tui

import (
	"context"
	"errors"
	"time"

	"github.com/gitua-dev/purrmit/internal/check"
	"github.com/gitua-dev/purrmit/internal/clients"
	"github.com/gitua-dev/purrmit/internal/env"
	"github.com/gitua-dev/purrmit/internal/i18n"
	"github.com/gitua-dev/purrmit/internal/inventory"
	"github.com/gitua-dev/purrmit/internal/model"
	"github.com/gitua-dev/purrmit/internal/store"
	"github.com/gitua-dev/purrmit/internal/verdict"
)

// Input is everything the interface works with. The caller builds it from the real environment
// (internal/cli) or from made-up data (internal/demo).
type Input struct {
	// Env words paths ("~/...") and gives the clock. The interface does no file access through it.
	Env *env.Env
	// Load runs discovery, calling progress after each app in display order. It runs off the
	// interface's goroutine.
	Load func(progress func(clients.AppResult)) inventory.Inventory
	// AppNames are the apps the scan screen lists, in the order Load reports them.
	AppNames []string

	// Settings are the saved settings; FirstRun is true when none were saved yet.
	Settings store.Settings
	FirstRun bool
	// Save stores changed settings. nil keeps every change in memory only (demo mode).
	Save func(store.Settings) error
	// Lookups is true when this build checks installed packages against the public lists.
	// Without it the interface never says it goes online: no first-run question,
	// the network state is "онлайн-перевірка вимкнена" whatever was answered, and the setting is disabled.
	// A saved answer is kept for a run that does the lookups.
	Lookups bool
	// Lookup asks about the packages of targets in their registry and the open lists
	// (check.LookupInstalled), with lookups as the user answered. It runs off the interface's
	// goroutine once the scan is on screen and the user said yes, and stops when ctx is
	// cancelled. nil: no lookups.
	Lookup func(ctx context.Context, targets []check.Target, lookups bool) *check.Lookups
	// Rejudge judges the scan again after the answers of the lookups were put on it
	// (verdict.Session.Judge). nil: the findings stay unjudged.
	Rejudge func(apps []clients.AppResult)
	// FirstScan reports that nothing was remembered before this launch (verdict.Session.First); nil:
	// something was.
	FirstScan func() bool
	// Acknowledge remembers a change made through purrmit as seen and judges the scan again
	// (verdict.Session.Acknowledge); before is Plan.Seen. nil: nothing is remembered.
	Acknowledge func(apps []clients.AppResult, before map[string]map[string]string)
	// Locale is the system locale, used while the language setting is "system".
	Locale string
	// Language is the language asked for on the command line ("uk", "en", or "" for none). It
	// wins over the setting for this launch and is not saved; choosing a language in the
	// settings screen takes over from it.
	Language string
	// Version is shown on the about screen and, up to its first "+", at the bottom of the sidebar.
	Version string

	// View is which groups the user opened or closed in an earlier launch (store.View); the zero
	// value means the default of every group.
	View store.View
	// SaveView stores the groups after each open or close. nil keeps them in memory only (demo
	// mode); an error is not shown: the state is a convenience.
	SaveView func(store.View) error

	// Color is false under NO_COLOR or a dumb terminal: no colour codes at all.
	Color bool
	// Depth is how many colours the terminal shows. DepthAuto
	// follows Color: 16 colours or none. DepthTerminal follows the colour profile the program
	// detects for the terminal it draws on.
	Depth Depth
	// ASCII draws verdicts as [x] [!] [v], levels as [#] [=] [ ], frames with + - |, for
	// consoles without Unicode.
	ASCII bool

	// NotSaved is why answers will not outlive this launch (verdict.Session.NotSaved). nil, or a nil
	// error: they are saved.
	NotSaved func() error
	// Notes are lines shown under the header of home (the WSL lines).
	Notes []Words
	// Hints are the "Не працює" reasons of an extension. nil: none are shown.
	Hints func(ext *model.Extension) []Words
	// Write plans and carries out the actions of cards and the undo of the history of changes.
	// nil: cards offer no actions and the history is empty.
	Write *Writer

	// Answer records the user's answer about an item of the scan Load returned (every record of
	// it: refs point into apps) and judges the scan again in place: verdict.Session.Answer.
	// kind is store.AnswerMine ("Підтвердити") or store.AnswerKeep ("Лишити попри це"). nil
	// keeps answers nowhere.
	Answer func(apps []clients.AppResult, refs []verdict.Ref, kind string) error

	// AcceptUpdates takes the things at refs as they are now for the accepted state: the answer
	// to an ordinary update (verdict.Session.AcceptUpdates), for one thing or for all of them at
	// once, and judges the scan again in place. nil keeps no such answer: none is offered.
	AcceptUpdates func(apps []clients.AppResult, refs []verdict.Ref) error

	// Check checks the link the user pasted: what check.Run does, with lookups as the
	// settings on screen say. progress is told when
	// each stage starts. It runs off the interface's goroutine and stops when ctx is cancelled
	// (Esc); a result that arrives after that is dropped. The interface itself never goes online:
	// this seam is its one way to a check. nil: Enter in the link field does nothing.
	Check func(ctx context.Context, text string, lookups bool, progress func(check.Step)) (*check.Report, error)
	// Remember writes a finished check into the memory of checks. It is called when
	// the interface takes the result on its screen, never for a check cancelled with Esc, even one
	// whose answer was already on its way. nil: nothing is remembered (--demo).
	Remember func(*check.Report)
	// CheckExamples are links shown under the link field as examples (the demo's made-up links).
	CheckExamples []string

	// ScanDelay is how long discovery may take before the scan screen is shown (default
	// 0.3 s). Zero means the default.
	ScanDelay time.Duration
	// Demo identifies an inventory drawn from made-up data.
	Demo bool
}

// Depth is the colour depth the interface draws with.
type Depth uint8

// The colour depths. Rich paints its own dark background in every cell and is used only on a
// truecolor terminal: the palette downsampled to 256 colours looks wrong (the selection turns
// teal, the surfaces grey). Depth16 is the mode of every other colour terminal, 256 colours
// included: verdict and brand colours as foreground only, no background, the sidebar
// behind "│". None paints nothing.
const (
	DepthAuto Depth = iota
	DepthNone
	Depth16
	DepthRich
	// DepthTerminal takes the depth from the program's own detection of the terminal (truecolor
	// is rich, 256 and 16 colours are Depth16); until it arrives the interface draws with 16
	// colours.
	DepthTerminal
)

// depthOf is the depth a colour profile of the terminal allows, by the profile's name (the
// profile package is only an indirect dependency, through Bubble Tea).
func depthOf(profile string) Depth {
	switch profile {
	case "TrueColor":
		return DepthRich
	case "ANSI256", "ANSI":
		return Depth16
	}
	return DepthNone
}

// Words is a text worded at render time, so a language switch redraws it at once.
type Words func(loc i18n.Loc) string

// Text wraps a catalog message as Words.
func Text(m *i18n.Msg, args ...i18n.Args) Words {
	return func(loc i18n.Loc) string { return loc.T(m, args...) }
}

// Action is one action of an extension card.
type Action uint8

// The actions of a card, in display order.
const (
	ActionNarrow Action = iota + 1
	ActionTurnOff
	ActionTurnOn
	ActionRemove
)

// CardActions is what a card offers. The card itself drops every action for an app purrmit only
// shows and for an extension managed by an organization.
type CardActions struct {
	List []Action
	// CannotNarrow adds the line "Звузити доступ тут неможливо: …".
	CannotNarrow bool
	// Notes say why an action purrmit has for other records is not here (a team's file, a
	// folder other apps read, what came from the account, a plugin's uninstall).
	Notes []Words
}

// Writer is the interface's one way to change files. Its functions plan without
// writing; a Plan's Apply writes and runs off the interface's goroutine. internal/cli wires it to
// internal/actions; the demo's plans write nothing. Every error is a *WriteError.
type Writer struct {
	// Offer is what a card offers, read when the card opens and after each change.
	Offer func(app *clients.AppResult, ext *model.Extension) CardActions
	// TurnsOff reports whether purrmit has a way to turn the record off at all; it reads no
	// file. The advice of a thing worth a look depends on it.
	TurnsOff func(ext *model.Extension) bool
	// Prepare plans an action of a card other than ActionNarrow.
	Prepare func(app *clients.AppResult, ext *model.Extension, a Action) (*Plan, error)
	// Folders are the folders a server is given now, as its file writes them (`Зараз:` of
	// narrowing, and what the field offers).
	Folders func(app *clients.AppResult, ext *model.Extension) []string
	// Narrow plans narrowing a server to one folder, as the user typed it.
	Narrow func(app *clients.AppResult, ext *model.Extension, folder string) (*Plan, error)
	// History is the history of changes, oldest first (store.LoadHistory).
	History func() ([]store.HistoryRow, error)
	// Undo plans «Повернути» of a history row; replace is the answer «Замінити» to FailConflict.
	Undo func(id string, replace bool) (*Plan, error)
	// Back is what «Повернути» of a history row would leave in its app, found and checked like a
	// record of a scan but not judged; nil when that cannot be told or nothing comes back. A nil
	// Back (the demo): the record of the scan stands for it.
	Back func(row store.HistoryRow) *model.Extension
	// Demo is set when nothing is ever written: results say so.
	Demo bool
	// Install installs from a checked link. nil: a check offers no
	// «Поставити».
	Install *Installer
	// Skill adds and removes the agent skill. nil: the card `порада` and the
	// skill screen are not offered.
	Skill *SkillWriter
}

// SkillWriter is the interface's way to the agent skill `purrmit-check` (see
// internal/agentskill). Like the rest of Writer its functions plan without writing. The flow:
// Targets on a fresh scan when the screen opens; Add of the ticked rows, the plans written one
// after another like an install's (their rows share Install.ID, so the history undoes them
// together); «Прибрати» in settings plans Remove of an added row. «Оновити» of a stale row is
// Remove, a scan again, then Add of that app.
type SkillWriter struct {
	// Targets are the apps found on this computer with where each stands, read from apps: the
	// apps purrmit writes skills into first, then the rest.
	Targets func(apps []clients.AppResult) []SkillTarget
	// Prepare plans writing the skill into the ticked rows (SkillMissing only), one plan per app
	// in the order given. An app whose plan fails is in the result with its Err.
	Prepare func(ticked []SkillTarget) (*Install, error)
	// Remove plans «Прибрати» of the skill in one app (SkillAdded or SkillStale): the folder
	// moves into purrmit's store, «Повернути» in the history puts it back.
	Remove func(t SkillTarget) (*Plan, error)
}

// SkillState is where an app stands with the agent skill (agentskill.State).
type SkillState uint8

const (
	// SkillMissing: the app can take the skill: a tick, on by default.
	SkillMissing SkillState = iota + 1
	// SkillAdded: the app has the skill of this release.
	SkillAdded
	// SkillStale: the app has the skill of an earlier release: «Оновити».
	SkillStale
	// SkillOccupied: a folder of the name holds other files, the user's own: not touched.
	SkillOccupied
	// SkillAccountOnly: the app adds skills only inside itself (Claude Desktop).
	SkillAccountOnly
	// SkillNotYet: purrmit cannot add skills to this app yet.
	SkillNotYet
)

// SkillTarget is one app row of the skill screen.
type SkillTarget struct {
	App   model.ClientID
	State SkillState
	// Record is the installed folder's record (SkillAdded, SkillStale, SkillOccupied).
	Record *model.Extension
}

// Installer is the interface's way to install what a check read. Like
// the rest of Writer its functions plan without writing; each app's Plan writes. The flow: Offer
// when the result is on screen (step 1); Folder when the user types a folder; a scan again
// (Model.refresh), then Targets on that scan (step 2); the key step when Offer.Keys asks for one
// and a ticked app keeps it in its file; Prepare, then the plans written one after another;
// «Скасувати встановлення» plans Writer.Undo of every row Rows returns.
type Installer struct {
	// Offer is what step 1 offers for a finished check.
	Offer func(r *check.Report) InstallOffer
	// Folder checks a folder the user typed for a server of the reference (the rules of
	// narrowing: an existing folder, "~" for the home folder) and returns it as the entry will
	// hold it. A folder that is not there is FailNoFolder with Path as typed.
	Folder func(typed string) (string, error)
	// Targets is where every app on this computer stands for the thing checked with the answers
	// of step 1 (c: the folder; no values), read from apps, a scan made when step 2 opens:
	// the apps purrmit installs into first, in their order, then the apps it only shows.
	// Apps not on this computer are left out. The install is bound to these rows: when one reads
	// otherwise in the scan before a write, that app is not written.
	Targets func(r *check.Report, c InstallChoice, apps []clients.AppResult) []InstallTarget
	// Prepare plans the install into the ticked targets, one plan per app in the order given.
	// An app whose plan fails is in the result with its Err; the others are planned. An
	// error of the whole is FailKeyChars (a typed value with a control character or a line break)
	// or FailOther.
	Prepare func(r *check.Report, c InstallChoice, ticked []InstallTarget) (*Install, error)
	// Rows are the history rows of install id still done, newest first: what «Скасувати
	// встановлення» plans Writer.Undo of (FailConflict asks «Прибрати все одно?» and plans
	// it again with replace).
	Rows func(id string) ([]store.HistoryRow, error)
}

// InstallOffer is what step 1 of an install offers.
type InstallOffer struct {
	// Not is why nothing is installed (check.Report.Installable); zero offers «Поставити».
	Not check.NotInstallable
	// Name is the name the thing is installed under where it is free.
	Name string
	// Folders says how step 1 asks about folders.
	Folders FolderAsk
	// Keys are the variables the key step asks for: secret ones in a masked field, required
	// plain ones in a plain field. Never a value.
	Keys []check.Key
	// Unread names the files of a skill that were not read and are written with it, pictures and
	// fonts aside (present.InstallUnread): the "Allow?" screen says so. "" when there are none.
	Unread string
	// Previous is the text a check of the release before a fresh one is started with (the release is
	// checked before it can be installed); "" when the release is not fresh or the registry named no
	// release before it.
	Previous string
}

// FolderAsk is how step 1 asks about folders (install.FolderChoice).
type FolderAsk uint8

const (
	// FolderAskNone: «Поставити» / «Не ставити».
	FolderAskNone FolderAsk = iota
	// FolderAskOneOrHome: «Дозволити тільки одну папку» / «Дозволити всю домашню папку» / «Не ставити».
	FolderAskOneOrHome
	// FolderAskRequired: «Вибрати папку» / «Не ставити»: the server takes its folder through a flag.
	FolderAskRequired
)

// InstallState is where an app stands before an install (install.State).
type InstallState uint8

const (
	// InstallCan: the app does not have it; it can be ticked.
	InstallCan InstallState = iota + 1
	// InstallSame: the same release (or the same files) is there: «уже стоїть», not tickable.
	InstallSame
	// InstallReplace: another release, or an unpinned launch, of the package: ticking it replaces
	// the release (Was).
	InstallReplace
	// InstallOccupied: a skill folder of the name holds other files: not tickable.
	InstallOccupied
	// InstallNoSkills: the app takes no skills from purrmit: «Скіли сюди я не ставлю.»
	InstallNoSkills
	// InstallReadOnly: purrmit only shows this app: «сюди я ще не вмію ставити».
	InstallReadOnly
	// InstallOtherSource: the app has the package in an entry that takes it from another source
	// or steers how it starts: purrmit does not change it.
	InstallOtherSource
	// InstallOddForm: the app has another release of the package written in a way purrmit cannot
	// set the release of: not changed.
	InstallOddForm
)

// InstallTarget is one row of step 2.
type InstallTarget struct {
	App   model.ClientID
	State InstallState
	// Was is the release InstallReplace replaces; "" for an unpinned launch.
	Was string
	// Name is the name the thing gets in this app (InstallCan, InstallReplace); it differs from
	// InstallOffer.Name when another thing holds that name.
	Name string
	// Record is the installed record the state is about (InstallSame: «Відкрити його картку»;
	// InstallReplace, InstallOccupied, InstallOtherSource, InstallOddForm); nil otherwise. It
	// points into the apps Targets was given.
	Record *model.Extension
	// Off: the record is turned off in the app itself (InstallSame: «уже стоїть, вимкнений»).
	Off bool
	// Fail is set when the app's file cannot take the install as it is (a file that does not parse,
	// a link, a held file): the row says why and cannot be ticked.
	Fail *WriteError
}

// Tickable reports whether the row can be ticked.
func (t InstallTarget) Tickable() bool {
	return (t.State == InstallCan || t.State == InstallReplace) && t.Fail == nil
}

// InstallChoice is what the user answered before the install is planned.
type InstallChoice struct {
	// ID is "" for a new install, or the Install.ID of the install an app is retried for
	// («Спробувати ще для …»), so «Скасувати встановлення» undoes it with the rest.
	ID string
	// Folder is the folder Installer.Folder returned; "" with Home false: no folder argument.
	Folder string
	// Home gives the server the whole home folder.
	Home bool
	// Values are the values typed in the key step, by variable name; a missing or empty one is
	// not written («Поставити без ключа»). They live only in the key screen and the plans made
	// from them.
	Values map[string]string
}

// Install is a planned install: one plan per app.
type Install struct {
	// ID ties the history rows of the install together.
	ID   string
	Apps []InstallApp
}

// InstallApp is the plan of one app.
type InstallApp struct {
	App model.ClientID
	// Name is the name the thing gets there.
	Name string
	// Plan writes it; nil when Err is set.
	Plan *Plan
	// Err is why this app cannot be planned (*WriteError).
	Err error
}

// Plan is one prepared change: verified, nothing written yet.
type Plan struct {
	// How is the way of the change (store.HowSwitch, HowTakeOut, HowMove, HowRule, HowArgs): an
	// entry taken out of its file or a folder moved is asked about first.
	How string
	// Team is set when the file written lies in a project's folder and is not the user's own:
	// the card warns that the team may see the change.
	Team bool
	// Wider (narrowing) is set when the folder is not inside the folders the server has now.
	Wider bool
	// Restart is the app to restart for it to see the change; "" for none.
	Restart model.ClientID
	// RestartToSee: the change wrote no settings file, only folders the app reads (a skill), so
	// the app cannot write its old settings over it; the restart line says only to restart.
	RestartToSee bool
	// AlreadyBack (an undo): what the change did is gone already, so the undo writes nothing and
	// only marks the row undone; the history says «Вже прибрано.» or «Вже як було.».
	AlreadyBack bool
	// Apply writes the change. nil writes nothing (the demo).
	Apply func() error
	// Seen holds, by record ID, what the records the change acts on looked like before it
	// (verdict.Fingerprint): after the write Input.Acknowledge remembers the change as seen.
	// It is read once the write is through, so Apply may fill it in.
	Seen map[string]map[string]string
	// Added finds, in the scan that follows the write, the records the change added (an
	// install): they are remembered as seen too, as a nil entry of Seen. nil: none.
	Added func(apps []clients.AppResult) []string
}

// WriteFail is what went wrong, by what the user is told.
type WriteFail uint8

// The failures of planning and writing.
const (
	FailOther WriteFail = iota
	// FailChanged: the file changed between reading and writing; nothing written. «Спробувати ще».
	FailChanged
	// FailProtected: the file is read-only; Path names it.
	FailProtected
	// FailLink: the settings file is a link to another place; purrmit does not write there.
	FailLink
	// FailUnsafe: the change could not be made without touching the rest of the file.
	FailUnsafe
	// FailGone: the entry is not in its file any more (changed since the scan).
	FailGone
	// FailNoFile: the settings file a copy goes back into is gone.
	FailNoFile
	// FailConflict: the entry changed since purrmit left it, or a new one took its name; «Замінити»
	// (Undo with replace) puts the copy over it.
	FailConflict
	// FailBlocked: a new entry is where the copy goes back and replacing cannot be done (a TOML
	// table, a hook's program back with other handlers, a folder of the same name): the user takes
	// the new one out first.
	FailBlocked
	// FailNoFolder: the folder to narrow to does not exist (Path is it as typed).
	FailNoFolder
	// FailSame: the server already sees only that folder; nothing to write.
	FailSame
	// FailUndone: the change was undone already.
	FailUndone
	// FailHistory: the history of changes cannot be read.
	FailHistory
	// FailBusy: another window of purrmit is writing a change; nothing written. «Спробувати ще».
	FailBusy
	// FailNoCopy: the copy a history row needs is gone or cannot be read; the row cannot be put back.
	FailNoCopy
	// FailHeld: the system refused the write of a file that is not read-only (another program
	// holds it, or no rights); nothing written, Path names it. «Спробувати ще».
	FailHeld
	// FailKeyChars: a value typed in the key step holds a control character or a line break;
	// nothing planned.
	FailKeyChars
	// FailExists: a folder of the skill's name is there already: the user takes it out first.
	FailExists
	// FailCmdChars: the app starts the server through `cmd /c` and an argument (the folder) holds
	// a character Windows reads itself; nothing planned for that app.
	FailCmdChars
	// FailMoved: the app's row reads otherwise than in step 2: nothing written there; the
	// install starts again.
	FailMoved
	// FailJail: this run is jailed to a test folder (PURRMIT_WRITE_JAIL) and the file is outside
	// it; nothing written (the raw error is never shown).
	FailJail
)

// WriteError is the error of every function of Writer.
type WriteError struct {
	Fail WriteFail
	// Path is the file (FailProtected, FailHeld) or the folder (FailNoFolder), as the user reads it.
	Path string
	// Replaces (FailConflict): the undo would also take away what the user changed since, not
	// only what purrmit wrote.
	Replaces bool
	// Err is the cause, for tests and logs; never shown.
	Err error
}

func (e *WriteError) Error() string {
	if e.Err != nil {
		return e.Err.Error()
	}
	return "tui: write failed"
}

func (e *WriteError) Unwrap() error { return e.Err }

// failOf is the failure an error of a Writer stands for (FailOther for any other error).
func failOf(err error) (WriteFail, string) {
	if errors.Is(err, env.ErrOutsideJail) {
		return FailJail, ""
	}
	var we *WriteError
	if errors.As(err, &we) {
		return we.Fail, we.Path
	}
	return FailOther, ""
}
