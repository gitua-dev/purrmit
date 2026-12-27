package present

import (
	"testing"

	"github.com/gitua-dev/purrmit/internal/i18n"
	"github.com/gitua-dev/purrmit/internal/model"
	"github.com/gitua-dev/purrmit/internal/project"
)

// Two events are one moment for merging exactly when the words for them are the same: a row never
// says one time for commands of two.
func TestMomentsAreTheWordsForThem(t *testing.T) {
	loc := i18n.Loc{Lang: i18n.EN}
	var events []model.HookEvent
	for name := range i18n.ProjectWhen {
		for _, matcher := range []string{"", "*", "Write|Edit", "Bash"} {
			events = append(events, model.HookEvent{Name: name, Matcher: matcher})
		}
	}
	for _, a := range events {
		for _, b := range events {
			words := eventWhen(loc, a) == eventWhen(loc, b)
			if moment := project.Moment(a) == project.Moment(b); moment != words {
				t.Fatalf("%s %q and %s %q: one moment %v, the same words %v (%q, %q)",
					a.Name, a.Matcher, b.Name, b.Matcher, moment, words, eventWhen(loc, a), eventWhen(loc, b))
			}
		}
	}
}
