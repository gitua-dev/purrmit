package writer

import (
	"testing"

	"github.com/gitua-dev/purrmit/internal/formats"
)

// A table with a table below it that ends the file goes with the blank lines above its header,
// as a last table alone does: appending one and deleting it gives the bytes back (the undo of
// an install into Codex left one blank line behind).
func TestDeleteLastTableGroupRoundTrip(t *testing.T) {
	block := "[mcp_servers.n]\ncommand = \"npx\"\nargs = [\"-y\", \"n@1.0.0\"]\n\n[mcp_servers.n.env]\nK = \"v\"\n"
	for _, before := range []string{
		"model = \"o3\"\n",
		"model = \"o3\"\n\n",
		"model = \"o3\"",
		"[mcp_servers.a]\ncommand = \"a\"\n\n[mcp_servers.a.env]\nT = \"t\"\n",
		"model = \"o3\"\r\n\r\n[x]\r\ny = 1\r\n",
	} {
		add, err := Make("c.toml", formats.TOML, []byte(before), AppendText(block))
		if err != nil {
			t.Fatalf("%q: append: %v", before, err)
		}
		del, err := Make("c.toml", formats.TOML, add.After, Delete(Keys("mcp_servers", "n")))
		if err != nil {
			t.Fatalf("%q: delete: %v", before, err)
		}
		want := before
		switch want {
		case "model = \"o3\"":
			// A file without a final line break gets one with the append; the table takes only
			// the blank line the append put above it.
			want += "\n"
		case "model = \"o3\"\n\n":
			// A blank line the file already ended with is where the append put the table: it goes
			// with the table (the same tree; a lone last table did so before too).
			want = "model = \"o3\"\n"
		}
		if string(del.After) != want {
			t.Errorf("%q: after the round trip %q", before, del.After)
		}
	}
}
