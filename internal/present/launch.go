package present

import (
	"github.com/gitua-dev/purrmit/internal/checks"
	"github.com/gitua-dev/purrmit/internal/env"
	"github.com/gitua-dev/purrmit/internal/model"
)

// LaunchLine is the "Запуск" line of a card: the command with its arguments, as one line.
// Arguments that carry a key are masked: the value after a flag named like a key
// (--token X, --api-key=X, --accessToken X), NAME=value and NAME:value pieces named like a key
// wherever they stand in a word, the credential of an Authorization header, the password of
// user:password after -u or --user, and passwords and key-named query parameters inside
// addresses. The command itself is masked the same way: some apps take a whole command line in
// it (`env BRAVE_API_KEY=… npx …`). The home folder is shortened to "~" wherever it stands, so
// the line does not show the user's name. This is the only function that words a launch command.
func LaunchLine(e *env.Env, l *model.Launch) string {
	return e.ShowText(checks.MaskLaunch(l))
}

// HookLine is the "Запуск" line of a hook: the handler's command as it is written. It is a line
// for a shell, so it is not one program name: each of its words goes through the same masking
// as an argument of LaunchLine, the variables set in front of a program included
// (`TOKEN=… node hook.js`). A word that carries no key stays exactly as written, with its quotes.
func HookLine(e *env.Env, command string, args []string) string {
	return e.ShowText(checks.MaskHookLine(command, args))
}

// Address is how the address of a remote server is shown: with the password, key-named or
// key-looking values and key-looking path parts masked, whether or not the text is a valid URL.
func Address(r *model.Remote) string {
	if r == nil {
		return ""
	}
	return checks.MaskAddress(r.URL)
}
