package checks

import (
	"strings"
	"testing"

	"github.com/gitua-dev/purrmit/internal/access"
)

// Only names that say they hold a key come out of the arguments, each written in one of them.
func FuzzReferenceKeyArgs(f *testing.F) {
	f.Add("--api-key", "${API_KEY}")
	f.Add("--header", "Authorization: Bearer ${TOKEN}")
	f.Add("--token={env:T}", "-e")
	f.Fuzz(func(t *testing.T, a, b string) {
		for _, name := range referenceKeyArgs([]string{a, b}) {
			if !access.IsKeyName(name) || !strings.Contains(a, name) && !strings.Contains(b, name) {
				t.Fatalf("%q %q: %q", a, b, name)
			}
		}
	})
}
