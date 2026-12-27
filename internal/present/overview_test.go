package present

import (
	"strings"
	"testing"

	"github.com/gitua-dev/purrmit/internal/clients"
	"github.com/gitua-dev/purrmit/internal/i18n"
	"github.com/gitua-dev/purrmit/internal/model"
	"github.com/gitua-dev/purrmit/internal/verdict"
)

// A count never says "none" of settings that could not be read.
func TestExtensionCount(t *testing.T) {
	for _, tc := range []struct {
		n      int
		part   bool
		uk, en string
	}{
		{0, false, "0 розширень", "0 extensions"},
		{0, true, "розширення невідомі", "extensions unknown"},
		{12, false, "12 розширень", "12 extensions"},
		{12, true, "12 розширень, список неповний", "12 extensions, list incomplete"},
	} {
		if got := ExtensionCount(uk, tc.n, tc.part); got != tc.uk {
			t.Errorf("%d %v: %q", tc.n, tc.part, got)
		}
		if got := ExtensionCount(en, tc.n, tc.part); got != tc.en {
			t.Errorf("%d %v: %q", tc.n, tc.part, got)
		}
	}
}

// The verdict line over a list that is not whole says so first, in every state of the lookups,
// and claims nothing bad only of what was read.
func TestHomeLineOverAPartOfTheList(t *testing.T) {
	const part = "Не все вдалося прочитати, тож список неповний. "
	for _, tc := range []struct {
		sum  verdict.Summary
		want string
	}{
		{verdict.Summary{ListPart: true, Look: 1}, part + "У прочитаному поганого не знайдено."},
		{verdict.Summary{ListPart: true, Look: 3}, part + "У прочитаному поганого не знайдено."},
		{verdict.Summary{ListPart: true, Look: 1, Pending: true}, part + "Триває онлайн-перевірка пакетів. Поки що є 1 річ, на яку варто глянути."},
		{verdict.Summary{ListPart: true, Look: 1, Incomplete: true}, part + "Не всі пакети вдалося перевірити онлайн. Поки що є 1 річ, на яку варто глянути."},
		{verdict.Summary{ListPart: true, Look: 1, Bad: 1}, "Є погане: 1. І ще 1 річ, на яку варто глянути."},
	} {
		if got := HomeLine(uk, tc.sum); got != tc.want {
			t.Errorf("%+v:\n got  %q\n want %q", tc.sum, got, tc.want)
		}
	}
}

// With something bad among the turned off no sentence says "nothing bad" of the whole computer.
func TestHomeLineWithSomethingBadOff(t *testing.T) {
	const on = "Серед увімкнених поганого не знайдено"
	for _, tc := range []struct {
		sum  verdict.Summary
		want string
	}{
		{verdict.Summary{}, on + ", нового з минулого разу немає."},
		{verdict.Summary{Look: 2}, on + ". Є 2 речі, на які варто глянути."},
		{verdict.Summary{Pending: true}, "Триває онлайн-перевірка пакетів. Поки що серед увімкнених поганого не знайдено."},
		{verdict.Summary{Incomplete: true}, "Не всі пакети вдалося перевірити онлайн. Поки що серед увімкнених поганого не знайдено."},
		{verdict.Summary{ListPart: true, Look: 1}, "Не все вдалося прочитати, тож список неповний. У прочитаному серед увімкнених поганого не знайдено."},
		{verdict.Summary{Bad: 1}, "Є погане: 1."},
	} {
		tc.sum.OffBad = 1
		if got := HomeLine(uk, tc.sum); got != tc.want {
			t.Errorf("%+v:\n got  %q\n want %q", tc.sum, got, tc.want)
		}
	}
}

func launching(command string, args ...string) *model.Extension {
	return &model.Extension{Kind: model.KindLocalServer, Name: "x", Launch: &model.Launch{Command: command, Args: args}}
}

// Why a package was not looked up, by its launch and the state of the online check. Turning the
// check on is named only where it would help.
func TestNoteOfAPackageNotLookedUp(t *testing.T) {
	var (
		version  = i18n.NoteNoExactVersion
		registry = i18n.NoteOtherRegistry
		unread   = i18n.NoteLaunchNotRead
	)
	for _, tc := range []struct {
		name    string
		ext     *model.Extension
		off, on *i18n.Msg
	}{
		{"exact npm", launching("npx", "-y", "pkg@1.0.0"), i18n.NoteLookupsOff, nil},
		{"newest npm", launching("npx", "-y", "pkg"), i18n.NoteLookupsOff, nil},
		{"exact PyPI", launching("uvx", "pkg==1.0.0"), i18n.NoteLookupsOff, nil},
		{"npm range", launching("npx", "-y", "pkg@^1.0.0"), version, version},
		{"npm tag", launching("npx", "-y", "pkg@next"), version, version},
		{"PyPI range", launching("uvx", "pkg>=1.0"), version, version},
		{"npm from another registry", launching("npx", "--registry", "https://npm.example.test", "-y", "pkg@1.0.0"), registry, registry},
		{"PyPI from another index", launching("uvx", "--index-url", "https://pypi.example.test/simple", "pkg==1.0.0"), registry, registry},
		{"npm from GitHub", launching("npx", "-y", "github:acme/pkg"), registry, registry},
		{"PyPI from git", launching("uvx", "--from", "git+https://git.example.test/x.git", "x"), registry, registry},
		{"a launch not read to the end", launching("uvx", "--with", "other", "pkg==1.0.0"), unread, unread},
		{"no package", launching("node", "server.js"), nil, nil},
		{"no launch", &model.Extension{Kind: model.KindSkill}, nil, nil},
	} {
		for online, want := range map[Online]*i18n.Msg{OnlineNone: nil, OnlineOff: tc.off, OnlineOn: tc.on} {
			if got := notAsked(tc.ext, online); got != want {
				t.Errorf("%s, online %d: %v, want %v", tc.name, online, got, want)
			}
			// The line of Overview counts the package exactly when its card has the note.
			lines := NotAskedLines(uk, []clients.AppResult{{Extensions: []model.Extension{*tc.ext}}}, online, i18n.LookupsOffWhereTUI)
			if (len(lines) == 1) != (want != nil) || len(lines) == 1 && !strings.HasPrefix(lines[0], "1 пакет не звірено з базами шкідливих пакетів: ") {
				t.Errorf("%s, online %d: lines %q", tc.name, online, lines)
			}
			if len(lines) == 1 && strings.Contains(lines[0], "Увімкнути") != (want == i18n.NoteLookupsOff) {
				t.Errorf("%s, online %d: the promise in %q", tc.name, online, lines[0])
			}
		}
	}
}

// Packages are counted each once: two records of one package, two spellings of one PyPI name.
func TestNotAskedLinesCountEachPackageOnce(t *testing.T) {
	apps := []clients.AppResult{{Extensions: []model.Extension{
		*launching("npx", "-y", "a@^1.0.0"), *launching("npx", "-y", "a@next"), *launching("npx", "-y", "b@next"),
		*launching("uvx", "My_Pkg>=1"), *launching("uvx", "my-pkg>=2"),
		*launching("npx", "-y", "c@1.0.0"), *launching("npx", "c@1.0.0"),
	}}}
	got := NotAskedLines(uk, apps, OnlineOff, i18n.LookupsOffWhereTUI)
	if len(got) != 2 || !strings.HasPrefix(got[0], "1 пакет ") || !strings.HasPrefix(got[1], "3 пакети ") {
		t.Errorf("%q", got)
	}
}
