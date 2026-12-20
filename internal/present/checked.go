package present

import (
	"time"

	"github.com/gitua-dev/purrmit/internal/i18n"
)

// CheckedAt says when the scan on screen was made: "перевірено о 14:32" today, "перевірено 4
// грудня, 14:32" another day (the day as Day words it). Both times are shown in now's zone.
func CheckedAt(loc i18n.Loc, at, now time.Time) string {
	at = at.In(now.Location())
	clock := at.Format("15:04")
	if day := Day(loc, at, now); day != loc.T(i18n.DateTodayOnly) {
		return loc.T(i18n.SidebarCheckedDay, i18n.Args{"day": day, "time": clock})
	}
	return loc.T(i18n.SidebarCheckedAt, i18n.Args{"time": clock})
}

// CheckedAtLines is CheckedAt for the narrow column of the sidebar: today one line, "перевірено о
// 14:32"; another day two, "перевірено 4 грудня" (or "перевірено вчора") and "о 14:32", so the
// time is never cut off.
func CheckedAtLines(loc i18n.Loc, at, now time.Time) []string {
	at = at.In(now.Location())
	clock := at.Format("15:04")
	day := Day(loc, at, now)
	if day == loc.T(i18n.DateTodayOnly) {
		return []string{loc.T(i18n.SidebarCheckedAt, i18n.Args{"time": clock})}
	}
	return []string{loc.T(i18n.SidebarCheckedOn, i18n.Args{"day": day}), loc.T(i18n.SidebarAtTime, i18n.Args{"time": clock})}
}
