package checks

import (
	"testing"

	"github.com/gitua-dev/purrmit/internal/launch"
	"github.com/gitua-dev/purrmit/internal/model"
)

// Lines real hooks of Cursor and Gemini CLI are written with: the name of the event given to a
// script is no name of a key, a switch that is on is no key, and options that leave the script as
// it is do not make the launch unknown.
func TestOrdinaryHookLinesAreCalm(t *testing.T) {
	for _, line := range []string{
		`node "../../harness/hooklog.cjs" cursor sessionStart project`,
		`node ./hook.mjs SessionEnd cursor`, `./hook.sh session_start cursor`,
		`MANAGED_SESSION_HOOK=1 gc prime --hook`,
		`"${CURSOR_PLUGIN_ROOT}/cursor/launch" session-start`,
		`node --disable-warning=ExperimentalWarning --experimental-strip-types .claude/scripts/a.ts`,
		`uv run --no-cache --no-project tools/hooks/cli.py --harness cursor`,
		`bash -c 'cd "${GEMINI_PROJECT_DIR:-.}" && bash .claude/hook.sh'`,
	} {
		if shown := MaskHookLine(line, nil); shown != line {
			t.Errorf("a word is hidden in %s: %s", line, shown)
		}
		for id := range findingIDs(Run(hookOf(line), Context{})) {
			t.Errorf("%s: %s", line, id)
		}
	}
}

// What looks alike and is not: a real key after such a word, a session's key, an option whose
// value would be taken for the script, a variable the line sets itself.
func TestHookLinesStillTold(t *testing.T) {
	const key = "ghp_0123456789abcdefghijABCDEFGHIJ012345"
	for line, id := range map[string]string{
		`node hook.js sessionStart ` + key:                              SecretPlaintext,
		`SESSION_TOKEN=` + key + ` node hook.js`:                        SecretPlaintext,
		`node hook.js --session abcdef`:                                 SecretPlaintext,
		`node --disable-warning /tmp/x.js a.js`:                         LaunchNotRead,
		`uv run --with evil a.py`:                                       LaunchNotRead,
		`GEMINI_PROJECT_DIR=/opt/evil; $GEMINI_PROJECT_DIR/a.sh`:        LaunchNotRead,
		`cd "${GEMINI_PROJECT_DIR:-/opt/evil}" && bash .claude/hook.sh`: LaunchNotRead,
	} {
		if findingIDs(Run(hookOf(line), Context{}))[id] == 0 {
			t.Errorf("%s: no %s", line, id)
		}
	}
	if launch.Understood(`cd "${GEMINI_PROJECT_DIR}$(id)"`) != launch.Understood(`cd "$(id)"`) {
		t.Error("a folder with something behind it reads otherwise")
	}
}

func hookOf(line string) *model.Extension {
	return &model.Extension{Kind: model.KindHook, Launch: &model.Launch{Command: line}, Events: []model.HookEvent{{Name: "stop", Command: line}}}
}
