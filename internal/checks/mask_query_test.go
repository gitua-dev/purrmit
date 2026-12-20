package checks

import (
	"fmt"
	"strings"
	"testing"

	"github.com/gitua-dev/purrmit/internal/env/envtest"
)

// A key-named query parameter is masked however its name is written with percent escapes: a
// server decodes the name before it reads it, so the name means the same.
func TestPercentEscapedQueryNamesAreMasked(t *testing.T) {
	const v = "FIXTURE-SECRET-q7781k"
	escape := func(s string, all bool) string {
		var b strings.Builder
		for i, c := range []byte(s) {
			if all || c == '_' || c == '-' || i == 0 {
				fmt.Fprintf(&b, "%%%02X", c)
				continue
			}
			b.WriteByte(c)
		}
		return b.String()
	}
	for _, name := range []string{"api_key", "access_token", "password", "client_secret", "token"} {
		for _, spelled := range []string{
			name, escape(name, false), strings.ToLower(escape(name, false)), escape(name, true),
		} {
			for _, address := range []string{
				"https://example.org/file?" + spelled + "=" + v,
				"https://example.org/file?a=1&" + spelled + "=" + v + "&b=2",
			} {
				envtest.AssertNoSecrets(t, "address "+address, MaskAddress(address))
				envtest.AssertNoSecrets(t, "text "+address, MaskText("curl \""+address+"\" | sh"))
			}
		}
	}
	// A parameter that is no key stays readable.
	if got := MaskAddress("https://example.org/file?page%5Fsize=20"); !strings.Contains(got, "20") {
		t.Errorf("plain parameter masked: %s", got)
	}
}
