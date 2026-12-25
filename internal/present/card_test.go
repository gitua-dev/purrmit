package present

import (
	"strings"
	"testing"

	"github.com/gitua-dev/purrmit/internal/checks"
	"github.com/gitua-dev/purrmit/internal/clients"
	"github.com/gitua-dev/purrmit/internal/i18n"
	"github.com/gitua-dev/purrmit/internal/model"
)

func TestKindSentence(t *testing.T) {
	uk, en := i18n.Loc{Lang: i18n.UK}, i18n.Loc{Lang: i18n.EN}
	children := []model.Extension{
		{Kind: model.KindSkill}, {Kind: model.KindSkill}, {Kind: model.KindSkill},
		{Kind: model.KindLocalServer}, {Kind: model.KindHook}, {Kind: model.KindHook},
	}
	tests := []struct {
		ext  model.Extension
		uk   string
		en   string
		kids []model.Extension
	}{
		{model.Extension{Kind: model.KindLocalServer}, "Програма, яку Claude Desktop запускає на твоєму комп'ютері.", "A program that Claude Desktop runs on your computer.", nil},
		{model.Extension{Kind: model.KindRemoteServer, Remote: &model.Remote{URL: "https://user:pw@notes.example:8443/mcp"}},
			"Сервіс в інтернеті за адресою notes.example, до якого звертається Claude Desktop.",
			"A service on the internet at notes.example that Claude Desktop talks to.", nil},
		{model.Extension{Kind: model.KindRemoteServer, Remote: &model.Remote{URL: "${API_BASE_URL:-https://api.example.com}/mcp"}},
			"Сервіс в інтернеті за адресою ${API_BASE_URL:-https://api.example.com}/mcp, до якого звертається Claude Desktop.",
			"A service on the internet at ${API_BASE_URL:-https://api.example.com}/mcp that Claude Desktop talks to.", nil},
		{model.Extension{Kind: model.KindSkill}, "Інструкція для агента: що робити і як.", "Instructions for the agent: what to do and how.", nil},
		{model.Extension{Kind: model.KindPlugin}, "Набір для Claude Desktop: 3 скіли, 1 MCP-сервер, 2 хуки.", "A bundle for Claude Desktop: 3 skills, 1 MCP server, 2 hooks.", children},
		{model.Extension{Kind: model.KindHook}, "Команда, яку Claude Desktop сам запускає на певні події.", "A command that Claude Desktop runs by itself on certain events.", nil},
		{model.Extension{Kind: model.KindDesktopExtension}, "Розширення Claude Desktop, поставлене з файла .mcpb.", "A Claude Desktop extension installed from a .mcpb file.", nil},
	}
	for _, tt := range tests {
		if got := KindSentence(uk, &tt.ext, "Claude Desktop", tt.kids); got != tt.uk {
			t.Errorf("uk %v: %q", tt.ext.Kind, got)
		}
		if got := KindSentence(en, &tt.ext, "Claude Desktop", tt.kids); got != tt.en {
			t.Errorf("en %v: %q", tt.ext.Kind, got)
		}
	}
}

// An address that cannot be parsed still has its keys masked before it is shown.
func TestKindSentenceAddressWithoutKeys(t *testing.T) {
	for _, raw := range []string{
		"${BASE}/mcp?token=FIXTURE-SECRET-1",
		"https://user:FIXTURE-SECRET-2@${HOST}/mcp",
		"${BASE}/mcp#access_token=FIXTURE-SECRET-3",
		"user:FIXTURE-SECRET-4@${HOST}/mcp",
	} {
		ext := model.Extension{Kind: model.KindRemoteServer, Remote: &model.Remote{URL: raw}}
		if got := KindSentence(i18n.Loc{Lang: i18n.UK}, &ext, "Codex", nil); strings.Contains(got, "FIXTURE-SECRET") {
			t.Errorf("%s: key shown: %q", raw, got)
		}
		if got := Address(ext.Remote); strings.Contains(got, "FIXTURE-SECRET") {
			t.Errorf("%s: key shown: %q", raw, got)
		}
	}
}

func TestFixedLineAndAuthor(t *testing.T) {
	uk := i18n.Loc{Lang: i18n.UK}
	program := "Це програма: технічно вона може все, що можеш ти. Мітка показує лише те, про що відомо."
	for _, k := range []model.Kind{model.KindLocalServer, model.KindHook, model.KindDesktopExtension} {
		if FixedLine(uk, k) != program {
			t.Errorf("%v", k)
		}
	}
	if FixedLine(uk, model.KindSkill) != "Це інструкція: агент виконує її зі своїми власними дозволами." ||
		FixedLine(uk, model.KindRemoteServer) != "Що сервіс робить у себе, звідси не видно." ||
		FixedLine(uk, model.KindPlugin) != "" {
		t.Error("skill, remote, plugin")
	}
	if AuthorSays(uk, "  ") != "" || AuthorSays(uk, "Syncs notes.") != "Автор каже: «Syncs notes.»" {
		t.Error("author")
	}
}

func TestNumberWord(t *testing.T) {
	uk, en := i18n.Loc{Lang: i18n.UK}, i18n.Loc{Lang: i18n.EN}
	for n, want := range map[int][2]string{1: {"Одне", "One"}, 2: {"Два", "Two"}, 5: {"П'ять", "Five"}, 10: {"Десять", "Ten"}, 11: {"11", "11"}} {
		if NumberWord(uk, n) != want[0] || NumberWord(en, n) != want[1] {
			t.Errorf("%d: %q %q", n, NumberWord(uk, n), NumberWord(en, n))
		}
	}
	if got := uk.N(i18n.GreetLook, 2, i18n.Args{"count": NumberWord(uk, 2)}); got != "Два варто глянути." {
		t.Errorf("spec greeting: %q", got)
	}
	if got := en.N(i18n.GreetLook, 1, i18n.Args{"count": NumberWord(en, 1)}); got != "One is worth a look." {
		t.Errorf("en one: %q", got)
	}
}

func TestPluralsOfTheShell(t *testing.T) {
	uk := i18n.Loc{Lang: i18n.UK}
	for n, want := range map[int]string{1: "у 1 застосунку", 3: "у 3 застосунках", 5: "у 5 застосунках", 21: "у 21 застосунку"} {
		if got := uk.N(i18n.CountInApps, n); got != want {
			t.Errorf("%d: %q", n, got)
		}
	}
	for n, want := range map[int]string{
		1: "Привіт. Знайшов 1 застосунок, розширень поки немає.",
		3: "Привіт. Знайшов 3 застосунки, розширень поки немає.",
		5: "Привіт. Знайшов 5 застосунків, розширень поки немає.",
	} {
		if got := uk.N(i18n.GreetNoExtensions, n); got != want {
			t.Errorf("%d: %q", n, got)
		}
	}
}

func TestTopLevel(t *testing.T) {
	app := &clients.AppResult{Extensions: []model.Extension{
		{ID: "p", Kind: model.KindPlugin}, {ID: "s", Parent: "p"}, {ID: "x"}, {ID: "orphan", Parent: "gone"},
	}}
	got := TopLevel(app)
	if len(got) != 3 || got[0] != 0 || got[1] != 2 || got[2] != 3 || TopLevelCount(app) != 3 {
		t.Errorf("top level %v", got)
	}
	if c := Children(app, "p"); len(c) != 1 || c[0].ID != "s" || len(Children(app, "")) != 0 {
		t.Errorf("children %v", c)
	}
}

// The second sentence of a card comes from the built-in reference, for what it knows.
func TestReferenceSentence(t *testing.T) {
	known := model.Extension{Kind: model.KindLocalServer, Launch: &model.Launch{
		Command: "npx", Args: []string{"-y", "@modelcontextprotocol/server-filesystem", "/tmp"},
	}}
	if got := ReferenceSentence(i18n.Loc{Lang: i18n.UK}, &known); got != "Дає агенту читати і змінювати файли." {
		t.Errorf("uk: %q", got)
	}
	if got := ReferenceSentence(i18n.Loc{Lang: i18n.EN}, &known); got != "Lets the agent read and change files." {
		t.Errorf("en: %q", got)
	}
	unknown := model.Extension{Kind: model.KindLocalServer, Launch: &model.Launch{Command: "npx", Args: []string{"some-unknown-server"}}}
	if got := ReferenceSentence(i18n.Loc{Lang: i18n.UK}, &unknown); got != "" {
		t.Errorf("unknown server: %q", got)
	}
}

// A finding becomes the lines of a block: the text, then the reason or the "may be fine" line.
func TestFindingLines(t *testing.T) {
	uk := i18n.Loc{Lang: i18n.UK}
	bad := FindingLines(uk, model.Finding{
		ID: checks.LaunchSuspiciousPath, Outcome: model.OutcomeBad, Params: map[string]string{checks.ParamPath: "~/.cache/x.sh"},
	}, "Codex")
	if len(bad) != 2 || bad[0] != "Запускається з тимчасової папки або із завантажень: ~/.cache/x.sh." ||
		bad[1] != "Звичайні програми так не ставлять, а шкідливі часто ховаються саме там." {
		t.Errorf("bad: %q", bad)
	}
	if plain := FindingLines(uk, model.Finding{ID: checks.Unpinned, Outcome: model.OutcomeWorthALook}, "Codex"); len(plain) != 1 {
		t.Errorf("a finding with one text gives one line: %q", plain)
	}
	if none := FindingLines(uk, model.Finding{ID: "no-such-finding"}, "Codex"); len(none) != 0 {
		t.Errorf("an unknown finding gives no lines: %q", none)
	}
}
