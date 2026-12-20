package tui_test

import (
	"strings"
	"testing"

	"github.com/gitua-dev/purrmit/internal/check"
	"github.com/gitua-dev/purrmit/internal/demo"
)

func TestInstallRefusalMessages(t *testing.T) {
	for _, tc := range []struct {
		reason check.NotInstallable
		locale string
		want   string
	}{
		{check.NotPlatformBuild, localeUK, "Пакет має збірки для різних систем. Перевірено лише одну, тож purrmit його не ставить."},
		{check.NotPlatformBuild, localeEN, "The package has builds for different systems. Only one was checked, so purrmit does not install it."},
		// A source-only release has its own words.
		{check.NotSourceOnly, localeUK, "Пакет збирається на твоєму комп'ютері під час встановлення. Перевірено лише вихідні файли, тож purrmit його не ставить."},
		{check.NotSourceOnly, localeEN, "The package is built on your computer during install. Only its source files were checked, so purrmit does not install it."},
		{check.NotSkillPaths, localeUK, "У скілі є імена файлів, які збігаються або недопустимі на окремих системах, тож purrmit його не ставить."},
		{check.NotSkillPaths, localeEN, "The skill has file names that clash or are invalid on certain systems, so purrmit does not install it."},
	} {
		t.Run(tc.reason.Code()+"/"+tc.locale, func(t *testing.T) {
			c := installCase{name: tc.reason.Code(), link: demo.LinkOK, fake: notOffer(tc.reason), screen: "check:result"}
			for _, size := range [][2]int{{120, 36}, {80, 24}} {
				m := runInstallCase(t, c, size[0], size[1], tc.locale, nil)
				frame := strings.ReplaceAll(plain(m), "│", " ")
				if !strings.Contains(strings.Join(strings.Fields(frame), " "), tc.want) {
					t.Errorf("at %dx%d, want %q in frame:\n%s", size[0], size[1], tc.want, plain(m))
				}
			}
		})
	}
}
