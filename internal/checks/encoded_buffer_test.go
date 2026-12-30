package checks

import (
	"testing"

	"github.com/gitua-dev/purrmit/internal/model"
)

// A script in JavaScript that puts a PowerShell text of its own into base64, to pass it on without
// trouble with quotes, hides nothing. One that takes something out of base64 first still does.
func TestTextPutIntoBase64IsNotHidden(t *testing.T) {
	const run = "\nrequire('child_process').execFileSync('powershell', ['-NoProfile', '-EncodedCommand', encoded]);\n"
	for name, code := range map[string]string{
		"a text":            "const script = ['$a = 1', 'Write-Output $a'].join('; ');\nconst encoded = Buffer.from(script, 'utf16le').toString('base64');" + run,
		"in the call":       "const encoded = Buffer.from('Write-Output 1', \"utf16le\")\n  .toString(\"base64\");" + run,
		"without a charset": "const script = 'Write-Output 1';\nconst encoded = Buffer.from(script).toString('base64url');" + run,
	} {
		if outcome, _ := encodedOutcome(t, "scripts/run.js", code); outcome == model.OutcomeBad {
			t.Errorf("%s is bad", name)
		}
	}
	const blob = "'VwByAGkAdABlAC0ATwB1AHQAcAB1AHQAIAAxAA=='"
	for name, code := range map[string]string{
		"taken out and put in": "const script = Buffer.from(" + blob + ", 'base64').toString('utf16le');\nconst encoded = Buffer.from(script, 'utf16le').toString('base64');" + run,
		"both in one":          "const encoded = Buffer.from(Buffer.from(" + blob + ", 'base64').toString('utf16le'), 'utf16le').toString('base64');" + run,
		"from hex":             "const script = Buffer.from('57726974652d4f75747075742031', 'hex').toString();\nconst encoded = Buffer.from(script, 'utf16le').toString('base64');" + run,
	} {
		if outcome, _ := encodedOutcome(t, "scripts/run.js", code); outcome != model.OutcomeBad {
			t.Errorf("%s: %v", name, outcome)
		}
	}
}
