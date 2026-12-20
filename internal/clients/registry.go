package clients

// Registry lists the apps purrmit knows, in the order the interface shows them
// (the apps purrmit changes first, then the ones it only shows).
// Each change that adds an app adds one line here.
var Registry = []Client{
	claudeCode(),
	claudeDesktop(),
	vscode(),
	codex(),
	antigravity(),
	geminiCLI(),
	openCode(),
	cursor(),
	devinDesktop(),
}

// Names returns the display names of all known apps, in registry order.
func Names() []string {
	names := make([]string, 0, len(Registry))
	for _, c := range Registry {
		names = append(names, c.Spec.Name)
	}
	return names
}
