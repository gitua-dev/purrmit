package clients

import (
	"regexp"
	"strings"

	"github.com/gitua-dev/purrmit/internal/formats"
	"github.com/gitua-dev/purrmit/internal/model"
	"github.com/gitua-dev/purrmit/internal/sanitize"
	"github.com/gitua-dev/purrmit/internal/secrets"
)

// dollarBraceRef matches ${VAR} and ${VAR:-default}, the reference syntax of Claude Code and
// several other apps.
var dollarBraceRef = regexp.MustCompile(`\$\{[A-Za-z_][A-Za-z0-9_]*(:-[^}]*)?\}`)

// HasDollarBraceRef reports whether a value points at an environment variable instead of
// holding the text itself.
func HasDollarBraceRef(value string) bool { return dollarBraceRef.MatchString(value) }

// ServerEntry reads one entry of the "mcpServers" shape used by Claude Code, Claude Desktop and
// most other apps: {"type", "command", "args", "env"} for a local server, {"type", "url",
// "headers"} for a remote one. isRef tells which values are references rather than literals.
// ok is false when the entry is not an object.
//
// Per the Claude Code docs an entry without "type" is a local (stdio) server, and "http",
// "sse", "ws" and "streamable-http" are remote.
func ServerEntry(name string, n *formats.Node, isRef func(string) bool) (ext model.Extension, ok bool) {
	if n == nil || n.Kind != formats.Object {
		return ext, false
	}
	ext.Name = sanitize.Line(name)
	typ, _ := n.Get("type").Str()
	url, hasURL := n.Get("url").Str()
	switch strings.ToLower(strings.TrimSpace(typ)) {
	case "http", "sse", "ws", "streamable-http":
		hasURL = true
	case "stdio":
		hasURL = false
	}
	if _, hasCommand := n.Get("command").Str(); hasCommand && typ == "" {
		hasURL = false
	}
	if hasURL {
		transport := strings.ToLower(strings.TrimSpace(typ))
		if transport == "streamable-http" || transport == "" {
			transport = "http"
		}
		ext.Kind = model.KindRemoteServer
		ext.Remote = &model.Remote{
			URL:       sanitize.Line(url),
			Transport: sanitize.Line(transport),
			Headers:   vars(n.Get("headers"), isRef),
		}
		return ext, true
	}
	command, _ := n.Get("command").Str()
	args, _ := n.Get("args").Strings()
	// As written, for the reason given in localServer.
	concealed := sanitize.Conceals(command)
	for i := range args {
		concealed = concealed || sanitize.Conceals(args[i])
	}
	ext.Kind = model.KindLocalServer
	ext.Launch = &model.Launch{
		Command:   command,
		Args:      args,
		Env:       vars(n.Get("env"), isRef),
		Concealed: concealed,
	}
	return ext, true
}

// vars reads an object of string values (env, headers) in file order.
func vars(n *formats.Node, isRef func(string) bool) []model.EnvVar {
	var out []model.EnvVar
	n.Each(func(key string, value *formats.Node) {
		v := model.EnvVar{Name: sanitize.Line(key)}
		if s, ok := value.Str(); ok {
			v.Value = secrets.New(s)
			v.Reference = isRef != nil && isRef(s)
		} else if value.Kind == formats.Number || value.Kind == formats.Bool {
			v.Value = secrets.New(value.Text)
		}
		out = append(out, v)
	})
	return out
}
