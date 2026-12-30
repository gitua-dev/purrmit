package present

import (
	"path"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/gitua-dev/purrmit/internal/checks"
	"github.com/gitua-dev/purrmit/internal/i18n"
	"github.com/gitua-dev/purrmit/internal/model"
)

// FindingText is the wording of one finding.
type FindingText struct {
	// Text says what was found, with the quoted evidence where there is some.
	Text string
	// Why says in one sentence why it matters ("є погане" findings).
	Why string
	// MayBeFine is the "Це може бути нормально: …" line of a guess.
	MayBeFine string
	// Short is the phrase that follows the name in a list row and on home ("версія не
	// зафіксована"): no capital, no full stop, no quoted evidence.
	Short string
}

// shellHome is the home folder as a shell line writes it at the start of a path.
var shellHome = regexp.MustCompile(`^(?:\$HOME|\$\{HOME(?::?-)?\})/`)

// homeShort writes a path of a launch line as a person reads it: `${HOME-}/x` is `~/x`. The launch
// line itself is always shown as it is written.
func homeShort(path string) string { return shellHome.ReplaceAllString(path, "~/") }

// Finding words a finding. app is the display name of the app the extension belongs to, "" for a
// thing that is checked and not installed. An unknown ID gives an empty text: a finding that cannot be worded is a
// programming error, caught by the test that walks every ID.
func Finding(loc i18n.Loc, f model.Finding, app string) FindingText {
	args := i18n.Args{"evidence": f.Evidence, "app": app}
	for k, v := range f.Params {
		args[k] = v
	}
	if t, ok := unreadFinding(loc, f, args); ok {
		return t
	}
	if p := f.Params[checks.ParamPath]; p != "" {
		args[checks.ParamPath] = homeShort(p)
	}
	var t FindingText
	pick := func(withEvidence, plain *i18n.Msg) *i18n.Msg {
		if f.Evidence == "" {
			return plain
		}
		return withEvidence
	}
	// Something not installed yet cannot be turned off.
	fineSent := i18n.FineMaybeSent
	if app == "" {
		fineSent = i18n.FineMaybeSentCheck
	}
	hiddenPlain := i18n.FindHiddenCharsPlain
	if f.Params[checks.ParamFile] != "" {
		hiddenPlain = i18n.FindHiddenCharsFile
	}
	switch f.ID {
	case checks.HiddenTags:
		t.Text, t.Why, t.Short = loc.T(i18n.FindHiddenTags, args), loc.T(i18n.WhyHidden), loc.T(i18n.ShortHiddenTags)
	case checks.HiddenInstruction:
		t.Text, t.Why, t.Short = loc.T(i18n.FindHiddenInstruction, args), loc.T(i18n.WhyHidden), loc.T(i18n.ShortHiddenInstruction)
	case checks.KnownMalicious:
		t.Text, t.Why, t.Short = loc.T(i18n.FindKnownMalicious, args), loc.T(i18n.WhyKnownMalicious), loc.T(i18n.ShortKnownMalicious)
	case checks.LaunchSuspiciousPath:
		t.Text, t.Why, t.Short = loc.T(i18n.FindSuspiciousPath, args), loc.T(i18n.WhySuspiciousPath), loc.T(i18n.ShortSuspiciousPath)
	case checks.LaunchHiddenPath:
		t.Text, t.MayBeFine, t.Short = loc.T(i18n.FindHiddenPath, args), loc.T(i18n.FineHiddenPath), loc.T(i18n.ShortHiddenPath)
	case checks.EncodedCommand:
		t.Text, t.Short = loc.T(pick(i18n.FindEncodedCommand, i18n.FindEncodedUnreadable), args), loc.T(i18n.ShortEncodedCommand)
		if f.Params[checks.ParamFile] != "" {
			t.Text, t.Short = loc.T(pick(i18n.FindEncodedFile, i18n.FindEncodedFileHidden), args), loc.T(i18n.ShortEncodedFile)
		}
		if f.Params[checks.ParamSelf] != "" {
			t.Text, t.MayBeFine, t.Short = loc.T(i18n.FindSelfEncoded, args), loc.T(i18n.FineSelfEncoded), loc.T(i18n.ShortSelfEncoded)
		} else if f.Outcome == model.OutcomeWorthALook {
			// A decoded PowerShell script that stays on this computer.
			t.MayBeFine = loc.T(i18n.FineEncodedCommand)
		} else {
			t.Why = loc.T(i18n.WhyEncodedCommand)
			if f.Params[checks.ParamFile] != "" && f.Evidence == "" {
				t.Why = loc.T(i18n.WhyEncodedFile)
			}
		}
	case checks.LaunchRemoteShell:
		t.Text, t.Short = loc.T(i18n.FindRemoteShell, args), loc.T(i18n.ShortRemoteShell)
	case checks.SecretToNetwork:
		t.Text, t.Why, t.Short = loc.T(i18n.FindSecretToNetwork, args), loc.T(i18n.WhySecretToNetwork), loc.T(i18n.ShortSecretToNetwork)
		if f.Outcome == model.OutcomeWorthALook {
			t = FindingText{Text: loc.T(i18n.FindSecretMaybeSent, args), MayBeFine: loc.T(fineSent), Short: loc.T(i18n.ShortSecretMaybeSent)}
		}
	case checks.EnvToNetwork:
		t.Text, t.Why, t.Short = loc.T(i18n.FindEnvToNetwork, args), loc.T(i18n.WhyEnvToNetwork), loc.T(i18n.ShortEnvToNetwork)
		if f.Outcome == model.OutcomeWorthALook {
			t = FindingText{Text: loc.T(i18n.FindEnvMaybeSent, args), Why: loc.T(i18n.WhyEnvToNetwork), MayBeFine: loc.T(fineSent), Short: loc.T(i18n.ShortEnvMaybeSent)}
		}
	case checks.FileRemoteShell:
		t.Text, t.Short = loc.T(i18n.FindFileRemoteShell, args), loc.T(i18n.ShortFileRemoteShell)
		if f.Outcome == model.OutcomeWorthALook {
			t = FindingText{Text: loc.T(i18n.FindFileMaybeRemoteShell, args), MayBeFine: loc.T(i18n.FineMaybeRemoteShell), Short: loc.T(i18n.ShortFileMaybeRemoteShell)}
		}
	case checks.SendsSecrets:
		t.Text, t.MayBeFine, t.Short = loc.T(i18n.FindSendsSecrets, args), loc.T(i18n.FineSendsSecrets), loc.T(i18n.ShortSendsSecrets)
	case checks.HiddenComment:
		t.Text, t.MayBeFine, t.Short = loc.T(i18n.FindHiddenComment, args), loc.T(i18n.FineHiddenComment), loc.T(i18n.ShortHiddenComment)
	case checks.PushedText:
		t.Text, t.Why, t.Short = loc.T(i18n.FindPushedText, args), loc.T(i18n.WhyPushedText), loc.T(i18n.ShortPushedText)
	case checks.HiddenChars:
		t.Text, t.Short = loc.T(pick(i18n.FindHiddenChars, hiddenPlain), args), loc.T(i18n.ShortHiddenChars)
	case checks.InstructionLike:
		t.Text, t.MayBeFine, t.Short = loc.T(i18n.FindInstructionLike, args), loc.T(i18n.FineInstructionLike), loc.T(i18n.ShortInstructionLike)
		if file := f.Params[checks.ParamFile]; file != "" && !strings.EqualFold(path.Base(file), "description.txt") {
			// Use the wording for a longer text because this evidence comes from a skill
			// body or script. Wording about a tool's description would name the wrong source.
			t.Text, t.Short = loc.T(i18n.FindInstructionLikeText, args), loc.T(i18n.ShortInstructionLikeText)
		}
	case checks.DownloadAndRunID:
		msg := i18n.FindDownloadAndRun
		switch noAddress := f.Params[checks.ParamAddress] == ""; {
		case f.Params[checks.ParamScript] != "" && noAddress:
			msg = i18n.FindScriptDownloadsAny
		case f.Params[checks.ParamScript] != "":
			msg = i18n.FindScriptDownloads
		case noAddress:
			msg = i18n.FindDownloadAndRunAny
		}
		t.Text, t.MayBeFine, t.Short = loc.T(msg, args), loc.T(i18n.FineDownloadAndRun), loc.T(i18n.ShortDownloadAndRun)
	case checks.SecretPlaintext:
		t.Text, t.Short = loc.T(i18n.FindSecretPlaintext, args), loc.T(i18n.ShortSecretPlaintext)
	case checks.SecretLooksLike:
		t.Text, t.MayBeFine, t.Short = loc.T(i18n.FindSecretLooksLike, args), loc.T(i18n.FineSecretLooksLike), loc.T(i18n.ShortSecretLooksLike)
	case checks.LaunchOtherSource:
		msg := i18n.FindOtherSource
		if f.Params[checks.ParamHost] == "" {
			msg = i18n.FindOtherSourcePlain
		}
		t.Text, t.Short = loc.T(msg, args), loc.T(i18n.ShortOtherSource)
	case checks.LaunchSteering:
		t.Text, t.Short = loc.T(i18n.FindLaunchSteering, args), loc.T(i18n.ShortLaunchSteering, args)
	case checks.Unpinned:
		t.Text, t.Short = loc.T(i18n.FindUnpinned), loc.T(i18n.ShortUnpinned)
	case checks.FreshRelease:
		hours, _ := strconv.Atoi(f.Params[checks.ParamHours])
		args["age"] = AgeOf(loc, time.Duration(max(0, hours))*time.Hour)
		t.Text, t.Short = loc.T(i18n.FindFreshRelease, args), loc.T(i18n.ShortFreshRelease)
	case checks.Deprecated:
		t.Text, t.Short = loc.T(i18n.FindDeprecated), loc.T(i18n.ShortDeprecated)
		if f.Params[checks.ParamYanked] != "" {
			t.Text, t.Short = loc.T(i18n.FindYanked), loc.T(i18n.ShortYanked)
		}
		if f.Evidence != "" {
			// The author's own note: why, and often what to use instead.
			t.Why = loc.T(i18n.FindAuthorNote, args)
		}
	case checks.KnownVulnerable:
		msg := i18n.FindKnownVulnerable
		if f.Params[checks.ParamMore] != "" {
			msg = i18n.FindKnownVulnerableMore
		}
		t.Text, t.Short = loc.T(msg, args), loc.T(i18n.ShortKnownVulnerable)
	case checks.WideFolder:
		if f.Params[checks.ParamWhat] == "root" {
			t.Text, t.Short = loc.T(i18n.FindWideFolderRoot, args), loc.T(i18n.ShortWideFolderRoot)
		} else {
			t.Text, t.Short = loc.T(i18n.FindWideFolderHome), loc.T(i18n.ShortWideFolderHome)
		}
	case checks.PlainHTTP:
		t.Text, t.Short = loc.T(i18n.FindPlainHTTP, args), loc.T(i18n.ShortPlainHTTP)
	case checks.ConfigReadable:
		t.Text, t.Short = loc.T(i18n.FindConfigReadable), loc.T(i18n.ShortConfigReadable)
	case checks.AutoApprove:
		t.Text, t.Short = loc.T(i18n.FindAutoApprove, args), loc.T(i18n.ShortAutoApprove)
	case checks.DisguisedProgram:
		as := i18n.DisguisedAs[f.Params[checks.ParamWhat]]
		if as == nil {
			as = i18n.DisguisedAs[checks.DisguiseDocument]
		}
		args["as"] = loc.T(as)
		t.Text, t.Why, t.Short = loc.T(i18n.FindDisguisedProgram, args), loc.T(i18n.WhyDisguisedProgram), loc.T(i18n.ShortDisguisedProgram)
	case checks.PaddedCommand:
		t.Text, t.Short = loc.T(i18n.FindPaddedCommand), loc.T(i18n.ShortPaddedCommand)
	case checks.RunsOnEveryAction:
		t.Text, t.Short = loc.T(i18n.FindRunsOnEveryAction), loc.T(i18n.ShortRunsOnEveryAction)
	case checks.AllowWithoutServer:
		t.Text, t.Short = loc.T(i18n.FindAllowWithoutServer, args), loc.T(i18n.ShortAllowWithoutServer)
	case checks.HooksNotRead:
		t.Text, t.Short = loc.T(i18n.FindHooksNotRead), loc.T(i18n.ShortHooksNotRead)
	case checks.HookNotRead:
		t.Text, t.Short = loc.T(i18n.FindHookNotRead), loc.T(i18n.ShortHookNotRead)
	case checks.LaunchNotRead:
		t.Text, t.Short = loc.T(i18n.FindLaunchNotRead), loc.T(i18n.ShortLaunchNotRead)
	case checks.ProgramNotRead:
		t.Text, t.Short = loc.T(i18n.FindProgramNotRead, args), loc.T(i18n.ShortProgramNotRead)
	case checks.HiddenName:
		t.Text, t.Short = loc.T(i18n.FindHiddenName, args), loc.T(i18n.ShortHiddenName)
	case checks.ReadCut:
		t.Text, t.Short = loc.T(i18n.FindReadCutNoFile), loc.T(i18n.ShortReadCut)
	case checks.InstructionsNotRead:
		t.Text, t.Short = loc.T(i18n.FindInstructionsNotRead, args), loc.T(i18n.ShortInstructionsNotRead)
	case checks.FileNotRead:
		t.Text, t.Short = loc.T(i18n.FindFileNotRead, args), loc.T(i18n.ShortFileNotRead)
	case checks.PartsNotRead:
		t.Text, t.Short = loc.T(i18n.FindPartsNotRead), loc.T(i18n.ShortPartsNotRead)
	case checks.HookSendsOnline:
		t.Text, t.Short = loc.T(i18n.FindHookSendsOnline, args), loc.T(i18n.ShortHookSendsOnline, args)
	case checks.SyncedRemote:
		t.Text, t.Short = loc.T(i18n.FindSyncedRemote, args), loc.T(i18n.ShortSyncedRemoteAny)
		if n, err := strconv.Atoi(f.Params[checks.ParamCount]); err == nil && n > 0 {
			t.Short = loc.N(i18n.ShortSyncedRemote, n)
		}
	case checks.OrdersRun:
		t = orderText(loc, f, args, app)
	case checks.StartsNotRead:
		t.Text, t.Short = startsUnread(loc, f, args), loc.T(i18n.ShortStartsNotRead)
	}
	return startsText(loc, f, t)
}
