package clients

import (
	"bytes"
	"errors"
	"io/fs"
	"path/filepath"
	"strings"

	"go.yaml.in/yaml/v3"

	"github.com/gitua-dev/purrmit/internal/model"
	"github.com/gitua-dev/purrmit/internal/sanitize"
)

// Limits for skill folders: both guard against a hostile or runaway directory.
const (
	maxSkillsPerDir   = 2000
	maxFrontmatterLen = 64 << 10
)

// SkillFile is the file that makes a folder a skill, in every app that follows the convention.
const SkillFile = "SKILL.md"

// SkillMeta is what the frontmatter of a SKILL.md says about the skill.
type SkillMeta struct {
	Name        string
	Description string
	RawName     string
}

// ParseSkill splits a SKILL.md into its frontmatter and its text. A file without frontmatter,
// or with frontmatter that is not valid YAML, is still a skill: ok is false, meta is empty and
// body is the whole file. It never panics, whatever the input.
func ParseSkill(data []byte) (meta SkillMeta, body string, ok bool) {
	text := strings.TrimPrefix(string(data), "\ufeff")
	whole := text
	first, rest, found := strings.Cut(text, "\n")
	if !found || strings.TrimRight(first, " \t\r") != "---" {
		return meta, whole, false
	}
	// The frontmatter is a slice of the text up to its closing line; every line counts against
	// the limit before it is taken, the last one included.
	var front string
	for off := 0; ; {
		line, _, more := strings.Cut(rest[off:], "\n")
		if t := strings.TrimRight(line, " \t\r"); t == "---" || t == "..." {
			front, rest = rest[:off], rest[off+len(line):]
			if more {
				rest = rest[1:]
			}
			break
		}
		if !more || off+len(line)+1 > maxFrontmatterLen {
			return meta, whole, false
		}
		off += len(line) + 1
	}
	var raw struct {
		Name        any `yaml:"name"`
		Description any `yaml:"description"`
	}
	if strings.TrimSpace(front) == "" {
		return meta, rest, true
	}
	if !decodeYAML([]byte(front), &raw) {
		return meta, whole, false
	}
	if s, isString := raw.Name.(string); isString {
		meta.RawName = s
		meta.Name = sanitize.Line(s)
	}
	if s, isString := raw.Description.(string); isString {
		meta.Description = sanitize.Line(s)
	}
	return meta, rest, true
}

// decodeYAML guards the YAML library: an attacker-influenced file must not take purrmit down.
// The text is first composed into nodes, which takes time in proportion to its length, and a
// mapping with a repeated key is refused there: the library's own check of repeated keys compares
// every key with every other and formats an error for each repeat, so a few thousand repeated
// lines would take seconds. The same check compares every pair of distinct keys, so a mapping
// with more keys than any real frontmatter holds is refused too. Decoding the checked nodes then
// finds no repeat and few keys.
func decodeYAML(data []byte, out any) (ok bool) {
	defer func() {
		if recover() != nil {
			ok = false
		}
	}()
	var doc yaml.Node
	if err := yaml.NewDecoder(bytes.NewReader(data)).Decode(&doc); err != nil {
		return false
	}
	keys := 0
	if !uniqueKeys(&doc, 0, &keys) {
		return false
	}
	return doc.Decode(out) == nil
}

// Bounds of uniqueKeys: the library refuses deeper nesting on its own; a frontmatter holds tens
// of keys, not thousands.
const (
	maxYAMLDepth = 10000
	maxYAMLKeys  = 1000
)

// uniqueKeys reports that no mapping under n repeats a plain key and that all mappings together
// hold at most maxYAMLKeys keys (counted in keys). Alias nodes are not followed: the library
// checks what they point to where they are defined.
func uniqueKeys(n *yaml.Node, depth int, keys *int) bool {
	if n == nil || depth > maxYAMLDepth {
		return depth <= maxYAMLDepth
	}
	if n.Kind == yaml.MappingNode {
		if *keys += len(n.Content) / 2; *keys > maxYAMLKeys {
			return false
		}
		seen := make(map[string]bool, len(n.Content)/2)
		for i := 0; i+1 < len(n.Content); i += 2 {
			if k := n.Content[i]; k.Kind == yaml.ScalarNode {
				key := k.ShortTag() + "\x00" + k.Value
				if seen[key] {
					return false
				}
				seen[key] = true
			}
		}
	}
	for _, c := range n.Content {
		if !uniqueKeys(c, depth+1, keys) {
			return false
		}
	}
	return true
}

// ReadSkills adds every skill folder directly under dir: a sub-folder (or a link to one) that
// holds a SKILL.md, up to maxSkillsPerDir entries (a folder with more is a Problem that says so).
// The skill is named after its folder, as the apps do. A SKILL.md that is
// there but cannot be read as a file (a pipe, a device, no permission, too big) still makes a
// skill: one whose text purrmit could not read, which the reading of its folder names. A missing
// dir is normal. project is the project folder for project scope, "" otherwise.
func (c *Context) ReadSkills(dir string, scope model.Scope, project string) {
	entries, err := c.Env.ReadDir(dir)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		c.look(dir, LookMissing)
		return
	case err != nil:
		c.look(dir, LookUnreadable)
		return
	}
	c.look(dir, LookFound)
	if len(entries) > maxSkillsPerDir {
		// What lies past the limit is not read, and is said: never "nothing there".
		entries = entries[:maxSkillsPerDir]
		c.res.Problems = append(c.res.Problems, Problem{File: dir, SkillsCut: maxSkillsPerDir})
	}
	for _, entry := range entries {
		folder := filepath.Join(dir, entry.Name())
		data, err := c.Env.ReadFile(filepath.Join(folder, SkillFile))
		if err != nil {
			if _, serr := c.Env.Stat(filepath.Join(folder, SkillFile)); serr != nil {
				continue
			}
			data = nil
		}
		c.Add(skillRecord(entry.Name(), folder, scope, project, data))
	}
}

// skillRecord is the record of a skill folder named name at folder, from its SKILL.md (data; nil
// when it could not be read).
func skillRecord(name, folder string, scope model.Scope, project string, data []byte) model.Extension {
	meta, _, _ := ParseSkill(data)
	name = sanitize.Line(name)
	title := sanitize.Line(meta.Name)
	if title == name {
		title = ""
	}
	return model.Extension{
		Kind:        model.KindSkill,
		Name:        name,
		Title:       title,
		Scope:       scope,
		Project:     project,
		File:        folder,
		Description: meta.Description,
	}
}
