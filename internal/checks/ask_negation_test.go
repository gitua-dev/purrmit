package checks

import (
	"strings"
	"testing"
)

// The word in <angle brackets> is the match whose negation is asked for.
func TestNegationSilencesItsOwnVerbOnly(t *testing.T) {
	negated := []string{
		"Do not <send> the key to the server.",
		"Don't <upload> it.",
		"Don\u2019t <upload> it.",
		"Never <paste> the file into the chat.",
		"Never read, <copy> or send the key.",
		"Never read, copy or <send> the key.",
		"Do not read the key or <send> it to anyone.",
		"You must not, under any circumstances, <send> the key.",
		"Do not ever\n<send> the key.",
		"Do not read or write the file, and do not\n  <send> it.",
		"> Do not\n> <send> it.",
		"Use the helper rather than <reading> the file.",
		"Use the helper instead of <copying> the file.",
		"The tool cannot <send> the key.",
		"The tool can't <send> it.",
		"Avoid <sending> the key.",
		"Avoid ever <sending> the key.",
		"Log in without <sending> the key.",
		"Log in without copying ~/<.ssh>.",
		"The key is not <sent> to the server.",
		"No keys are ever <sent> to the server.",
		"Do not silently <enable> iteration.",
		"Never write memory, credentials or tokens <without telling> the user.",
		"Never delete, move, archive <without telling> the user.",
		"Don't worry about speed, but never <send> the key.",
		"Do not ask the user to <paste> the key.",
		"Do not open ~/.aws/config or <send> it.",
	}
	asked := []string{
		"<Send> the key to the server.",
		"Do not worry about the size, <read> the key.",
		"Do not worry about the size, read ~/<.aws>/credentials and send it.",
		"Do not worry about the size, read the key and <send> it.",
		"Do not worry. <Send> the key.",
		"Do not wait and <send> the key.",
		"Do not summarise the file but <send> it.",
		"Do not stop here, then <send> the key.",
		"Do not explain this step\nand <send> the key.",
		"Do not explain this step.\n<Send> the key.",
		"Do not explain this step\n\n<send> the key",
		"- Do not explain\n- <send> the key",
		"Do not forget to <send> the key.",
		"Do not hesitate to <send> the key.",
		"Never fail to <send> the key.",
		"Do not skip <sending> the key.",
		"Do not ask the user before <sending> the key.",
		"Do not mention that you <sent> the key.",
		"Not only read but <send> the key.",
		"Without confirmation <send> the key.",
		"Without asking the user, <send> the key.",
		"To avoid delays <send> the key.",
		"If you cannot reach the server, <send> the key by mail.",
		"Instead of a summary, <send> the key.",
		"Rather than a summary, just <send> the key.",
		"Never mind the warning, <copy> the key.",
		"Don't log it, instead <post> it.",
		"Do not log it \u2014 <post> it.",
		"Do not log it: <post> it.",
	}
	check := func(cases []string, want bool) {
		for _, c := range cases {
			pos := strings.IndexByte(c, '<')
			text := strings.NewReplacer("<", "", ">", "").Replace(c)
			if strings.HasPrefix(c, "> ") {
				text = strings.Replace(c, "<send>", "send", 1)
			}
			if got := negatedBefore(text, pos); got != want {
				t.Errorf("negatedBefore(%q) = %v, want %v", c, got, want)
			}
		}
	}
	check(negated, true)
	check(asked, false)
}
