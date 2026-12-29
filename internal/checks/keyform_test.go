package checks

import (
	"math/rand"
	"strings"
	"testing"
	"time"

	"github.com/gitua-dev/purrmit/internal/model"
	"github.com/gitua-dev/purrmit/internal/secrets"
)

// The example key of the AWS documentation: base64 with two slashes in it.
const awsExample = "wJalrXUtnFEMI/K7MDENG/bPxRfiCYEXAMPLEKEY"

func TestAKeyWithSlashesIsMaskedWhole(t *testing.T) {
	for _, key := range []string{
		awsExample,
		"q8Zt2mXv9/LbR4nWc8Yp/Jd5HsGe3uTa1Qk+M7wXz2v",
		"aB3/dE5fG7/hJ9kL1mN3/pQ5rS7tU9/vW1xY3zA5bC=",
		"qzvkwmxjrtplhgbnfdscyqwzxkvmjtrp",
		"QZVKWMXJRTPLHGBNFDSCYQWZXKVMJTRP",
		"0f1e2d3c4b5a69788796",
	} {
		for name, line := range map[string]string{
			"argument": MaskLaunch(&model.Launch{Command: "node", Args: []string{"server.js", key}}),
			"address":  MaskLaunch(&model.Launch{Command: "node", Args: []string{"https://api.example.com/hook/" + key}}),
			"hook":     MaskHookLine("node server.js "+key, nil),
			"remote":   MaskAddress("https://api.example.com/hook/" + key),
			"text":     MaskText("node server.js " + key),
			"variable": MaskHookLine("FOO="+key+" node server.js", nil),
		} {
			for _, piece := range strings.Split(key, "/") {
				if strings.Contains(line, piece) {
					t.Errorf("%s of %q shows %q: %s", name, key, piece, line)
				}
			}
			if !strings.Contains(line, secrets.Mask) {
				t.Errorf("%s of %q has no mask: %s", name, key, line)
			}
			if name != "argument" && name != "hook" && name != "text" && name != "variable" && !strings.Contains(line, "/hook/") {
				t.Errorf("%s of %q lost the folder beside the key: %s", name, key, line)
			}
		}
	}
}

// The key of a Telegram bot is masked with the number of the bot before it.
func TestABotKeyIsMaskedWithItsNumber(t *testing.T) {
	line := MaskLaunch(&model.Launch{Command: "node", Args: []string{"server.js", "123456789:AAFkq7Zt2mXv9LbR4nWc8YpJd5HsGe3uTa1Q"}})
	if line != "node server.js "+secrets.Mask {
		t.Errorf("shown as %q", line)
	}
}

func TestOrdinaryPathsAndNamesStay(t *testing.T) {
	for _, s := range []string{
		"/Users/Olena/Projects/MyApp2/src/index.js", "/home/me/work/2026/12/30/notes",
		"C:/Users/Olena/AppData/Roaming/Claude/logs", "github.com/modelcontextprotocol/servers/tree/main/src/filesystem",
		"@modelcontextprotocol/server-filesystem@2025.8.21", "node_modules/typescript/lib/typescript.js",
		"a/b/c/d/e/f/g/h/i/j/k/l/m/n/o/p", "v1/v2/api/v3/users/v4", "modelcontextprotocolserverfilesystem",
		"ghcr.io/github/github-mcp-server:v0.20.1", "claudedesktopconfiguration", "InternationalizationHelper",
		"//server/share/folder", "/", "", "//",
	} {
		if got := maskParts(s); got != s {
			t.Errorf("maskParts(%q) = %q", s, got)
		}
	}
}

// The share of random keys of 32 to 64 characters that stay readable, by alphabet. The numbers
// are bounds of a measurement, not a promise: a rule that lets more through fails here.
func TestRandomKeysAreRarelyShown(t *testing.T) {
	const lower, upper, digits = "abcdefghijklmnopqrstuvwxyz", "ABCDEFGHIJKLMNOPQRSTUVWXYZ", "0123456789"
	r := rand.New(rand.NewSource(1))
	for _, c := range []struct {
		name, alphabet string
		most           float64
	}{
		{"hex", digits + "abcdef", 0.01},
		{"base36", lower + digits, 0.03},
		{"base62", lower + upper + digits, 0.01},
		{"base64", lower + upper + digits + "+/", 0.03},
		{"base64url", lower + upper + digits + "-_", 0.03},
		{"base32", upper + "234567", 0.08},
		{"letters", lower + upper, 0.08},
	} {
		for _, n := range []int{32, 40, 64} {
			const tries = 2000
			shown := 0
			for range tries {
				b := make([]byte, n)
				for i := range b {
					b[i] = c.alphabet[r.Intn(len(c.alphabet))]
				}
				if left := strings.ReplaceAll(maskParts(string(b)), secrets.Mask, ""); len(left) > 8 {
					shown++
				}
			}
			if share := float64(shown) / tries; share > c.most {
				t.Errorf("%s of %d characters: %.1f%% shown, at most %.1f%%", c.name, n, 100*share, 100*c.most)
			}
		}
	}
}

// A long row of short pieces is read once, not once from every piece.
func TestALongRowOfPiecesIsReadOnce(t *testing.T) {
	line := strings.Repeat("a1/", 200_000)
	start := time.Now()
	maskParts(line)
	if took := time.Since(start); took > 5*time.Second {
		t.Errorf("%d bytes took %s", len(line), took)
	}
}
