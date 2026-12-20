package clients

import (
	"fmt"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/gitua-dev/purrmit/internal/env/envtest"
	"github.com/gitua-dev/purrmit/internal/model"
)

func TestParseSkill(t *testing.T) {
	tests := []struct {
		name, in, wantName, wantDesc, wantBody string
		ok                                     bool
	}{
		{"plain", "---\nname: pdf\ndescription: Reads PDF files.\n---\n# Body\n", "pdf", "Reads PDF files.", "# Body\n", true},
		{"folded description", "---\nname: purrmit-check\ndescription: Use BEFORE installing (an MCP server, a skill, a\n  plugin, a hook) from a link.\n---\nBefore you install\n", "purrmit-check", "Use BEFORE installing (an MCP server, a skill, a plugin, a hook) from a link.", "Before you install\n", true},
		{"crlf and bom", "\ufeff---\r\nname: x\r\ndescription: \"quoted: yes\"\r\n---\r\nbody", "x", "quoted: yes", "body", true},
		{"block scalar", "---\nname: x\ndescription: |\n  line one\n  line two\n---\n", "x", "line one line two", "", true},
		{"extra keys and nesting", "---\nname: x\ndescription: d\nlicense: MIT\nallowed-tools: [Bash, Read]\nmetadata:\n  a: 1\n---\nb", "x", "d", "b", true},
		{"escapes in values", "---\nname: \"x\\e[31m\"\ndescription: \"a\\u202eb\"\n---\n", "x", "ab", "", true},
		{"wrong types", "---\nname: [a, b]\ndescription: {k: v}\n---\nb", "", "", "b", true},
		{"no frontmatter", "# Just text\n", "", "", "# Just text\n", false},
		{"unclosed frontmatter", "---\nname: x\n", "", "", "---\nname: x\n", false},
		{"broken yaml", "---\nname: [unclosed\n---\nbody\n", "", "", "---\nname: [unclosed\n---\nbody\n", false},
		{"empty file", "", "", "", "", false},
		{"dashes only", "---\n---\n", "", "", "", true},
	}
	for _, tt := range tests {
		meta, body, ok := ParseSkill([]byte(tt.in))
		if meta.Name != tt.wantName || meta.Description != tt.wantDesc || body != tt.wantBody || ok != tt.ok {
			t.Errorf("%s: got (%q, %q, %q, %v), want (%q, %q, %q, %v)", tt.name,
				meta.Name, meta.Description, body, ok, tt.wantName, tt.wantDesc, tt.wantBody, tt.ok)
		}
	}
}

func FuzzParseSkill(f *testing.F) {
	for _, seed := range []string{
		"---\nname: pdf\ndescription: Reads PDF files.\n---\n# Body\n", "---\n", "---\n---\n", "",
		"---\nname: &a [*a, *a]\n---\n", "---\n? [a]\n: b\n---\n", "---\nname: !!binary aGk=\n---\n",
		"\ufeff---\r\nname: x\r\n...\r\nbody", "---\n\tname: x\n---\n", "---\nname: |\n  a\n---",
	} {
		f.Add([]byte(seed))
	}
	f.Fuzz(func(t *testing.T, data []byte) {
		meta, body, ok := ParseSkill(data)
		if !ok && (meta != SkillMeta{}) {
			t.Fatalf("meta without ok: %+v", meta)
		}
		if len(body) > len(data) {
			t.Fatalf("body longer than the file")
		}
		for _, s := range []string{meta.Name, meta.Description} {
			if strings.ContainsAny(s, "\x1b\n\r\x00") {
				t.Fatalf("meta is not sanitized: %q", s)
			}
		}
	})
}

func TestReadSkills(t *testing.T) {
	e := envtest.Home(t, "skills-basic")
	res := AppResult{}
	ctx := &Context{Env: e, Spec: Spec{ID: "claude-code"}, res: &res}
	dir := filepath.Join(e.Home, ".claude", "skills")
	ctx.ReadSkills(dir, model.ScopeUser, "")
	ctx.ReadSkills(filepath.Join(e.Home, ".claude", "nope"), model.ScopeUser, "")

	var names []string
	for _, ext := range res.Extensions {
		names = append(names, ext.Name)
		if ext.Kind != model.KindSkill || ext.Scope != model.ScopeUser || ext.State != model.StateEnabled {
			t.Errorf("%s: %+v", ext.Name, ext)
		}
	}
	if want := []string{"broken-frontmatter", "mcp-builder", "webapp-testing"}; !reflect.DeepEqual(names, want) {
		t.Fatalf("skills = %v, want %v", names, want)
	}
	mcp := res.Extensions[1]
	if !strings.HasPrefix(mcp.Description, "Guide for creating high-quality MCP") {
		t.Errorf("description = %q", mcp.Description)
	}
	if mcp.File != filepath.Join(dir, "mcp-builder") || mcp.ID != "claude-code|user|~/.claude/skills/mcp-builder|mcp-builder" {
		t.Errorf("file %q id %q", mcp.File, mcp.ID)
	}
	if res.Extensions[0].Description != "" {
		t.Errorf("broken frontmatter must give no description: %q", res.Extensions[0].Description)
	}
	want := []Looked{{Path: dir, Status: LookFound}, {Path: filepath.Join(e.Home, ".claude", "nope"), Status: LookMissing}}
	if !reflect.DeepEqual(res.Looked, want) {
		t.Errorf("looked = %+v", res.Looked)
	}
}

// One description line longer than the frontmatter limit, closed right after, is refused like a
// long frontmatter of many lines.
func TestFrontmatterLimitCountsTheLastLine(t *testing.T) {
	long := "description: " + strings.Repeat("x", maxFrontmatterLen) + "\n"
	if _, _, ok := ParseSkill([]byte("---\nname: a\n" + long + "---\nbody")); ok {
		t.Error("a frontmatter over the limit was decoded")
	}
	meta, body, ok := ParseSkill([]byte("---\nname: a\ndescription: b\n---\nbody"))
	if !ok || meta.Name != "a" || meta.Description != "b" || body != "body" {
		t.Errorf("%+v %q %v", meta, body, ok)
	}
}

// Repeated or very many keys are refused before the YAML library's pairwise key check, which
// took tens of seconds on a 60 KB frontmatter of repeated lines.
func TestFrontmatterOfManyKeysIsRefusedQuickly(t *testing.T) {
	var unique strings.Builder
	for i := 0; unique.Len() < maxFrontmatterLen-1024; i++ {
		fmt.Fprintf(&unique, "k%x:\n", i)
	}
	for name, front := range map[string]string{
		"repeated empty keys": strings.Repeat("a:\n", (maxFrontmatterLen-1024)/3),
		"repeated keys":       strings.Repeat("k: 1\n", (maxFrontmatterLen-1024)/5),
		"nested repeats":      "meta:\n" + strings.Repeat("  a: 1\n", (maxFrontmatterLen-1024)/7),
		"many unique keys":    unique.String(),
	} {
		start := time.Now()
		if _, _, ok := ParseSkill([]byte("---\n" + front + "---\nbody")); ok {
			t.Errorf("%s: decoded", name)
		}
		if d := time.Since(start); d > 2*time.Second {
			t.Errorf("%s: took %v", name, d)
		}
	}
	meta, _, ok := ParseSkill([]byte("---\nname: a\ndescription: |\n  b\n  c\nmeta:\n  x: [1, 2]\n  y: {z: 1}\n---\nbody"))
	if !ok || meta.Name != "a" || meta.Description != "b\nc\n" && meta.Description != "b c" {
		t.Errorf("an ordinary frontmatter: %+v %v", meta, ok)
	}
	if _, _, ok := ParseSkill([]byte("---\nname: a\nname: b\n---\nbody")); ok {
		t.Error("a repeated key was decoded")
	}
}
