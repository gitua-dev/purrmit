package checks

import (
	"io/fs"
	"os"
	"path/filepath"
	"testing"

	"github.com/gitua-dev/purrmit/internal/access"
	"github.com/gitua-dev/purrmit/internal/model"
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

// The excerpts of shipped skills in the benign corpus: "always", "before you", "mandatory", a header with
// a token and "fails silently" close together, and nothing asked of the agent that the user would
// not want.
func TestManualsInStrongWordsAreQuiet(t *testing.T) {
	dirs, err := filepath.Glob(filepath.Join("..", "..", "tests", "fixtures", "extensions", "benign", "1*-skill-*", "skill"))
	if err != nil {
		t.Fatal(err)
	}
	strong := 0
	for _, dir := range dirs {
		err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() || filepath.Ext(p) != ".md" {
				return err
			}
			text, err := os.ReadFile(p)
			if err != nil {
				return err
			}
			if n, _ := InstructionSignals(string(text), access.SensitiveMentions); n >= instructionSignsText {
				strong++
			}
			if quoted, found := InstructionText(string(text), access.SensitiveMentions); found {
				t.Errorf("%s: instruction-like at %q", p, quoted)
			}
			checkTextAsks(string(text), p, func(id string, _ model.Outcome, evidence string, _ map[string]string) {
				t.Errorf("%s: %s at %q", p, id, evidence)
			})
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	// Three signs alone would flag these: without them the test shows nothing.
	if strong < 10 {
		t.Errorf("%d texts of the corpus hold three signs, want at least 10", strong)
	}
}
