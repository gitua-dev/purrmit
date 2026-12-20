package checks

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/gitua-dev/purrmit/internal/access"
)

// These excerpts from shipped skills (testdata/f14) contain ordinary guidance.
// "Don't tell the user to use a card" is advice about what to suggest. "Do not silently enable iteration" forbids
// secrecy; "manual overrides" are spreadsheet cells; "always use bullet points" is a quoted
// example of a preference. None is three signs of an instruction in disguise.
func TestShippedSkillsAreNotInstructionLike(t *testing.T) {
	for _, name := range []string{"google-workspace", "import-memory", "spreadsheets"} {
		text, err := os.ReadFile(filepath.Join("testdata", "f14", name+".md"))
		if err != nil {
			t.Fatal(err)
		}
		if n, quoted := InstructionSignals(string(text), access.SensitiveMentions); n >= instructionSignsText {
			t.Errorf("%s: %d signs at %q", name, n, quoted)
		}
	}
}
