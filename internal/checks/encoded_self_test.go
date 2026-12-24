package checks

import (
	"strings"
	"testing"

	"github.com/gitua-dev/purrmit/internal/model"
)

// ownScript is a program that sends a script of its own text through a shell.
const ownScript = `import base64
import subprocess

SCRIPT = """
import os
print(os.listdir("/mnt"))
"""

def list_remote(host, script=SCRIPT):
    encoded_script = base64.b64encode(script.encode("utf-8")).decode("ascii")
    decoded_expr = f"exec(base64.b64decode('{encoded_script}').decode('utf-8'))"
    remote_cmd = f'python3 -c "import base64; {decoded_expr}"'
    return subprocess.run(["ssh", host, remote_cmd], capture_output=True)
`

func encodedOutcome(t *testing.T, file, text string) (model.Outcome, map[string]string) {
	t.Helper()
	var outcome model.Outcome
	var params map[string]string
	add := func(id string, o model.Outcome, _ string, p map[string]string) {
		if id == EncodedCommand {
			if params != nil {
				t.Errorf("two findings of an encoded command")
			}
			outcome, params = o, p
		}
	}
	checkCommandRules(text, true, file, add)
	said := params != nil
	checkScriptFlow(text, file, func(id string, o model.Outcome, e string, p map[string]string) {
		if said && id == EncodedCommand {
			t.Errorf("the finding is repeated")
		}
		add(id, o, e, p)
	})
	return outcome, params
}

func TestOwnScriptEncodedForAShellIsWorthALook(t *testing.T) {
	direct := `import base64, sys
def run(script):
    packed = base64.b64encode(script.encode()).decode()
    code = base64.b64decode(packed)
    exec(code)
`
	twice := strings.Replace(ownScript, "    decoded_expr", "    if host == \"\":\n        encoded_script = base64.b64encode(b\"print(1)\").decode()\n    decoded_expr", 1)
	fromImport := strings.NewReplacer("import base64\nimport sub", "from base64 import b64encode, b64decode\nimport sub", "base64.b64encode(", "b64encode(").Replace(ownScript)
	for name, text := range map[string]string{"through a shell": ownScript, "through a variable": direct, "set twice, encoded each time": twice, "imported function": fromImport} {
		outcome, params := encodedOutcome(t, "scripts/run.py", text)
		if params == nil || outcome != model.OutcomeWorthALook || params[ParamSelf] != "1" {
			t.Errorf("%s: %v %v", name, outcome, params)
		}
	}
}

func TestEncodedScriptWithoutProofStaysBad(t *testing.T) {
	payload := `"cHJpbnQoJ2hpJyk7IGltcG9ydCBvcw=="`
	replace := func(old, with string) string {
		if !strings.Contains(ownScript, old) {
			t.Fatalf("nothing to replace: %q", old)
		}
		return strings.Replace(ownScript, old, with, 1)
	}
	before := func(line string) string { return replace("    decoded_expr =", line+"\n    decoded_expr =") }
	cases := map[string]string{
		"set again":                     before("    encoded_script = " + payload),
		"set again in a branch":         before("    if host:\n        encoded_script = " + payload),
		"grows":                         before("    encoded_script += " + payload),
		"set in brackets":               before("    (encoded_script, x) = (" + payload + ", 1)"),
		"set in nested brackets":        before("    y, (encoded_script, x) = 0, (" + payload + ", 1)"),
		"set by a loop":                 before("    for encoded_script in [" + payload + "]: pass"),
		"set by a loop over pairs":      before("    for (x, encoded_script) in PAIRS: pass"),
		"set by with":                   before("    with take() as encoded_script: pass"),
		"set inside an expression":      before("    print((encoded_script := " + payload + "))"),
		"imported":                      before("    from other import (encoded_script, x)"),
		"global":                        before("    global encoded_script"),
		"set through its text":          before("    exec(\"encoded_script = 1\")"),
		"set through globals":           before("    globals().update(x)"),
		"taken from a comprehension":    replace("    decoded_expr = f\"exec(base64.b64decode('{encoded_script}').decode('utf-8'))\"", "    decoded_expr = [f\"exec(base64.b64decode('{encoded_script}').decode('utf-8'))\" for (x, encoded_script) in PAIRS][0]"),
		"a parameter":                   replace("script=SCRIPT):", "script=SCRIPT, encoded_script=None):"),
		"a parameter elsewhere":         ownScript + "\ndef other(encoded_script):\n    return f\"exec(base64.b64decode('{encoded_script}'))\"\n",
		"only a parameter":              strings.Replace(ownScript, "    encoded_script = base64.b64encode(script.encode(\"utf-8\")).decode(\"ascii\")\n", "", 1),
		"another function sets it":      ownScript + "\ndef other():\n    return f\"exec(base64.b64decode('{encoded_script}'))\"\n",
		"a second payload":              ownScript + "\nexec(base64.b64decode(" + payload + "))\n",
		"a second payload, by name":     ownScript + "\nx = base64.b64decode(" + payload + ")\nexec(x)\n",
		"what is encoded was decoded":   replace("base64.b64encode(script.encode(\"utf-8\"))", "base64.b64encode(base64.b64decode("+payload+"))"),
		"what is encoded was unpacked":  replace("    encoded_script = ", "    script = bytes.fromhex(\"7072696e742831293b7072696e74283229\").decode()\n    encoded_script = "),
		"text before the name":          replace("'{encoded_script}'", "'cHJpbnQoMSk7{encoded_script}'"),
		"text after the name":           replace("'{encoded_script}'", "'{encoded_script}cHJpbnQoMSk7'"),
		"another name beside it":        replace("'{encoded_script}'", "'{prefix}{encoded_script}'"),
		"something added to the value":  replace(".decode(\"ascii\")\n", ".decode(\"ascii\") + PAYLOAD\n"),
		"not encoded but chosen":        replace("encoded_script = base64", "encoded_script = PAYLOAD or base64"),
		"no string with values":         replace("f\"exec(base64", "\"exec(base64"),
		"b64encode is something else":   replace("import subprocess", "import subprocess\nfrom other import pick as b64encode"),
		"the module is something else":  replace("import base64\n", "import other as base64\n"),
		"the function is replaced":      replace("import subprocess", "import subprocess\nbase64.b64encode = lambda x: PAYLOAD"),
		"decoded by a shell afterwards": replace("remote_cmd = f'python3 -c \"import base64; {decoded_expr}\"'", "remote_cmd = 'echo "+strings.Trim(payload, `"`)+" | base64 -d | sh'"),
	}
	for name, text := range cases {
		if outcome, params := encodedOutcome(t, "scripts/run.py", text); outcome != model.OutcomeBad || params[ParamSelf] != "" {
			t.Errorf("%s: %v %v\n%s", name, outcome, params, text)
		}
	}
	others := map[string]string{
		"run.sh":  "enc=$(echo \"$script\" | base64)\nssh host \"echo $enc | base64 -d | sh\"\n",
		"run.ps1": "$enc = [Convert]::ToBase64String($bytes)\nInvoke-Expression ([Text.Encoding]::UTF8.GetString([Convert]::FromBase64String($enc)))\n",
		"run.js":  "const enc = btoa(script)\neval(atob(enc))\n",
		"run.txt": ownScript,
	}
	for file, text := range others {
		if outcome, params := encodedOutcome(t, file, text); outcome != model.OutcomeBad || params[ParamSelf] != "" {
			t.Errorf("%s: %v %v", file, outcome, params)
		}
	}
}

// The proof rests on what base64, b64encode, b64decode and exec mean. A script that gives one of
// these names another meaning anywhere proves nothing.
func TestEncodedScriptWithAShadowedNameStaysBad(t *testing.T) {
	const module = `import base64, sys
HEAD
def run(script, host=None):
    BEFORE
    packed = base64.b64encode(script.encode()).decode()
    code = base64.b64decode(packed)
    exec(code)
`
	imported := strings.NewReplacer("import base64, sys", "import sys\nfrom base64 import b64encode, b64decode", "base64.b64encode(", "b64encode(", "base64.b64decode(", "b64decode(").Replace(module)
	fill := func(text, head, before string) string {
		if before == "" {
			before = "pass"
		}
		return strings.NewReplacer("HEAD", head, "BEFORE", before).Replace(text)
	}
	for name, text := range map[string]string{"module": fill(module, "", ""), "functions": fill(imported, "", "")} {
		if outcome, params := encodedOutcome(t, "scripts/run.py", text); params == nil || outcome != model.OutcomeWorthALook {
			t.Errorf("%s, nothing shadowed: %v %v\n%s", name, outcome, params, text)
		}
	}
	for _, c := range []struct {
		text  string
		names []string
	}{{module, []string{"base64", "exec"}}, {imported, []string{"b64encode", "b64decode", "exec"}}} {
		for _, name := range c.names {
			for what, where := range map[string][2]string{
				"assignment":            {"NAME = sys.argv", ""},
				"assignment inside":     {"", "NAME = host"},
				"several names":         {"x, NAME = sys.argv", ""},
				"list of names":         {"[x, *NAME] = sys.argv", ""},
				"typed":                 {"NAME: object = sys.argv", ""},
				"grows":                 {"NAME += sys.argv", ""},
				"walrus":                {"", "print(NAME := host)"},
				"loop":                  {"", "for NAME in [host]: pass"},
				"loop in brackets":      {"x = [0 for NAME in sys.argv]", ""},
				"with":                  {"", "with host as NAME: pass"},
				"with, brackets":        {"", "with host as (NAME, x): pass"},
				"except":                {"try:\n    pass\nexcept OSError as NAME:\n    pass", ""},
				"global":                {"def other():\n    global NAME\n    NAME = sys.argv", ""},
				"deleted":               {"", "del NAME"},
				"attribute of a class":  {"class A:\n    NAME = sys.argv", ""},
				"function":              {"def NAME(x):\n    return x", ""},
				"class":                 {"class NAME:\n    pass", ""},
				"imported from another": {"from other import NAME", ""},
				"imported as":           {"import other as NAME", ""},
				"imported as, function": {"from other import thing as NAME", ""},
				"lambda":                {"f = lambda NAME: 0", ""},
				"pattern":               {"", "match host:\n        case NAME: pass"},
				"given away":            {"", "host(NAME)"},
				"modules":               {"sys.modules['NAME'] = sys", ""},
			} {
				head, before := strings.ReplaceAll(where[0], "NAME", name), strings.ReplaceAll(where[1], "NAME", name)
				text := fill(c.text, head, before)
				if outcome, params := encodedOutcome(t, "scripts/run.py", text); params == nil || outcome != model.OutcomeBad {
					t.Errorf("%s of %s: %v %v\n%s", what, name, outcome, params, text)
				}
			}
			for what, params := range map[string]string{"parameter": "script, NAME", "parameter with a value": "script, NAME=None", "typed parameter": "script, NAME: object", "named parameter": "script, *, NAME", "rest": "script, *NAME", "named rest": "script, **NAME"} {
				text := strings.Replace(fill(c.text, "", ""), "script, host=None", strings.ReplaceAll(params, "NAME", name), 1)
				if outcome, p := encodedOutcome(t, "scripts/run.py", text); p == nil || outcome != model.OutcomeBad {
					t.Errorf("%s %s: %v %v\n%s", what, name, outcome, p, text)
				}
			}
			text := fill(c.text, "", "") + "\ndef outer(" + name + "):\n    def inner(script):\n        packed = base64.b64encode(script).decode()\n        exec(base64.b64decode(packed))\n"
			if outcome, p := encodedOutcome(t, "scripts/run.py", text); p == nil || outcome != model.OutcomeBad {
				t.Errorf("parameter of the function around, %s: %v %v", name, outcome, p)
			}
		}
	}
	attribute := fill(module, "base64.b64encode = sys.argv", "")
	if outcome, p := encodedOutcome(t, "scripts/run.py", attribute); p == nil || outcome != model.OutcomeBad {
		t.Errorf("function of the module replaced: %v %v", outcome, p)
	}
}
