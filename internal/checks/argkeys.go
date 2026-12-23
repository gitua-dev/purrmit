package checks

import (
	"slices"
	"strings"

	"github.com/gitua-dev/purrmit/internal/access"
	"github.com/gitua-dev/purrmit/internal/model"
)

// CountArgumentKeys adds to the line of keys what the command line and the address pass on top
// of the variables of the settings: the keys the plain-text-key check found there, so a card
// never says "no keys" beside that finding, and a key-named argument given a variable. Only
// names are added, never a value. A line that already reaches every key stays as it is.
func CountArgumentKeys(ext *model.Extension) {
	line := ext.Access[model.LineSecrets]
	if line.Level != model.LevelNone && line.Detail.Kind != model.DetailKeys {
		return
	}
	names := slices.Clone(line.Detail.Values)
	add := func(name string) {
		if name != "" && !slices.Contains(names, name) {
			names = append(names, name)
		}
	}
	for _, f := range ext.Findings {
		if f.ID == SecretPlaintext || f.ID == SecretLooksLike {
			add(f.Params[ParamName])
		}
	}
	if ext.Launch != nil {
		for _, name := range referenceKeyArgs(ext.Launch.Args) {
			add(name)
		}
	}
	if len(names) == len(line.Detail.Values) {
		return
	}
	ext.Access[model.LineSecrets] = model.AccessLine{
		Level: model.LevelLimited, Source: model.SourceConfig,
		Detail: model.Detail{Kind: model.DetailKeys, Values: names},
	}
}

// referenceKeyArgs names the key-named arguments that are given a variable ("--api-key
// ${API_KEY}", "--header 'Authorization: Bearer ${TOKEN}'"): the key is passed, though none is
// written in the settings. An argument that names a file or an address of a key is left out.
func referenceKeyArgs(args []string) []string {
	var out []string
	for i, arg := range args {
		name, value := "", arg
		if n, v, ok := strings.Cut(arg, "="); ok && (strings.HasPrefix(n, "-") || plainName(n)) {
			name, value = n, v
		} else if i > 0 && separateValueFlag(args[i-1]) && flagAlone(args[i-1]) {
			name = args[i-1]
		}
		if n, v, ok := strings.Cut(value, ": "); ok && !strings.ContainsAny(n, " \t/") && access.IsKeyName(n) {
			name, value = n, v
		}
		label := strings.TrimLeft(name, "-")
		if access.IsKeyName(label) && !placeFlag(label) && HasReferenceSyntax(value) {
			out = append(out, label)
		}
	}
	return out
}
