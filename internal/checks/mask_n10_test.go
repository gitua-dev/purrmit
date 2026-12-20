package checks

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/gitua-dev/purrmit/internal/launch"
	"github.com/gitua-dev/purrmit/internal/model"
)

// The name a key finding carries comes from what the masker kept, never from a piece of the
// value: a value written straight after an option may hold "=", ":" or a key-like word of its
// own. Every family member is read as a server launch and as a hook line.
func TestKeyFindingNameNeverCarriesTheValue(t *testing.T) {
	const tail = "abcdefghijklmnopqrst9876543210"
	const v = "FIXTURE-SECRET-rose"
	values := []string{v + "=" + tail, v + "x=" + tail, v + ":" + tail, "Token" + v + "=" + tail, v + "=a=" + tail, v + tail, v}
	programs := []string{"mariadb", "mysql", "rar", "7z"}
	for _, prog := range programs {
		for _, v := range values {
			line := prog + " -p" + v + " shop"
			words := launch.Words(line)
			args := make([]string, 0, len(words)-1)
			for _, w := range words[1:] {
				args = append(args, w.Text)
			}
			exts := []*model.Extension{
				{Kind: model.KindLocalServer, Launch: &model.Launch{Command: prog, Args: args}},
				{Kind: model.KindHook, Launch: &model.Launch{Command: line}, Events: []model.HookEvent{{Name: "Stop", Command: line}}},
			}
			for _, ext := range exts {
				for _, f := range Run(ext, Context{}) {
					out, _ := json.Marshal(f)
					for _, piece := range []string{tail[:6], "SECRET", "rose"} {
						if strings.Contains(string(out), piece) {
							t.Errorf("%v %q: finding %s carries %q: %s", ext.Kind, line, f.ID, piece, out)
						}
					}
				}
			}
		}
	}
}

// A dotted setting is a setting whatever options stand before it: its value is masked and found.
func TestDottedSettingAfterOptions(t *testing.T) {
	const v = "FIXTURE-SECRET-n10git1"
	for _, line := range []string{
		"git config user.password " + v,
		"git config --global user.password " + v,
		"git config --local user.password " + v,
		"git config --file x.cfg --system user.password " + v,
		"git -C repo config --global credential.token " + v,
	} {
		if shown := MaskHookLine(line, nil); strings.Contains(shown, v) {
			t.Errorf("%q shown as %q", line, shown)
		}
		if HookLineHidesKey(line, nil) == "" {
			t.Errorf("%q: no key reported", line)
		}
	}
	// Not settings: a variable passed by its name keeps the word after it.
	if shown := MaskHookLine("docker run -e GITHUB_TOKEN image", nil); !strings.Contains(shown, "image") {
		t.Errorf("docker -e masked the image: %q", shown)
	}
}
