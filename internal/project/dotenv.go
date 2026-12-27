package project

import (
	"strings"

	"github.com/gitua-dev/purrmit/internal/formats"
)

// maxVariables bounds the variables taken from one file.
const maxVariables = 2000

// variables are the variables of a file of the project; one with more than are taken is told.
func (p *Project) variables(app, file string, data []byte) *formats.Node {
	out, cut := dotenv(data)
	if cut {
		p.notAll(app, file)
	}
	return out
}

// dotenv reads a file of variables: `NAME=value` a line, "export" before it and quotes around the
// value allowed, a line that starts with "#" a comment. A name written twice has its last value. cut:
// there are more names than are taken.
func dotenv(data []byte) (out *formats.Node, cut bool) {
	out = &formats.Node{Kind: formats.Object}
	at := map[string]int{}
	for _, line := range strings.Split(strings.TrimPrefix(string(data), "\ufeff"), "\n") {
		line = strings.TrimSpace(line)
		if rest, ok := strings.CutPrefix(line, "export "); ok {
			line = strings.TrimSpace(rest)
		}
		name, value, ok := strings.Cut(line, "=")
		name, value = strings.TrimSpace(name), strings.TrimSpace(value)
		if !ok || name == "" || strings.HasPrefix(name, "#") {
			continue
		}
		switch {
		case value == "":
		case value[0] == '"' || value[0] == '\'' || value[0] == '`':
			if end := strings.IndexByte(value[1:], value[0]); end >= 0 {
				value = value[1 : 1+end]
			}
		default:
			if i := strings.Index(value, " #"); i >= 0 {
				value = strings.TrimSpace(value[:i])
			}
		}
		if i, seen := at[name]; seen {
			out.Members[i].Value = text(value)
		} else if len(out.Members) < maxVariables {
			at[name] = len(out.Members)
			out.Members = append(out.Members, formats.Member{Key: name, Value: text(value)})
		} else {
			cut = true
		}
	}
	return out, cut
}
