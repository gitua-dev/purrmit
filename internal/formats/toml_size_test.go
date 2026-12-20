package formats

import (
	"fmt"
	"strings"
	"testing"
	"time"
)

// A TOML file over the limit is refused at once instead of being parsed for minutes.
func TestTOMLOverTheLimitIsRefusedQuickly(t *testing.T) {
	var b strings.Builder
	for i := 0; b.Len() <= maxTOML; i++ {
		fmt.Fprintf(&b, "k%d = 1\n", i)
	}
	start := time.Now()
	if _, err := Parse([]byte(b.String()), TOML); err == nil {
		t.Fatal("a TOML file over the limit was parsed")
	}
	if d := time.Since(start); d > time.Second {
		t.Fatalf("refusing took %v", d)
	}
	if _, err := Parse([]byte("a = 1\n[b]\nc = \"d\"\n"), TOML); err != nil {
		t.Fatal(err)
	}
}
