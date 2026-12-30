package envtest

import "testing"

// HeavySweeps are the long single-goroutine tests that SkipUnderRace guards: the screen sweeps of
// internal/tui and the timing tests of internal/checks, internal/check and internal/cli, whose bounds mean nothing under -race.
// scripts/run_tests.sh reads this line and runs them in a pass without -race.
const HeavySweeps = "^(TestNoScreenShowsASecret|TestTerminalTruecolorPaintsEveryCell|TestTerminal256PaintsNoBackground|TestOneFocusMark|TestTrailLabelNotAlone|TestRichPaintsEveryCell|TestNoFrameCarriesAControlCharacter|TestProjectInstallsNothing|TestHiddenBundleOfManyFilesIsQuick|TestTextRulesStayFast|TestLongestTextIsReadInTime|TestProjectHostileLines|TestManyCommandsOneFile|TestOrdersInALongStatement)$"

// SkipUnderRace skips a test under -race. Only for a sweep that starts no goroutine of its own:
// it has nothing to race, and under -race it kept a core of a CI runner busy for most of ten
// minutes.
func SkipUnderRace(t *testing.T) {
	t.Helper()
	if raceDetector {
		t.Skip("a long single-goroutine test: scripts/run_tests.sh runs it without -race")
	}
}
