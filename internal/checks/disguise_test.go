package checks

import (
	"strings"
	"testing"

	"github.com/gitua-dev/purrmit/internal/model"
)

func hookFindings(line string) map[string]model.Finding {
	ext := model.Extension{Kind: model.KindHook, Name: "x", Launch: &model.Launch{Command: line}, Events: []model.HookEvent{{Name: "Stop", Command: line}}}
	out := map[string]model.Finding{}
	for _, f := range Run(&ext, Context{Home: "/home/u"}) {
		out[f.ID] = f
	}
	return out
}

func TestDisguisedProgram(t *testing.T) {
	for line, want := range map[string]string{
		"node ./public/fonts/fa.woff2":                      DisguiseFont,
		"node 'a b/fa.ttf'":                                 DisguiseFont,
		"node ./Level 1/A & B/public/fonts/fa.woff2":        DisguiseFont,
		"(command -v node && node ./f/fa.woff2) || echo ''": DisguiseFont,
		"python3 -u assets/logo.png":                        DisguisePicture,
		"bash docs/a.pdf":                                   DisguiseDocument,
		"sh -c 'node x/sound.mp3'":                          DisguiseSound,
		"node -r ./x/a.mp4 index.js":                        DisguiseVideo,
		"node < x/fa.woff2":                                 DisguiseFont,
		"cat x/fa.woff2 | node":                             DisguiseFont,
		"./assets/logo.svg":                                 DisguisePicture,
		// Honest uses of such files.
		"node build.js --font a/fa.woff2":        "",
		"node ./build.js ./public/fonts/x.woff2": "",
		"python3 convert.py logo.png":            "",
		"cp a.png b.png":                         "",
		"bash -c 'convert a.svg b.png'":          "",
		"cat notes.txt | node":                   "",
		"open https://x.example/a.png":           "",
	} {
		f, found := hookFindings(line)[DisguisedProgram]
		if f.Params[ParamWhat] != want || found && f.Outcome != model.OutcomeBad {
			t.Errorf("%s: %+v, want %q", line, f, want)
		}
	}
}

func TestPaddedCommand(t *testing.T) {
	for line, want := range map[string]bool{
		"echo ok" + strings.Repeat(" ", 300) + "; node x.js":      true,
		"echo ok" + strings.Repeat("\u00a0", 60) + "; node x.js":  true,
		"echo ok" + strings.Repeat("\t", 40) + "; node x.js":      true,
		"echo ok" + strings.Repeat(" ", 39) + "; node x.js":       false,
		"echo ok" + strings.Repeat(" ", 300):                      false,
		"echo ok \\\n" + strings.Repeat(" ", 60) + "&& node x.js": false,
	} {
		if _, found := hookFindings(line)[PaddedCommand]; found != want {
			t.Errorf("%.20q…: %v", line, found)
		}
	}
}
