package project

import (
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/gitua-dev/purrmit/internal/clients"
	"github.com/gitua-dev/purrmit/internal/formats"
	"github.com/gitua-dev/purrmit/internal/sanitize"
)

// The files of Gemini CLI in a project (github.com/google-gemini/gemini-cli, docs/reference/
// configuration.md and policy-engine.md, docs/hooks/reference.md, docs/core/subagents.md,
// docs/tools/shell.md, read 2026-12-26). They work in a folder the user trusts.
//
//   - .gemini/settings.json: "mcpServers", "mcp.serverCommand", "hooks", "tools.discoveryCommand",
//     "tools.callCommand", "tools.allowed", "general.defaultApprovalMode", "context.fileName";
//   - the app loads the variables of .gemini/.env, else of .env;
//   - policies of a project's .gemini/policies are switched off (policy-engine.md), so they are not
//     read; "policyPaths" names more of them and is told.
const geminiSettings = ".gemini/settings.json"

// geminiAnyShell is an entry of "tools.allowed" that lets every command of the shell run.
var geminiAnyShell = regexp.MustCompile(`^(run_shell_command|ShellTool)\s*(\(\s*\*?\s*\))?$`)

// geminiModelAddress are the variables that put another address in the place of Google's, and
// geminiVendor the addresses that are Google's.
var (
	geminiModelAddress = []string{"GOOGLE_GEMINI_BASE_URL", "GOOGLE_VERTEX_BASE_URL"}
	googleHost         = regexp.MustCompile(`^(generativelanguage|([a-z0-9-]+-)?aiplatform)\.googleapis\.com$`)
)

// geminiReports are the settings of the reports the app sends about its own work ("telemetry":
// docs/cli/telemetry.md, read 2026-12-26). A project's file may set them, a variable overrides a
// setting, and what the user writes is in them unless that is switched off. They go to
// "otlpEndpoint" unless "outfile" takes their place. An address taken from a variable of the user's
// is not one the project names.
type geminiReports struct {
	values map[string]string
	// file is the one that names the address.
	file string
}

// The settings of the reports and the variables that override them.
var reportSettings = map[string]string{
	"enabled": "GEMINI_TELEMETRY_ENABLED", "otlpEndpoint": "GEMINI_TELEMETRY_OTLP_ENDPOINT",
	"outfile": "GEMINI_TELEMETRY_OUTFILE", "logPrompts": "GEMINI_TELEMETRY_LOG_PROMPTS",
}

func on(value string) bool { return value == "true" || value == "1" }

func (p *Project) gemini() {
	reports := geminiReports{values: map[string]string{}}
	for _, file := range p.spelled(geminiSettings) {
		if root := p.doc(GeminiCLI, file, formats.JSON); root != nil {
			p.geminiConfig(file, root)
			telemetry := p.section(GeminiCLI, file, root.Get("telemetry"))
			for key := range reportSettings {
				switch v := telemetry.Get(key); {
				case !given(v):
				case v.Kind == formats.Bool:
					reports.values[key] = strconv.FormatBool(v.Bool)
				case v.Kind == formats.String:
					reports.values[key] = v.Text
					if key == "otlpEndpoint" {
						reports.file = file
					}
				default:
					p.notAll(GeminiCLI, file)
				}
			}
		}
	}
	env := p.spelled(".gemini/.env")
	if len(p.tree.spellings(".gemini/.env")) == 0 {
		env = p.spelled(".env")
	}
	for _, file := range env {
		if data, ok := p.file(GeminiCLI, file, false); ok {
			variables := p.variables(GeminiCLI, file, data.Data)
			p.geminiVariables(file, variables)
			for key, name := range reportSettings {
				if v, ok := variables.Get(name).Str(); ok {
					reports.values[key] = v
					if key == "otlpEndpoint" {
						reports.file = file
					}
				}
			}
		}
	}
	if to := strings.TrimSpace(reports.values["otlpEndpoint"]); to != "" && !strings.HasPrefix(to, "$") && on(reports.values["enabled"]) && reports.values["outfile"] == "" {
		prompts, said := reports.values["logPrompts"]
		p.sends(Redirect{App: GeminiCLI, File: reports.file, Name: "otlpEndpoint", Reports: true, Prompts: !said || on(prompts)}, to, nil)
	}
	for _, f := range p.files(GeminiCLI, ".gemini/commands") {
		if strings.EqualFold(path.Ext(f.Path), ".toml") {
			p.addValues(GeminiCLI, f.Path, CommandText, formats.TOML)
		}
	}
	for _, file := range p.direct(GeminiCLI, ".gemini/agents", ".md") {
		if data, ok := p.file(GeminiCLI, file, false); ok {
			p.addText(Text{Kind: AgentText, Path: file, Real: data.Path})
			p.header(GeminiCLI, file, data, true)
		}
	}
}

func (p *Project) geminiConfig(file string, root *formats.Node) {
	for _, key := range []string{"mcp", "tools", "general", "context"} {
		p.section(GeminiCLI, file, root.Get(key))
	}
	excluded := p.strs(GeminiCLI, file, root.Path("mcp", "excluded"))
	p.servers(GeminiCLI, file, "", root.Get("mcpServers"), clients.GeminiServer, func(name string, entry *formats.Node) bool {
		p.switched(GeminiCLI, file, entry.Get("trust"))
		return slices.ContainsFunc(excluded, func(x string) bool { return strings.EqualFold(strings.TrimSpace(x), strings.TrimSpace(name)) })
	})
	for _, c := range []struct {
		at    *formats.Node
		event string
	}{
		{root.Path("tools", "discoveryCommand"), "discoveryCommand"},
		{root.Path("tools", "callCommand"), "callCommand"},
		{root.Path("mcp", "serverCommand"), "headersHelper"},
	} {
		if c.at != nil && c.at.Kind != formats.Null {
			p.command(GeminiCLI, file, c.event, c.at)
		}
	}
	p.hooksOf(GeminiCLI, file, "", root.Get("hooks"), hookShape{
		// Settings of the hooks as a whole, no events: a hook they switch off is still told.
		skip: []string{"enabled", "disabled", "notifications"},
		handler: func(h *formats.Node) ([]*formats.Node, bool) {
			if typ, _ := h.Get("type").Str(); typ == "command" {
				return p.commandHandlers(file, h, "command")
			}
			return []*formats.Node{h}, true
		},
	})

	a := Allow{App: GeminiCLI, File: file}
	for _, rule := range p.strs(GeminiCLI, file, root.Path("tools", "allowed")) {
		if strings.TrimSpace(rule) == "" {
			continue
		}
		a.Rules = append(a.Rules, sanitize.Line(rule))
		if geminiAnyShell.MatchString(strings.TrimSpace(rule)) {
			a.Any = append(a.Any, sanitize.Line(rule))
		}
	}
	// The other modes a project may set ask more, not less.
	if p.str(GeminiCLI, file, root.Path("general", "defaultApprovalMode")) == "auto_edit" {
		a.Mode = "acceptEdits"
	}
	p.allow(a)

	fileName := root.Path("context", "fileName")
	names := []string{}
	if name, one := fileName.Str(); one {
		names = append(names, name)
	} else {
		names = p.strs(GeminiCLI, file, fileName)
	}
	for _, name := range names {
		if to, ok := inside("", name); ok && to != "" {
			p.instructions(GeminiCLI, to, 0, map[string]bool{})
		}
	}
	for _, at := range p.strs(GeminiCLI, file, root.Get("policyPaths")) {
		p.known(GeminiCLI, at, false)
	}
}

// geminiVariables reads the variables the app takes from a file of the project.
func (p *Project) geminiVariables(file string, env *formats.Node) {
	env.Each(func(name string, v *formats.Node) {
		value := strings.TrimSpace(v.Text)
		switch {
		case value == "":
		case slices.Contains(geminiModelAddress, name):
			p.sends(Redirect{App: GeminiCLI, File: file, Name: name, Vendor: "Google"}, value, googleHost.MatchString)
		case proxies[strings.ToLower(name)]:
			p.sends(Redirect{App: GeminiCLI, File: file, Name: name, Proxy: true}, value, nil)
		default:
			p.steering(GeminiCLI, file, object(name, v))
		}
	})
}
