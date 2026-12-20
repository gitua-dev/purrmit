package launch

import (
	"strings"
	"testing"
)

// Escapes, substitutions and operators as sh reads them, and the lines shells read differently.
func TestScan(t *testing.T) {
	cases := []struct {
		line  string
		words []string // "^" marks a first word, "|" after it its operator
		doubt bool
	}{
		{`PGPASSWORD=my\ v psql -c 'select 1'`, []string{"^PGPASSWORD=my v", "psql", "-c", "select 1"}, true},
		{`export API_KEY=first\;v`, []string{"^export", "API_KEY=first;v"}, true},
		{`export API_KEY=first\&v`, []string{"^export", "API_KEY=first&v"}, true},
		{`export API_KEY=first\|v`, []string{"^export", "API_KEY=first|v"}, true},
		{`TOKEN=$(echo v) ntfy publish done`, []string{"^TOKEN=$(echo v)", "ntfy", "publish", "done"}, false},
		{`TOKEN=$(echo "a b" | tr a b) ntfy`, []string{`^TOKEN=$(echo "a b" | tr a b)`, "ntfy"}, false},
		{"TOKEN=`echo v` ntfy", []string{"^TOKEN=`echo v`", "ntfy"}, true},
		{`API_KEY="a\" v" tool`, []string{`^API_KEY=a" v`, "tool"}, false},
		{`X=${HOME:-a b} tool`, []string{"^X=${HOME:-a b}", "tool"}, false},
		{"API_KEY=a\\\tv tool", []string{"^API_KEY=a\tv", "tool"}, true},
		{"curl -fsSL https://x.example \\\n  | sh", []string{"^curl", "-fsSL", "https://x.example", "^|sh"}, false},
		{`set API_KEY=a^&v&& tool`, []string{"^set", "API_KEY=a&v", "^&&tool"}, true},
		{`a |& b || c && d ; e & f`, []string{"^a", "^|&b", "^||c", "^&&d", "^;e", "^&f"}, false},
		{"a;;b ;& c", []string{"^a", "^;;b", "^;&c"}, false},
		{"a |\n b", []string{"^a", "^|b"}, false},
		{`C:\tools\hook.cmd \\srv\share "C:\Program Files\x.cmd"`, []string{`^C:\tools\hook.cmd`, `\\srv\share`, `C:\Program Files\x.cmd`}, false},
		{`echo \$(x) \"q\"`, []string{"^echo", "$(x)", `"q"`}, false},
		{`cat <<EOF`, []string{"^cat", "<<EOF"}, true},
		{`cat <<< "$X"`, []string{"^cat", "<<<", "$X"}, false},
		{`echo "open`, []string{"^echo", "open"}, true},
		{`echo $(open`, []string{"^echo", "$(open"}, true},
	}
	for _, c := range cases {
		ws, doubt := Scan(c.line)
		var got []string
		for _, w := range ws {
			mark := ""
			if w.First {
				mark = "^" + w.Sep
			}
			got = append(got, mark+w.Text)
			if raw := c.line[w.Start:w.End]; w.End <= w.Start || strings.TrimSpace(raw) != raw {
				t.Errorf("%q: word %q stands at %q", c.line, w.Text, raw)
			}
		}
		if strings.Join(got, "\n") != strings.Join(c.words, "\n") || doubt != c.doubt {
			t.Errorf("Scan(%q):\n%q doubt=%v\nwant:\n%q doubt=%v", c.line, got, doubt, c.words, c.doubt)
		}
	}
}

func TestSubstitutions(t *testing.T) {
	got := Substitutions("a$(b $(c) `d`)e`f`${g:-$(h)}")
	want := []string{"b $(c) `d`", "f"}
	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Errorf("Substitutions: %q, want %q", got, want)
	}
	if got := Substitutions("$(open"); len(got) != 1 || got[0] != "open" {
		t.Errorf("an open substitution: %q", got)
	}
}

// A key set through an escape or a substitution never names a hook.
func TestHookNameNeverFromAnEscapedValue(t *testing.T) {
	for _, line := range []string{
		`PGPASSWORD=my\ FIXTURE-SECRET psql -c 'select 1'`,
		`export API_KEY=first\;FIXTURE-SECRET`,
		`export API_KEY=first\&FIXTURE-SECRET`,
		`export API_KEY=first\|FIXTURE-SECRET`,
		`TOKEN=$(echo FIXTURE-SECRET) ntfy publish done`,
		"TOKEN=`echo FIXTURE-SECRET` ntfy publish done",
		`API_KEY="a\" FIXTURE-SECRET" tool`,
		"API_KEY=a\\\tFIXTURE-SECRET tool",
		"API_KEY=a\\\nFIXTURE-SECRET tool",
		`set API_KEY=a^&FIXTURE-SECRET&& tool`,
	} {
		key, name := HookProgram(line, nil)
		if strings.Contains(key, "FIXTURE") || strings.Contains(name, "FIXTURE") {
			t.Errorf("HookProgram(%q) = %q, %q", line, key, name)
		}
	}
}
