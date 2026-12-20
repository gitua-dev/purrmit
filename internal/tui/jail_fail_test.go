package tui

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/gitua-dev/purrmit/internal/env"
	"github.com/gitua-dev/purrmit/internal/i18n"
)

// A refusal of PURRMIT_WRITE_JAIL reads as its own line in both
// languages, whatever failure it came wrapped in, and never shows the raw error.
func TestJailRefusal(t *testing.T) {
	jail := fmt.Errorf("write: %w: %s", env.ErrOutsideJail, "/home/u/.claude.json")
	for _, err := range []error{
		jail,
		&WriteError{Fail: FailOther, Err: jail},
		&WriteError{Fail: FailHeld, Path: "/home/u/.claude.json", Err: jail},
		errors.Join(errors.New("rollback"), jail),
	} {
		fail, path := failOf(err)
		if fail != FailJail || path != "" {
			t.Errorf("failOf(%v) = %v %q", err, fail, path)
		}
		for _, lines := range [][]Words{failLines(fail, path, err), writeFailLines(fail, path, err), failLines(FailOther, "", err)} {
			for lang, want := range map[i18n.Lang]string{
				i18n.UK: "Файл поза тестовою папкою, якою обмежено цей запуск. Файл не змінено.",
				i18n.EN: "The file is outside the test folder for this run. It was left unchanged.",
			} {
				loc := i18n.Loc{Lang: lang}
				var got []string
				for _, l := range lines {
					got = append(got, l(loc))
				}
				text := strings.Join(got, "\n")
				if text != want || strings.Contains(text, "sandbox root") {
					t.Errorf("%s: %q, want %q", lang, text, want)
				}
			}
		}
	}
}
