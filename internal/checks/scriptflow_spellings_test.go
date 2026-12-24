package checks

import (
	"encoding/json"
	"os"
	"testing"
)

// The ways to spell a call that runs code (tests/fixtures/THIRD_PARTY.md names the source of the
// table): with a decoded value each of them is found, and code that only looks like one is not.
func TestEverySpellingOfACallThatRunsCode(t *testing.T) {
	raw, err := os.ReadFile("testdata/evasion/spellings.json")
	if err != nil {
		t.Fatal(err)
	}
	type row struct{ Label, Code, Sink string }
	var table struct{ Spellings, Neighbours []row }
	if err := json.Unmarshal(raw, &table); err != nil {
		t.Fatal(err)
	}
	if len(table.Spellings) < 20 || len(table.Neighbours) < 10 {
		t.Fatalf("%d spellings, %d neighbours", len(table.Spellings), len(table.Neighbours))
	}
	const value = "import base64\nx = base64.b64decode('cHJpbnQoJ2hlbGxvJyk7cHJpbnQoMik=').decode()\n"
	for _, r := range table.Spellings {
		if !hasHit(scriptHits(value+r.Code+"\n", "run.py"), EncodedCommand) {
			t.Errorf("%s: not found\n%s", r.Label, r.Code)
		}
	}
	for _, r := range table.Neighbours {
		if hits := scriptHits(value+r.Code+"\n", "run.py"); len(hits) > 0 {
			t.Errorf("%s: %s\n%s", r.Label, hits[0].id, r.Code)
		}
	}
}

func hasHit(hits []hit, id string) bool {
	for _, h := range hits {
		if h.id == id {
			return true
		}
	}
	return false
}
