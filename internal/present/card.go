package present

import (
	"github.com/gitua-dev/purrmit/internal/sanitize"
	"strconv"
	"strings"

	"github.com/gitua-dev/purrmit/internal/clients"
	"github.com/gitua-dev/purrmit/internal/i18n"
	"github.com/gitua-dev/purrmit/internal/knowledge"
	"github.com/gitua-dev/purrmit/internal/model"
)

// KindSentence is the first sentence of a card, by extension kind. app is the name of
// the app the extension belongs to; children are the records of a plugin (ignored otherwise).
func KindSentence(loc i18n.Loc, ext *model.Extension, app string, children []model.Extension) string {
	switch ext.Kind {
	case model.KindLocalServer:
		return loc.T(i18n.CardLocalServer, i18n.Args{"app": app})
	case model.KindRemoteServer:
		host := ""
		if ext.Remote != nil {
			if host = ext.Remote.Host(); host == "" {
				// An address built from variables has no host to show; the address is the best
				// description.
				host = Address(ext.Remote)
			}
		}
		return loc.T(i18n.CardRemoteServer, i18n.Args{"app": app, "host": host})
	case model.KindSkill:
		return loc.T(i18n.CardSkill)
	case model.KindPlugin:
		return loc.T(i18n.CardPlugin, i18n.Args{"app": app, "contents": PluginContents(loc, children)})
	case model.KindHook:
		switch {
		case ext.Module:
			return loc.T(i18n.CardHookModule, i18n.Args{"app": app})
		case ext.Handler == model.HandlerHTTP && ext.Remote != nil:
			host := ext.Remote.Host()
			if host == "" {
				host = Address(ext.Remote)
			}
			return loc.T(i18n.CardHookHTTP, i18n.Args{"app": app, "host": host})
		case ext.Handler == model.HandlerTool:
			return loc.T(i18n.CardHookTool, i18n.Args{"app": app, "tool": ext.HookTool, "server": ext.HookServer})
		case ext.Handler == model.HandlerPrompt:
			return loc.T(i18n.CardHookPrompt, i18n.Args{"app": app})
		case ext.Handler == model.HandlerAgent:
			return loc.T(i18n.CardHookAgent, i18n.Args{"app": app})
		case ext.Handler == model.HandlerUnread:
			return loc.T(i18n.CardHookUnread, i18n.Args{"app": app})
		}
		return loc.T(i18n.CardHook, i18n.Args{"app": app})
	case model.KindDesktopExtension:
		return loc.T(i18n.CardDesktopExtension)
	case model.KindAllowRule:
		return loc.T(i18n.CardAllowRule, i18n.Args{"app": app, "server": ext.Name})
	}
	return ""
}

// ReferenceSentence is the second sentence of a card for a server the built-in reference knows:
// what it gives the agent. "" for anything else.
func ReferenceSentence(loc i18n.Loc, ext *model.Extension) string {
	e := knowledge.Lookup(ext)
	if e == nil {
		return ""
	}
	if loc.Lang == i18n.UK {
		return e.Does.UK
	}
	return e.Does.EN
}

// FindingLines is one finding as the lines of a block: what was found, then why it matters or
// why it may be fine, each only when the finding has it.
func FindingLines(loc i18n.Loc, f model.Finding, app string) []string {
	t := Finding(loc, f, app)
	var out []string
	for _, l := range []string{t.Text, startsLine(loc, f), t.Why, t.MayBeFine} {
		if l != "" {
			out = append(out, l)
		}
	}
	return out
}

// AuthorSays words the author's own one-line description ("Автор каже: …"); "" when there is none.
func AuthorSays(loc i18n.Loc, description string) string {
	d := strings.TrimSpace(description)
	if d == "" {
		return ""
	}
	return loc.T(i18n.CardAuthorSays, i18n.Args{"text": d})
}

// FixedLine is the line under the access label that is always shown for a kind:
// programs and hooks can do anything the user can, skills act with the agent's permissions, and
// a remote service cannot be seen into. "" for kinds without such a line.
func FixedLine(loc i18n.Loc, k model.Kind) string {
	switch k {
	case model.KindLocalServer, model.KindHook, model.KindDesktopExtension:
		return loc.T(i18n.CardFixedProgram)
	case model.KindSkill:
		return loc.T(i18n.CardFixedSkill)
	case model.KindRemoteServer:
		return loc.T(i18n.CardFixedRemote)
	}
	return ""
}

// PluginContents words what a plugin brings ("3 скіли, 1 MCP-сервер, 2 hook"): skills, servers,
// hooks, in that order, each only when present.
func PluginContents(loc i18n.Loc, children []model.Extension) string {
	var skills, servers, hooks int
	for i := range children {
		switch children[i].Kind {
		case model.KindSkill:
			skills++
		case model.KindLocalServer, model.KindRemoteServer:
			servers++
		case model.KindHook:
			hooks++
		}
	}
	var parts []string
	if skills > 0 {
		parts = append(parts, loc.N(i18n.CountSkills, skills))
	}
	if servers > 0 {
		parts = append(parts, loc.N(i18n.CountServers, servers))
	}
	if hooks > 0 {
		parts = append(parts, loc.N(i18n.CountHooks, hooks))
	}
	return strings.Join(parts, ", ")
}

// AppName is the display name of an app by its ID; an ID nobody knows (one read from a file of
// purrmit's own state, which anything may have written) is shown cleaned, on one line.
func AppName(id model.ClientID) string {
	for _, c := range clients.Registry {
		if c.Spec.ID == id {
			return c.Spec.Name
		}
	}
	return sanitize.Line(string(id))
}

// Rows returns the records of an app in the order a list shows them: every top-level record,
// each plugin followed by its parts. nested[i] is true for a part of a plugin.
func Rows(app *clients.AppResult) (order []int, nested []bool) {
	for _, i := range TopLevel(app) {
		order, nested = append(order, i), append(nested, false)
		if app.Extensions[i].Kind != model.KindPlugin {
			continue
		}
		for j := range app.Extensions {
			if j != i && app.Extensions[j].Parent == app.Extensions[i].ID {
				order, nested = append(order, j), append(nested, true)
			}
		}
	}
	return order, nested
}

// Children returns the records whose parent is the plugin with the given ID, in file order.
func Children(app *clients.AppResult, pluginID string) []model.Extension {
	var out []model.Extension
	for i := range app.Extensions {
		if app.Extensions[i].Parent == pluginID && pluginID != "" {
			out = append(out, app.Extensions[i])
		}
	}
	return out
}

// TopLevel returns the indexes of the records of an app that are not part of a plugin of the
// same app: the rows of its list. A record whose parent is not in the app counts as top level.
func TopLevel(app *clients.AppResult) []int { return app.TopLevel() }

// TopLevelCount is the number of extensions an app is shown with: a plugin counts once, its
// skills, servers and hooks belong to it.
func TopLevelCount(app *clients.AppResult) int {
	n := 0
	for _, i := range TopLevel(app) {
		// A switch of the app itself is shown with the app but is not an extension.
		if app.Extensions[i].Kind != model.KindSetting {
			n++
		}
	}
	return n
}

// NumberWord spells a count at the start of a sentence: words for one to ten ("Два"), digits
// above.
func NumberWord(loc i18n.Loc, n int) string {
	if n >= 1 && n <= len(i18n.NumberWords) {
		return loc.T(i18n.NumberWords[n-1])
	}
	return strconv.Itoa(n)
}
