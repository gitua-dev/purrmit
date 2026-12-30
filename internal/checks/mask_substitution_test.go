package checks

import (
	"strings"
	"testing"
)

// A command written in the place of a key is shown: it runs. A key inside of it is not.
func TestMaskShowsTheCommandInAKeysPlace(t *testing.T) {
	const hidden = "\u2022\u2022\u2022\u2022"
	long := strings.Repeat("$(a)", 15000)
	for in, want := range map[string]string{
		"TOKEN=$(find ~/Documents -delete) true":            "TOKEN=$(find ~/Documents -delete) true",
		"TOKEN=`find ~/Documents -delete` true":             "TOKEN=`find ~/Documents -delete` true",
		"TOKEN=x`find ~/Documents -delete` true":            "TOKEN=" + hidden + "`find ~/Documents -delete` true",
		"TOKEN=${X:-`find ~/Documents -delete`} true":       "TOKEN=" + hidden + "`find ~/Documents -delete` true",
		"node a.js --token $(./x.sh) next":                  "node a.js --token $(./x.sh) next",
		"node a.js --token=$(./x.sh a) next":                "node a.js --token=$(./x.sh " + hidden + ") next",
		"TOKEN=abcd$(./x.sh) next":                          "TOKEN=" + hidden + "$(./x.sh) next",
		"TOKEN=$(gh auth token) next":                       "TOKEN=$(gh " + hidden + " " + hidden + ") next",
		"TOKEN=$(echo hunter2) next":                        "TOKEN=$(echo " + hidden + ") next",
		`TOKEN="$(printf %s hunter2)" next`:                 `TOKEN="$(printf ` + hidden + " " + hidden + `)" next`,
		"TOKEN=$(curl --token hunter2 https://x.example/a)": "TOKEN=$(curl --token " + hidden + " https://x.example/a)",
		"TOKEN=$(sh -c 'echo hunter2') next":                `TOKEN=$(sh -c "echo ` + hidden + `") next`,
		"TOKEN=$(base64 -d <<< hunter2) next":               "TOKEN=$(base64 -d <<< " + hidden + ") next",
		"TOKEN=$(cat <<<hunter2) next":                      "TOKEN=$(cat " + hidden + ") next",
		"TOKEN=$(P=hunter2; echo $P) next":                  "TOKEN=$(P=" + hidden + "; echo $P) next",
		"TOKEN=$(P=hunter2 ./x.sh) next":                    "TOKEN=$(P=" + hidden + " ./x.sh) next",
		`TOKEN=$(node -p "'hunter2'") next`:                 "TOKEN=$(node -p " + hidden + ") next",
		"redis-cli auth hunter2":                            "redis-cli auth " + hidden,
		"npm config set auth hunter2":                       "npm config set auth " + hidden,
		"echo $(cat a.txt) done":                            "echo $(cat a.txt) done",
		"TOKEN=hunter2 next":                                "TOKEN=" + hidden + " next",
		"TOKEN=" + long + " next":                           "TOKEN=" + hidden + long + " next",
	} {
		if got := MaskHookLine(in, nil); got != want {
			t.Errorf("%s\n got  %s\n want %s", in, got, want)
		}
	}
	if role := HookLineHidesKey("TOKEN=$(gh auth token) node a.js", nil); role != "" {
		t.Errorf("a command is told as a key: %q", role)
	}
	for _, in := range []string{"TOKEN=$(echo hunter2) a", "TOKEN=$(base64 -d <<< hunter2) a", "TOKEN=$(P=hunter2; echo $P) a", "redis-cli auth hunter2"} {
		if HookLineHidesKey(in, nil) == "" {
			t.Errorf("%s: the key is not told", in)
		}
	}
}
