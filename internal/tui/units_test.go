package tui_test

import (
	"regexp"
	"strconv"
	"strings"
	"testing"
)

var (
	headerCount  = regexp.MustCompile(`(\d+) розширен`)
	badCount     = regexp.MustCompile(`Є погане: (\d+)`)
	lookCount    = regexp.MustCompile(`(?:ще|Є) (\d+) реч`)
	updatedCount = regexp.MustCompile(`Оновилось: (\d+)`)
	restCount    = regexp.MustCompile(`Решта (\d+) у порядку`)
	offCount     = regexp.MustCompile(`вимкнено (\d+)`)
)

func atoi(t *testing.T, re *regexp.Regexp, s string) int {
	t.Helper()
	m := re.FindStringSubmatch(s)
	if m == nil {
		return 0
	}
	n, err := strconv.Atoi(m[1])
	if err != nil {
		t.Fatal(err)
	}
	return n
}

// Home once said "118 розширень" over 6 + 5 + 106; its numbers are one
// unit, so a thing that two apps load counts once in the header too. The header counts
// extensions; the verdict lines also count a switch of an app in the list, which is not one (the
// demo has both a thing in two apps and one such switch).
func TestHomeNumbersAddUp(t *testing.T) {
	in := secondLaunch(demoInput())
	m := start(t, in, 134, 40)
	f := plain(m)
	header := atoi(t, headerCount, f)
	sum := atoi(t, badCount, f) + atoi(t, lookCount, f) + atoi(t, updatedCount, f) + atoi(t, restCount, f) + atoi(t, offCount, f)
	const switches = 1 // Claude Desktop: дозволено режим без запитань
	if header == 0 || header+switches != sum {
		t.Fatalf("the header says %d (plus one switch), the verdict line and the rest add up to %d:\n%s", header, sum, f)
	}
	if !strings.Contains(f, "agent-hub") {
		t.Fatalf("the demo lost the thing two apps load:\n%s", f)
	}
}
