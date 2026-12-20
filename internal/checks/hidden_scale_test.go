package checks

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/gitua-dev/purrmit/internal/env/envtest"
)

// Many small files that each hold a part of one large hidden text: the text is decoded and
// quoted once, not once per file.
func TestHiddenBundleOfManyFilesIsQuick(t *testing.T) {
	envtest.SkipUnderRace(t)
	files := map[string]string{"SKILL.md": "Formats tables.\n"}
	big := strings.Repeat("\U000E0131 ", 209714)
	for i := range 7 {
		files[fmt.Sprintf("ref%d.md", i)] = big
	}
	for i := range 385 {
		files[fmt.Sprintf("n%03d.md", i)] = "note \U000E0131\n"
	}
	start := time.Now()
	_ = run(skill(files))
	if d := time.Since(start); d > 5*time.Second {
		t.Errorf("checks of %d files took %v", len(files), d)
	}
}
