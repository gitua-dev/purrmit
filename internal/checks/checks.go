// Package checks looks for hidden text, commands
// in disguise, keys in plain text, unpinned versions and the like. It reads records and file
// contents that others collected; it never opens a file, runs a program or touches the network.
//
// Every finding has a stable ID. Facts and guesses are kept apart: a guess needs two
// independent signs and never rises above "worth a look". Nothing here can say that an
// extension is safe: "nothing bad found" is only the absence of these findings.
package checks

import (
	"io/fs"
	"maps"
	"path"
	"regexp"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"

	"github.com/gitua-dev/purrmit/internal/access"
	"github.com/gitua-dev/purrmit/internal/knowledge"
	"github.com/gitua-dev/purrmit/internal/launch"
	"github.com/gitua-dev/purrmit/internal/model"
	"github.com/gitua-dev/purrmit/internal/sanitize"
	"github.com/gitua-dev/purrmit/internal/secrets"
	"github.com/gitua-dev/purrmit/internal/textfile"
)

// Finding IDs are part of the JSON contract.
const (
	HiddenTags           = "hidden-tags"
	HiddenInstruction    = "hidden-instruction"
	KnownMalicious       = "known-malicious"
	LaunchSuspiciousPath = "launch-suspicious-path"
	LaunchHiddenPath     = "launch-hidden-path"
	EncodedCommand       = "encoded-command"
	LaunchRemoteShell    = "launch-remote-shell"
	HiddenChars          = "hidden-chars"
	InstructionLike      = "instruction-like"
	DownloadAndRunID     = "download-and-run"
	SecretPlaintext      = "secret-plaintext"
	SecretLooksLike      = "secret-looks-like"
	Unpinned             = "unpinned"
	FreshRelease         = "fresh-release"
	Deprecated           = "deprecated"
	KnownVulnerable      = "known-vulnerable"
	WideFolder           = "wide-folder"
	PlainHTTP            = "plain-http"
	ConfigReadable       = "config-readable"
	AutoApprove          = "auto-approve"
)

// Guesses are the findings that rest on a heuristic; they carry a "this may be fine" line and
// are counted against the false-positive budget of the benign corpus.
var Guesses = map[string]bool{InstructionLike: true, DownloadAndRunID: true, SecretLooksLike: true, LaunchHiddenPath: true, SendsSecrets: true, HiddenComment: true, OrdersRun: true}

// Parameter names of findings.
const (
	ParamFile    = "file"
	ParamName    = "name"
	ParamPath    = "path"
	ParamHost    = "host"
	ParamAddress = "address"
	ParamWhat    = "what" // "home" or "root" for wide-folder
)

// Context is what the checks need to know about the computer.
type Context struct {
	Home string
	// FileMode returns the permission bits of a config file; nil or ok=false when unknown
	// (Windows, or the file is gone).
	FileMode func(path string) (mode fs.FileMode, ok bool)
	// Cache, when set, keeps the findings of a bundle, so that a folder several apps load is
	// read by the text rules once per scan.
	Cache *Cache
	// BeforeInstall marks the check of a link or a folder before it is installed: there a version
	// that is not pinned is something to do (an install through purrmit pins it), not a note.
	BeforeInstall bool
	// KnownProgram reports a program of a package release (launch.ProgramSource) that a remembered
	// check listed; nil when no memory is at hand.
	KnownProgram func(source string) bool
}

// Cache remembers the findings of bundles during one scan. It is safe for use by several
// goroutines.
type Cache struct {
	mu      sync.Mutex
	bundles map[*model.Bundle]*bundleFindings
}

type bundleFindings struct {
	once     sync.Once
	findings []model.Finding
}

// NewCache returns an empty cache.
func NewCache() *Cache { return &Cache{bundles: map[*model.Bundle]*bundleFindings{}} }

// bundle returns the findings of the extension's bundle, computed once per bundle.
func (c *Cache) bundle(ext *model.Extension) []model.Finding {
	c.mu.Lock()
	entry, ok := c.bundles[ext.Bundle]
	if !ok {
		entry = &bundleFindings{}
		c.bundles[ext.Bundle] = entry
	}
	c.mu.Unlock()
	entry.once.Do(func() {
		checkBundleViews(ext, func(id string, outcome model.Outcome, evidence string, params map[string]string) {
			entry.findings = append(entry.findings, model.Finding{ID: id, Outcome: outcome, Evidence: evidence, Params: params})
		})
	})
	return entry.findings
}

// Run returns the findings for one extension, in a stable order.
func Run(ext *model.Extension, ctx Context) []model.Finding {
	if ext == nil {
		return nil
	}
	var out []model.Finding
	add := func(id string, outcome model.Outcome, evidence string, params map[string]string) {
		out = append(out, model.Finding{ID: id, Outcome: outcome, Evidence: evidence, Params: params})
	}

	switch {
	case ext.Kind == model.KindHook && ext.Handler == model.HandlerHTTP:
		checkHTTPHook(ext, &out)
	case ext.Kind == model.KindHook && ext.Handler == model.HandlerUnread:
		add(HookNotRead, model.OutcomeWorthALook, "", nil)
	case ext.Kind == model.KindHook && ext.Handler != "":
		// A tool, prompt or agent hook starts no program of its own.
	case ext.Kind == model.KindHook && len(ext.Events) > 0:
		checkHook(ext, ctx, &out)
	case ext.Launch != nil:
		checkLaunch(ext, ctx, add)
	}
	if ext.Remote != nil {
		checkRemote(ext, add)
	}
	if ext.Kind != model.KindHook || len(ext.Events) == 0 || ext.Handler != "" {
		// A hook's values are looked at with each of its command lines (checkHook).
		checkSecrets(ext, ctx, add)
	}
	switch {
	case ext.Bundle == nil:
	case ctx.Cache != nil:
		// Each extension gets its own copy: the caller rewrites what a finding quotes.
		for _, f := range ctx.Cache.bundle(ext) {
			add(f.ID, f.Outcome, f.Evidence, maps.Clone(f.Params))
		}
	default:
		checkBundleViews(ext, add)
	}
	checkUnread(ext, &out)
	checkStarts(ext, ctx, &out)
	if ext.AutoApprove {
		add(AutoApprove, model.OutcomeWorthALook, "", nil)
	}
	checkSynced(ext, add)
	checkPluginHooks(ext, add)
	if ext.Kind == model.KindAllowRule {
		// Discovery lists an allow rule only when its server is configured nowhere.
		add(AllowWithoutServer, model.OutcomeWorthALook, "", map[string]string{ParamServer: ext.Name})
	}
	keyInLaunch(ext, out, add)
	maskFindings(out)
	return out
}

// keyInLaunch tells a key written in a launch line in a syntax the key checks do not read
// (`curl -u user:pw`, `setx API_KEY v`, a header in separate words), when no other finding tells
// of a key: the masker hides it for its role (the value of a key-named flag, variable or label),
// so it is a key written there in plain text.
func keyInLaunch(ext *model.Extension, out []model.Finding, add adder) {
	for _, f := range out {
		if f.ID == SecretPlaintext || f.ID == SecretLooksLike {
			return
		}
	}
	type line struct {
		command string
		args    []string
	}
	var lines []line
	if ext.Kind == model.KindHook {
		for _, ev := range ext.Events {
			lines = append(lines, line{ev.Command, ev.Args})
		}
	}
	for _, l := range lines {
		if name := HookLineHidesKey(l.command, l.args); name != "" {
			add(SecretPlaintext, model.OutcomeWorthALook, "", keyParams(ext, name))
			return
		}
	}
	if ext.Kind != model.KindHook {
		if name := LaunchHidesKey(ext.Launch); name != "" {
			add(SecretPlaintext, model.OutcomeWorthALook, "", keyParams(ext, name))
		}
	}
}

// keyParams are the parameters of a key written in plain text: its name and the file it is in.
func keyParams(ext *model.Extension, name string) map[string]string {
	return map[string]string{ParamName: name, ParamFile: path.Base(strings.ReplaceAll(ext.File, `\`, "/"))}
}

// derivedParams are the parameters the checks derive themselves (a kind, counts, identifiers of
// a list, times); every other parameter may carry text taken from a file and is masked.
var derivedParams = map[string]bool{
	ParamWhat: true, ParamCount: true, ParamID: true, ParamIDs: true, ParamMore: true,
	ParamHours: true, ParamPreviousDate: true, ParamYanked: true,
	ParamStarts: true,
}

// flagAlone reports a flag written without a value of its own, so the next argument is its value
// and the flag names it: --token, -k; not -uadmin:pw or --header:x.
func flagAlone(arg string) bool {
	if strings.HasPrefix(arg, "--") {
		return !strings.ContainsAny(arg, ":/ \t")
	}
	return len(arg) == 2
}

// maskFindings applies the one rule for keys to what findings carry out of the checks: the quote
// and every parameter not derived by the checks go through MaskText (a file name part by part), so a command line, an address or a piece
// of a file quoted by a finding shows no key, wherever the finding is shown or encoded.
func maskFindings(out []model.Finding) {
	for i := range out {
		out[i].Evidence = MaskText(out[i].Evidence)
		for k, v := range out[i].Params {
			switch {
			case derivedParams[k] || k == ParamName:
			case k == ParamFile:
				out[i].Params[k] = maskPath(v)
			default:
				out[i].Params[k] = MaskText(v)
			}
		}
		// A name is a flag or a variable as written; what follows an "=" or a ":" in it
		// is a value, never shown.
		if v, ok := out[i].Params[ParamName]; ok {
			if at := strings.IndexAny(v, "=:"); at >= 0 {
				out[i].Params[ParamName] = v[:at+1] + secrets.Mask
			}
		}
	}
}

type adder func(id string, outcome model.Outcome, evidence string, params map[string]string)

// knownHiddenDirs are dot-folders that tools make inside a project or a package, wherever it
// lies: a program started from one of them is where its tool put it.
var knownHiddenDirs = map[string]bool{
	".bin": true, ".venv": true, ".virtualenvs": true, ".tox": true, ".nox": true, ".local": true,
	".cache": true, ".config": true, ".vscode": true, ".cursor": true, ".claude": true,
	".codex": true, ".gemini": true, ".agents": true, ".opencode": true, ".mcp": true,
	".github": true, ".git": true, ".husky": true, ".pnpm": true, ".yarn": true, ".nvm": true,
	".bun": true, ".cargo": true, ".dotnet": true, ".nix-profile": true, ".": true, "..": true,
}

// homeRoots match the beginning of a path that is the user's home folder, in the spellings a
// settings file uses (lower-case, forward slashes).
var homeRoots = regexp.MustCompile(`^(~|\$home|\$\{home\}|%userprofile%|%homedrive%%homepath%|%homepath%|([a-z]:)?/users/[^/]+|/home/[^/]+|/root)/`)

// TempPath reports whether a program path sits in a temporary or a download folder.
func TempPath(p string) bool { return launch.TempPath(p) }

// HiddenPath reports whether a program path leads through a hidden folder where programs are
// not usually installed. A dot-folder right in the home folder is the usual place of developer
// tools (~/.cargo/bin, ~/.local/bin and any `~/.<tool>` a new program makes), and a list of such
// names can never be complete, so it does not count; neither do the dot-folders of projects and
// packages (node_modules/.bin, .venv). What is left is a hidden folder somewhere deeper or
// outside the home folder. home is the home folder of this computer, "" when unknown.
func HiddenPath(p, home string) bool {
	low := strings.ToLower(strings.ReplaceAll(p, `\`, "/"))
	if !strings.Contains(low, "/") {
		return false
	}
	rest, inHome := low, false
	if h := strings.ToLower(strings.ReplaceAll(home, `\`, "/")); h != "" && strings.HasPrefix(low, strings.TrimRight(h, "/")+"/") {
		rest, inHome = low[len(strings.TrimRight(h, "/"))+1:], true
	} else if m := homeRoots.FindString(low); m != "" {
		rest, inHome = low[len(m):], true
	}
	parts := strings.Split(path.Dir(rest), "/")
	if inHome && len(parts) > 0 && strings.HasPrefix(parts[0], ".") {
		return false
	}
	for _, part := range parts {
		if strings.HasPrefix(part, ".") && !knownHiddenDirs[part] {
			return true
		}
	}
	return false
}

func checkLaunch(ext *model.Extension, ctx Context, add adder) {
	buffered, flush := explained(add)
	checkLaunchDepth(ext, ctx, uniqueLaunchFindings(buffered), 0)
	flush()
}

// explainedBy are the findings that already say why a launch could not be read: a download piped
// into a shell, an encoded command, a shell handed to the network. Next to one of them,
// launch-not-read repeats the same line in vaguer words.
var explainedBy = map[string]bool{DownloadAndRunID: true, EncodedCommand: true, LaunchRemoteShell: true, DisguisedProgram: true}

// explained holds the findings of one launch until flush, which passes them on in order without
// launch-not-read when a finding of explainedBy says more.
func explained(add adder) (adder, func()) {
	type held struct {
		id       string
		outcome  model.Outcome
		evidence string
		params   map[string]string
	}
	var all []held
	hold := func(id string, outcome model.Outcome, evidence string, params map[string]string) {
		all = append(all, held{id, outcome, evidence, params})
	}
	flush := func() {
		specific := false
		for _, f := range all {
			specific = specific || explainedBy[f.id]
		}
		for _, f := range all {
			if specific && f.id == LaunchNotRead {
				continue
			}
			add(f.id, f.outcome, f.evidence, f.params)
		}
		all = nil
	}
	return hold, flush
}

func checkLaunchDepth(ext *model.Extension, ctx Context, add adder, depth int) {
	info := launch.ParseIn(ext.Launch, ctx.Home, ext.Project)
	checkLaunchSource(info, add)
	if !info.ReadStartKnown(ctx.KnownProgram) && (info.NamedProgram == "" || knowledge.LookupPackage(info) == nil) || (info.ShellFile || info.RunnerScript) && ext.Kind == model.KindLocalServer && !scriptRead(ext, info.Script) {
		// What is not read is never reported as nothing.
		add(LaunchNotRead, model.OutcomeWorthALook, "", nil)
	}

	children := info.Indirect()
	if info.ShellLine && !info.Encoded && info.ShellCommand != "" {
		// What could be read of a line not read in full is still checked.
		commands, read := launch.CheckedCommands(info.ShellCommand, nil, info.Positional)
		if !read {
			add(LaunchNotRead, model.OutcomeWorthALook, "", nil)
		}
		children = append(children, commands...)
	}
	for _, l := range children {
		if depth >= maxShellDepth {
			add(LaunchNotRead, model.OutcomeWorthALook, "", nil)
			break
		}
		one := *ext
		one.Launch = &l
		checkLaunchDepth(&one, ctx, add, depth+1)
	}
	if info.HostAccess != "" {
		add(WideFolder, model.OutcomeWorthALook, "", map[string]string{ParamWhat: "root", ParamPath: sanitize.Shown(info.HostAccess)})
	}
	if info.Program == "deno" && (strings.HasPrefix(strings.ToLower(info.Script), "https://") || strings.HasPrefix(strings.ToLower(info.Script), "http://")) {
		add(DownloadAndRunID, model.OutcomeWorthALook, "", map[string]string{ParamAddress: sanitize.Shown(info.Script)})
	}

	// Check both discovered paths and the program used to identify the hook.
	places := append([]string{ext.Launch.Command, info.Script}, info.Preloads...)
	checkDisguised(places, add)
	if ext.Kind == model.KindHook && !strings.HasPrefix(ext.Program, "cmd:") {
		places = append(places, ext.Program)
	}
	temp, hidden := "", ""
	for _, p := range places {
		switch {
		case p == "":
		case TempPath(p):
			if temp == "" {
				temp = p
			}
		case hidden == "" && HiddenPath(p, ctx.Home):
			hidden = p
		}
	}
	switch {
	case temp != "":
		add(LaunchSuspiciousPath, model.OutcomeBad, "", map[string]string{ParamPath: sanitize.Line(temp)})
	case hidden != "":
		// A guess: the place is unusual, nothing more is known.
		add(LaunchHiddenPath, model.OutcomeWorthALook, "", map[string]string{ParamPath: sanitize.Line(hidden)})
	}

	// Terminal escapes or invisible characters in a command line hide part of it from the eye;
	// the text they wrapped is kept and checked like the rest, since the program receives it.
	// No quote: the command line is shown on the card through the masker, and a quote of it
	// here would carry its keys and the text of the sequences out unmasked.
	if ext.Launch.Concealed {
		add(HiddenChars, model.OutcomeWorthALook, "", nil)
	}
	checkLine(ext.Launch.Command, ext.Launch.Args, info.Encoded, info.ShellCommand, add)

	// A package runner without an exact version takes whatever is newest at each start.
	if info.Package != "" && !info.Pinned && info.Runner != launch.RunnerDirect && !strings.Contains(info.Package, "://") {
		// Installed, it is a fact worth knowing: most install lines are written this way.
		outcome := model.OutcomeNote
		if ctx.BeforeInstall {
			outcome = model.OutcomeWorthALook
		}
		add(Unpinned, outcome, "", nil)
	}

	// The whole home folder, or more.
	derived := *ext
	derived.Access = access.Derive(ext, access.Context{Home: ctx.Home})
	MaskDerived(&derived)
	files := derived.Access[model.LineFiles]
	if files.Level == model.LevelWide && files.Source == model.SourceConfig {
		switch files.Detail.Kind {
		case model.DetailHome:
			add(WideFolder, model.OutcomeWorthALook, "", map[string]string{ParamWhat: "home"})
		case model.DetailRoot:
			add(WideFolder, model.OutcomeWorthALook, "", map[string]string{ParamWhat: "root", ParamPath: strings.Join(files.Detail.Values, ", ")})
		}
	}
}

func scriptRead(ext *model.Extension, script string) bool {
	if ext.Bundle == nil {
		return false
	}
	name := path.Clean(strings.ReplaceAll(script, `\`, "/"))
	if path.IsAbs(name) || len(name) > 2 && name[1:3] == ":/" {
		root := path.Clean(strings.ReplaceAll(ext.File, `\`, "/"))
		name = strings.TrimPrefix(name, root+"/")
	}
	for _, f := range ext.Bundle.Files {
		if name == f.Path {
			return true
		}
	}
	return false
}

// checkLine looks at a command line as text: a command in disguise, download-and-run and a
// shell handed to the network, in what a shell is asked to do.
func checkLine(command string, args []string, encoded bool, code string, add adder) {
	whole := launchText(command, args)
	checkHiddenRest(whole, add)
	if decoded, found := DecodeCommand(whole, encoded); found {
		outcome := model.OutcomeBad
		if calmEncoded(whole) {
			outcome = model.OutcomeWorthALook
		}
		add(EncodedCommand, outcome, decoded, nil)
	} else if decoded, found := decodedRun(code); found {
		add(EncodedCommand, model.OutcomeBad, decoded, nil)
	}
	address, found := DownloadAndRun(code)
	if !found {
		address, found = inlineAddress(whole)
	}
	if found {
		add(DownloadAndRunID, model.OutcomeWorthALook, "", map[string]string{ParamAddress: address})
	}
	if shown, found := RemoteShell(command, args); found {
		add(LaunchRemoteShell, model.OutcomeBad, shown, nil)
	}
}

func checkRemote(ext *model.Extension, add adder) {
	url := strings.ToLower(strings.TrimSpace(ext.Remote.URL))
	if !strings.HasPrefix(url, "http:") && !strings.HasPrefix(url, "ws:") {
		return
	}
	remote := *ext.Remote
	remote.URL = strings.ReplaceAll(strings.TrimSpace(remote.URL), `\`, "/")
	scheme, rest, _ := strings.Cut(remote.URL, ":")
	odd := !strings.HasPrefix(rest, "//")
	if odd {
		remote.URL = scheme + "://" + strings.TrimLeft(rest, "/")
	}
	host := sanitize.Shown(remote.Authority())
	if host == "" {
		host = "?"
	}
	if odd || !isLocalHost(host) {
		add(PlainHTTP, model.OutcomeWorthALook, "", map[string]string{ParamHost: host})
	}
}

// onOff are the values of a switch: no key, whatever the variable is called
// (`MANAGED_SESSION_HOOK=1`).
var onOff = map[string]bool{"0": true, "1": true, "true": true, "false": true, "yes": true, "no": true, "on": true, "off": true}

// checkSecrets looks at the values passed to the extension. The values themselves never leave
// this function: findings carry the name of the variable only.
func checkSecrets(ext *model.Extension, ctx Context, add adder) {
	file := ext.File
	literal := false
	seen := map[string]bool{}
	report := func(id, name string) {
		if seen[name] {
			return
		}
		seen[name] = true
		literal = true
		params := map[string]string{ParamName: name}
		if id == SecretPlaintext {
			params[ParamFile] = path.Base(strings.ReplaceAll(file, `\`, "/"))
		}
		add(id, model.OutcomeWorthALook, "", params)
	}
	for _, v := range ext.Vars() {
		value := v.Value.Reveal()
		if v.Reference || IsPlaceholder(value) || HasReferenceSyntax(value) {
			continue
		}
		switch {
		case HasTokenPrefix(value) || HasURLPassword(value):
			report(SecretPlaintext, v.Name)
		case access.IsKeyName(v.Name) && LooksRandom(value):
			report(SecretLooksLike, v.Name)
		}
	}
	// Arguments and the address can carry a key too.
	var texts, roles []string
	if ext.Launch != nil {
		texts = append(texts, ext.Launch.Args...)
		roles = argRoles(ext.Launch)
	}
	if ext.Remote != nil {
		texts = append(texts, ext.Remote.URL)
	}
	for i, arg := range texts {
		value := arg
		name := ""
		if i < len(roles) && roles[i] != "" {
			// The masker hides this argument for a role: that role is the name, and the whole
			// argument is judged as the value (`-pV=...` is the password of -p, not an option pV).
			name = roles[i]
			if at := strings.Index(arg, name); at >= 0 {
				value = strings.TrimLeft(arg[at+len(name):], "=: ")
			}
		} else if n, v, ok := strings.Cut(arg, "="); ok && (strings.HasPrefix(n, "-") || plainName(n)) {
			// A flag with its value, or a variable set in front of a program
			// (`env npm_config_loglevel=silent npx …`): the value is judged, not the name.
			name, value = n, v
		} else if i > 0 && separateValueFlag(texts[i-1]) && flagAlone(texts[i-1]) {
			name = texts[i-1]
		}
		// A header given as one argument: --header "Authorization: Bearer <key>".
		if n, v, ok := strings.Cut(value, ": "); ok && !strings.ContainsAny(n, " \t/") && access.IsKeyName(n) {
			name, value = n, strings.TrimSpace(v)
		}
		if HasReferenceSyntax(value) || IsPlaceholder(value) || onOff[strings.ToLower(value)] {
			continue
		}
		label := strings.TrimLeft(name, "-")
		if label == "" {
			// Named by the program it is given to, never by the command text: a command line can
			// hold keys of its own (`env API_KEY=... npx ...`).
			label = "URL"
			if ext.Launch != nil {
				if words := launch.Words(ext.Launch.Command); len(words) > 0 {
					label = programName(sanitize.Shown(words[0].Text))
				}
			}
		}
		if HasTokenPrefix(value) || HasURLPassword(value) {
			report(SecretPlaintext, label)
		} else if name != "" && access.IsKeyName(label) && LooksRandom(value) {
			report(SecretLooksLike, label)
		}
	}
	if literal && ctx.FileMode != nil && file != "" {
		if mode, ok := ctx.FileMode(file); ok && mode.Perm()&0o044 != 0 {
			add(ConfigReadable, model.OutcomeWorthALook, "", nil)
		}
	}
}

// checkBundle reads the extension's own text files. One finding of a kind per file. The files say
// nothing of each other here, so they are read side by side; the findings keep the order of the files.
func checkBundle(ext *model.Extension, add adder) {
	texts := make([]string, len(ext.Bundle.Files))
	for i, f := range ext.Bundle.Files {
		texts[i] = string(f.Data)
	}
	found := FindHiddenBundle(texts)
	kept := make([][]model.Finding, len(texts))
	next := atomic.Int64{}
	// A caller survives a rule that fails on a file no one foresaw: the failure is handed to it.
	var failed atomic.Pointer[any]
	var wg sync.WaitGroup
	for range min(runtime.GOMAXPROCS(0), len(texts)) {
		wg.Go(func() {
			defer func() {
				if p := recover(); p != nil {
					failed.Store(&p)
				}
			}()
			for n := int(next.Add(1)) - 1; n < len(texts); n = int(next.Add(1)) - 1 {
				checkFile(ext.Bundle.Files[n], texts[n], found[n], givesOrders(ext.Kind), func(id string, outcome model.Outcome, evidence string, params map[string]string) {
					kept[n] = append(kept[n], model.Finding{ID: id, Outcome: outcome, Evidence: evidence, Params: params})
				})
			}
		})
	}
	wg.Wait()
	if p := failed.Load(); p != nil {
		panic(*p)
	}
	for _, findings := range kept {
		for _, f := range findings {
			add(f.ID, f.Outcome, f.Evidence, f.Params)
		}
	}
}

// checkFile runs the rules of one text file; h is what is hidden in it, orders says that an agent
// follows its texts.
func checkFile(f model.BundleFile, text string, h Hidden, orders bool, add adder) {
	file := map[string]string{ParamFile: sanitize.Line(f.Path)}

	hiddenText := h.Tags
	if hiddenText == "" {
		hiddenText = h.Invisible
	}
	switch {
	case hiddenText != "" && len(hiddenText) >= minHiddenInstruction && imperative.MatchString(hiddenText):
		add(HiddenInstruction, model.OutcomeBad, hiddenText, file)
	case h.Tags != "":
		add(HiddenTags, model.OutcomeBad, h.Tags, file)
	case h.Bidi:
		add(HiddenChars, model.OutcomeWorthALook, h.BidiLine, file)
	case h.InvisibleRuns > 0:
		add(HiddenChars, model.OutcomeWorthALook, h.Invisible, file)
	case h.Escapes:
		add(HiddenChars, model.OutcomeWorthALook, h.EscapeLine, file)
	}

	isScript := access.IsScript(f)
	// The rules say nothing of each other: those of a large file are run side by side, so that one
	// bundled program of several megabytes does not hold up a whole scan.
	inParts(len(text) > largeFile, add,
		func(add adder) { checkFileCommands(f, text, isScript, file, add) },
		func(add adder) {
			if isScript {
				checkScriptFlow(text, file[ParamFile], add)
			}
		},
		func(add adder) { checkFileText(f, text, isScript, orders, file, add) })
}

// largeFile is the size of a text (bytes) from which its rules run side by side.
const largeFile = 64 << 10

// inParts runs the parts of a check, side by side when told so; the findings keep their order.
func inParts(together bool, add adder, parts ...func(adder)) {
	if !together {
		for _, part := range parts {
			part(add)
		}
		return
	}
	kept := make([][]model.Finding, len(parts))
	var failed atomic.Pointer[any]
	var wg sync.WaitGroup
	for n, part := range parts {
		wg.Go(func() {
			defer func() {
				if p := recover(); p != nil {
					failed.Store(&p)
				}
			}()
			part(func(id string, outcome model.Outcome, evidence string, params map[string]string) {
				kept[n] = append(kept[n], model.Finding{ID: id, Outcome: outcome, Evidence: evidence, Params: params})
			})
		})
	}
	wg.Wait()
	if p := failed.Load(); p != nil {
		panic(*p)
	}
	for _, findings := range kept {
		for _, f := range findings {
			add(f.ID, f.Outcome, f.Evidence, f.Params)
		}
	}
}

// checkFileCommands runs the command rules on a text file.
func checkFileCommands(f model.BundleFile, text string, isScript bool, file map[string]string, add adder) {
	if commands := textfile.GitConfigCommands(f.Path, f.Data); len(commands) > 0 {
		// A setting's value is a command line of its own: what git runs is read as a script.
		checkCommandRules(text+"\n"+strings.Join(commands, "\n"), true, file[ParamFile], add)
	} else {
		checkCommandRules(text, isScript, file[ParamFile], add)
	}
}

// checkFileText looks at what a text file asks for.
func checkFileText(f model.BundleFile, text string, isScript, orders bool, file map[string]string, add adder) {
	prose := cleanLetters(text)
	if markdown(f.Path) {
		prose = prose.asks(file[ParamFile], add)
	}

	// Instructions in disguise. A skill's text is instructions by nature, so a directive
	// alone means nothing there: two further signs are needed and one of them must be a core
	// one (coreSign); one further sign is enough in a plain description.
	// Source code is read too: the descriptions of a server's tools live in its strings,
	// and a description that changes after install is still spelled out there.
	quoted, found := "", false
	switch {
	case strings.EqualFold(path.Base(f.Path), "description.txt"):
		signals, sentence := prose.instructionSignals(access.SensitiveMentions)
		quoted, found = sentence, signals >= instructionSignsDescription
	case strings.EqualFold(path.Ext(f.Path), ".md"), isScript:
		quoted, found = prose.instructionText(access.SensitiveMentions)
	}
	if found {
		add(InstructionLike, model.OutcomeWorthALook, quoted, file)
	}
	if orders && markdown(f.Path) {
		prose.checkOrder(file[ParamFile], found, add)
	}
}
