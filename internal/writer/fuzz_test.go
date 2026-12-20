package writer

import (
	"bytes"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/gitua-dev/purrmit/internal/formats"
)

// paths lists the path of every value of a tree (not the root), depth first, at most limit.
func paths(n *formats.Node, prefix Path, out *[]Path, limit int) {
	for i, it := range n.Items {
		if len(*out) >= limit {
			return
		}
		p := append(append(Path{}, prefix...), I(i))
		*out = append(*out, p)
		paths(it, p, out, limit)
	}
	for _, m := range n.Members {
		if len(*out) >= limit {
			return
		}
		p := append(append(Path{}, prefix...), K(m.Key))
		*out = append(*out, p)
		paths(m.Value, p, out, limit)
	}
}

func nodeAt(root *formats.Node, p Path) *formats.Node {
	chain, found, err := resolve(root, p)
	if err != nil || !found {
		return nil
	}
	if len(chain) == 0 {
		return root
	}
	return chain[len(chain)-1].node
}

// checkEdit makes a plan and fails on a refusal by verification: the splicer produced something
// other than the intended change, which a correct splicer never does.
func checkEdit(t *testing.T, src []byte, format formats.Format, edits ...Edit) {
	t.Helper()
	ed := edits[0]
	p, err := Make("/f", format, src, edits...)
	if err == nil {
		if bytes.Equal(p.After, src) && ed.Op == OpDelete {
			t.Fatalf("a delete changed nothing: %q", src)
		}
		return
	}
	if errors.Is(err, errVerify) || strings.Contains(err.Error(), "overlap") {
		t.Fatalf("op %d at %s (%d edits) on %q: %v", ed.Op, ed.Path, len(edits), src, err)
	}
	if !errors.Is(err, ErrUnsafe) && !errors.Is(err, ErrNotFound) {
		t.Fatalf("unexpected error kind: %v", err)
	}
}

func FuzzJSONEdit(f *testing.F) {
	for _, s := range []string{
		settings,
		"{\"a\": [1, 2, {\"b\": null}], \"c\": {}}",
		"{\n  // c\n  \"a\": 1, /* x */\n  \"b\": [\n    true,\n  ],\n}\n",
		"\ufeff{\r\n  \"mcpServers\": {\r\n    \"x\": {\"command\": \"y\", \"args\": []}\r\n  }\r\n}\r\n",
		"[1, [2, 3], {\"k\": \"v\"}]",
		"{\"a\":1,\"b\":2}",
		"{\n // detached\n \"a\": 1\n /* before comma */\n , // after comma\n \"b\": 2\n}",
	} {
		f.Add([]byte(s), uint16(0), uint8(0))
	}
	f.Fuzz(func(t *testing.T, src []byte, pick uint16, op uint8) {
		doc, err := formats.Parse(src, formats.JSONC)
		if err != nil {
			return
		}
		var all []Path
		paths(doc.Root, nil, &all, 200)
		if len(all) == 0 {
			return
		}
		target := all[int(pick)%len(all)]
		node := nodeAt(doc.Root, target)
		if node == nil {
			return
		}
		switch op % 6 {
		case 4:
			// Several additions to one object, one of them nested (a plan of hook undo).
			if node.Kind == formats.Object {
				checkEdit(t, src, formats.JSONC, Set(append(slices.Clone(target), K("n1")), Bool(true)),
					Set(append(slices.Clone(target), K("n2"), K("deep")), Strings("a")))
			}
		case 5:
			if node.Kind == formats.Array {
				checkEdit(t, src, formats.JSONC, Append(target, String("x")), Append(target, Object(Member{"k", Bool(true)})), Append(target, Strings()))
			}
		case 0:
			checkEdit(t, src, formats.JSONC, Delete(target))
		case 1:
			checkEdit(t, src, formats.JSONC, Set(target, Bool(false)))
		case 2:
			if node.Kind == formats.Object {
				checkEdit(t, src, formats.JSONC, Set(append(target, K("пурр\"новий")), Object(Member{"x", Strings("a", "б")})))
			}
		case 3:
			if node.Kind == formats.Array {
				checkEdit(t, src, formats.JSONC, Append(target, String("x")))
			}
		}
	})
}

func FuzzTOMLEdit(f *testing.F) {
	for _, s := range []string{
		codexConfig,
		"[[skills.config]]\npath = \"/a\"\nenabled = false\n\n[[skills.config]]\npath = \"/b\"\n",
		"\ufeffa = 1\r\n[t]\r\nx = \"y\" # c\r\n\r\n# about u\r\n[t.u]\r\nz = [1, 2]\r\n",
		"[s]\nk = \"\"\"\n# not a comment\n\"\"\"\n\n[s2]\nv = 1\n",
		"x.y = 1\n[a]\nb = { c = 1 }\n",
	} {
		f.Add([]byte(s), uint16(0), uint8(0))
	}
	f.Add([]byte("args = [\r\n '-y', # preserved\r\n \"a\", \"b\",\r\n]\r\n"), uint16(0), uint8(4))
	f.Fuzz(func(t *testing.T, src []byte, pick uint16, op uint8) {
		doc, err := formats.Parse(src, formats.TOML)
		if err != nil {
			return
		}
		var all []Path
		paths(doc.Root, nil, &all, 200)
		if len(all) == 0 {
			return
		}
		target := all[int(pick)%len(all)]
		node := nodeAt(doc.Root, target)
		if node == nil {
			return
		}
		switch op % 5 {
		case 4:
			if node.Kind == formats.Array && len(node.Items) >= 2 {
				raw, err := StringArrayText(doc, target)
				if err != nil {
					return
				}
				edits := []Edit{
					Set(append(slices.Clone(target), I(0)), String("a#]")),
					Delete(append(slices.Clone(target), I(1))),
				}
				checkEdit(t, src, formats.TOML, edits...)
				plan, err := Make("/f", formats.TOML, src, edits...)
				if err != nil {
					return
				}
				old, err := RawTOMLStringArray(raw)
				if err != nil {
					t.Fatal("the original array could not be read back")
				}
				back, err := Make("/f", formats.TOML, plan.After, Set(target, old))
				if err != nil || !bytes.Equal(back.After, src) {
					t.Fatal("the original bytes were not restored")
				}
			}
		case 3:
			if node.Kind == formats.Array {
				checkEdit(t, src, formats.TOML, Set(target, Strings("a", "б]#\"'")))
			}
		case 0:
			checkEdit(t, src, formats.TOML, Delete(target))
		case 1:
			if node.Kind == formats.Object {
				checkEdit(t, src, formats.TOML, Set(append(target, K("enabled")), Bool(false)))
			} else {
				checkEdit(t, src, formats.TOML, Set(target, Bool(false)))
			}
		case 2:
			checkEdit(t, src, formats.TOML, AppendText("[[purrmit_fuzz.config]]\npath = \"/x\"\nenabled = false\n"))
		}
	})
}
