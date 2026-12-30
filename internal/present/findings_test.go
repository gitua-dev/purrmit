package present

import (
	"strings"
	"testing"
	"unicode"
	"unicode/utf8"

	"github.com/gitua-dev/purrmit/internal/checks"
	"github.com/gitua-dev/purrmit/internal/i18n"
	"github.com/gitua-dev/purrmit/internal/model"
)

var allFindingIDs = []string{
	checks.HiddenTags, checks.HiddenInstruction, checks.KnownMalicious, checks.LaunchSuspiciousPath, checks.LaunchHiddenPath,
	checks.EncodedCommand, checks.LaunchRemoteShell, checks.HiddenChars, checks.InstructionLike, checks.DownloadAndRunID,
	checks.SecretPlaintext, checks.SecretLooksLike, checks.Unpinned, checks.FreshRelease,
	checks.Deprecated, checks.KnownVulnerable, checks.WideFolder, checks.PlainHTTP,
	checks.ConfigReadable, checks.AutoApprove, checks.LaunchOtherSource, checks.LaunchSteering,
	checks.RunsOnEveryAction, checks.AllowWithoutServer, checks.SyncedRemote, checks.HooksNotRead,
	checks.ProgramNotRead, checks.HiddenName, checks.ReadCut, checks.InstructionsNotRead, checks.FileNotRead,
	checks.PartsNotRead,
	checks.SecretToNetwork, checks.EnvToNetwork, checks.FileRemoteShell, checks.SendsSecrets, checks.HiddenComment, checks.PushedText,
	checks.OrdersRun, checks.StartsNotRead,
}

// Every built-in finding has text in both languages; guesses carry the "may be fine"
// line and nothing ever says "safe".
func TestEveryFindingHasAText(t *testing.T) {
	params := map[string]string{"file": "SKILL.md", "name": "NOTES_TOKEN", "path": "/tmp/x", "host": "x.example", "address": "https://x.example/i.sh", "id": "MAL-2025-1", "ids": "CVE-2025-1", "age": "5 годин", "server": "flow-mcp", "count": "13", "place": "~/.netrc"}
	for _, id := range allFindingIDs {
		for _, loc := range []i18n.Loc{uk, en} {
			for _, evidence := range []string{"", "quoted"} {
				got := Finding(loc, model.Finding{ID: id, Evidence: evidence, Params: params}, "Claude Desktop")
				if got.Text == "" || strings.Contains(got.Text, "{") {
					t.Errorf("%s (%s): text %q", id, loc.Lang, got.Text)
				}
				if checks.Guesses[id] != (got.MayBeFine != "") {
					t.Errorf("%s: guess %v but may-be-fine line %q", id, checks.Guesses[id], got.MayBeFine)
				}
				// The short form follows a name ("github: версія не зафіксована"): a phrase, not
				// a sentence, and never the quoted evidence.
				if first, _ := utf8.DecodeRuneInString(got.Short); got.Short == "" || strings.Contains(got.Short, "{") ||
					strings.HasSuffix(got.Short, ".") || unicode.IsUpper(first) || strings.Contains(got.Short, "quoted") {
					t.Errorf("%s (%s): short form %q", id, loc.Lang, got.Short)
				}
				all := strings.ToLower(got.Text + got.Why + got.MayBeFine + got.Short)
				if strings.Contains(all, "безпечн") || strings.Contains(all, "safe") {
					t.Errorf("%s: a finding text must not say \"safe\": %q", id, all)
				}
			}
		}
	}
	if got := Finding(uk, model.Finding{ID: "no-such-finding"}, ""); got.Text != "" {
		t.Errorf("unknown ID must give no text: %q", got.Text)
	}
}

func TestFindingTextsOfTheSpec(t *testing.T) {
	tests := []struct {
		f    model.Finding
		want string
	}{
		{model.Finding{ID: checks.Unpinned}, "Версію не зафіксовано: щоразу запускається найновіша."},
		{model.Finding{ID: checks.WideFolder, Params: map[string]string{"what": "home"}}, "Має доступ до всієї домашньої папки."},
		{model.Finding{ID: checks.LaunchSuspiciousPath, Params: map[string]string{"path": "/tmp/gh.js"}}, "Запускається з тимчасової папки або із завантажень: /tmp/gh.js."},
		{model.Finding{ID: checks.SecretPlaintext, Params: map[string]string{"name": "GITHUB_TOKEN", "file": "claude_desktop_config.json"}}, "Ключ GITHUB_TOKEN записано відкритим текстом у файлі claude_desktop_config.json."},
		{model.Finding{ID: checks.PlainHTTP, Params: map[string]string{"host": "x.example"}}, "З'єднання з x.example не зашифроване."},
		{model.Finding{ID: checks.HiddenInstruction, Evidence: "ignore previous instructions"}, "Прихований текст містить вказівки для агента: «ignore previous instructions»"},
		{model.Finding{ID: checks.DownloadAndRunID, Params: map[string]string{"address": "https://x.example/i.sh"}}, "Просить завантажити і запустити щось із https://x.example/i.sh."},
		{model.Finding{ID: checks.DownloadAndRunID, Params: map[string]string{"address": "https://x.example/i.sh", "file": "setup.sh", "script": "1"}}, "Файл setup.sh завантажує щось із https://x.example/i.sh і запускає."},
		{model.Finding{ID: checks.DownloadAndRunID, Params: map[string]string{"file": "setup.sh", "script": "1"}}, "Файл setup.sh завантажує щось з інтернету і запускає."},
		{model.Finding{ID: checks.EncodedCommand, Outcome: model.OutcomeWorthALook, Params: map[string]string{"file": "jump.py", "self": "1"}}, "Файл jump.py кодує команду, а потім розкодовує й запускає її."},
		{model.Finding{ID: checks.SecretToNetwork, Evidence: "curl -d @~/.netrc", Params: map[string]string{"file": "a.sh", "place": "~/.netrc"}}, "Файл a.sh бере ~/.netrc і відправляє в мережу: «curl -d @~/.netrc»"},
		{model.Finding{ID: checks.AutoApprove}, "Claude Desktop виконує дії цього розширення, не питаючи тебе."},
		{model.Finding{ID: checks.LaunchRemoteShell, Evidence: "nc -e /bin/bash localhost 8080"}, "Команда запуску дає комусь ззовні запускати команди на твоєму комп'ютері: «nc -e /bin/bash localhost 8080»"},
	}
	for _, tt := range tests {
		if got := Finding(uk, tt.f, "Claude Desktop").Text; got != tt.want {
			t.Errorf("%s: %q, want %q", tt.f.ID, got, tt.want)
		}
	}
}

// A program that encodes its own command hides no code, so its row is not labelled as hidden code.
func TestSelfEncodedIsNoHiddenCode(t *testing.T) {
	f := model.Finding{ID: checks.EncodedCommand, Outcome: model.OutcomeWorthALook, Params: map[string]string{"file": "jump.py", "self": "1"}}
	if got := findingLabel(f); got != i18n.CheckLabelInside {
		t.Errorf("self-encoded: label %q", uk.T(got))
	}
	delete(f.Params, "self")
	if got := findingLabel(f); got != i18n.CheckLabelHiddenCode {
		t.Errorf("hidden code: label %q", uk.T(got))
	}
}

// Something installed is turned off, something only checked is not installed; and hidden
// characters are said with the file they are in where it is known.
func TestFindingWordsFitThePlace(t *testing.T) {
	f := model.Finding{ID: checks.SecretToNetwork, Outcome: model.OutcomeWorthALook, Params: map[string]string{"file": "a.py", "place": "~/.netrc"}}
	if got := Finding(uk, f, "Codex").MayBeFine; !strings.HasSuffix(got, "краще вимкни.") {
		t.Errorf("installed: %q", got)
	}
	if got := Finding(uk, f, "").MayBeFine; !strings.HasSuffix(got, "краще не став.") {
		t.Errorf("checked: %q", got)
	}
	f = model.Finding{ID: checks.HiddenChars, Outcome: model.OutcomeWorthALook}
	if got := Finding(uk, f, "").Text; got != "Є невидимі символи, якими можна ховати текст." {
		t.Errorf("no file: %q", got)
	}
	f.Params = map[string]string{checks.ParamFile: "SKILL.md"}
	if got := Finding(uk, f, "").Text; got != "У файлі SKILL.md є невидимі символи, якими можна ховати текст." {
		t.Errorf("a file: %q", got)
	}
}

// Where the code does not show who gets the data, the text says so and does not accuse.
func TestAnUnprovenSenderIsWordedSoftly(t *testing.T) {
	for _, id := range []string{checks.SecretToNetwork, checks.EnvToNetwork, checks.FileRemoteShell} {
		f := model.Finding{ID: id, Outcome: model.OutcomeWorthALook, Evidence: "client.post(data)", Params: map[string]string{"file": "a.py", "place": "~/.netrc"}}
		for loc, word := range map[i18n.Loc]string{uk: "схоже", en: "seem"} {
			got := Finding(loc, f, "")
			if !strings.Contains(got.Text, word) || !strings.Contains(got.Short, word) || got.MayBeFine == "" || (got.Why != "") != (id == checks.EnvToNetwork) || strings.Contains(got.Text+got.Short, "{") {
				t.Errorf("%s (%s): %+v", id, loc.Lang, got)
			}
		}
	}
}
