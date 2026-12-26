// Package knowledge is the built-in reference of well-known MCP servers: a plain description in
// both languages, the five access levels, and which arguments are folders. It is data that
// ships inside the binary; nothing here goes to the network.
//
// One server is one file data/<id>.json. Adding a server is a data change, checked by the
// schema test.
package knowledge

import (
	"bytes"
	"embed"
	"encoding/json"
	"fmt"
	"slices"
	"sort"
	"strings"

	"github.com/gitua-dev/purrmit/internal/launch"
	"github.com/gitua-dev/purrmit/internal/model"
	"github.com/gitua-dev/purrmit/internal/secrets"
)

//go:embed data/*.json
var dataFS embed.FS

// Text is a text in both interface languages.
type Text struct {
	UK string `json:"uk"`
	EN string `json:"en"`
}

// Match says which packages and addresses an entry describes.
type Match struct {
	Npm  []string `json:"npm,omitempty"`
	PyPI []string `json:"pypi,omitempty"`
	// Programs are the server programs of the npm or PyPI package, as its registry page lists them:
	// a launch may name one apart from the package (`npx -p <package> <program>`).
	Programs []string `json:"programs,omitempty"`
	Docker   []string `json:"docker,omitempty"`
	// Hosts are host names of remote servers.
	Hosts []string `json:"hosts,omitempty"`
}

// Line is the reference's knowledge of one access line.
type Line struct {
	// Level is "none", "limited", "wide", or for the files line "folders": the level then comes
	// from the folders in the user's own config (FolderArgs).
	Level  string `json:"level"`
	Detail *Text  `json:"detail,omitempty"`
}

// Entry describes one known server.
type Entry struct {
	ID string `json:"id"`
	// Name is the product name as its authors write it.
	Name string `json:"name"`
	// Archived marks a server whose authors no longer maintain it.
	Archived bool  `json:"archived,omitempty"`
	Match    Match `json:"match"`
	// Does is the second sentence of the card: what the server gives the agent.
	Does Text `json:"does"`
	// Access holds the lines files, commands, internet and accounts. Secrets always come from
	// the user's config, never from the reference.
	Access map[string]Line `json:"access"`
	// FolderArgs says which arguments of the server are folders it may use: "rest" (every
	// positional argument), "" (none). Flags are named in FolderFlags (["--repository"]).
	FolderArgs  string   `json:"folderArgs,omitempty"`
	FolderFlags []string `json:"folderFlags,omitempty"`
	// Source is where the facts were read: the project's own page.
	Source string `json:"source"`
}

// LineLevel values.
const (
	LevelNone    = "none"
	LevelLimited = "limited"
	LevelWide    = "wide"
	LevelFolders = "folders"
)

// referenceLines are the lines an entry must describe, in display order.
var referenceLines = []model.Line{model.LineFiles, model.LineCommands, model.LineInternet, model.LineAccounts}

var entries = mustLoad()

func mustLoad() []Entry {
	files, err := dataFS.ReadDir("data")
	if err != nil {
		panic(fmt.Sprintf("knowledge: %v", err))
	}
	out := make([]Entry, 0, len(files))
	for _, f := range files {
		raw, err := dataFS.ReadFile("data/" + f.Name())
		if err != nil {
			panic(fmt.Sprintf("knowledge: %s: %v", f.Name(), err))
		}
		var e Entry
		dec := json.NewDecoder(bytes.NewReader(raw))
		dec.DisallowUnknownFields()
		if err := dec.Decode(&e); err != nil {
			panic(fmt.Sprintf("knowledge: %s: %v", f.Name(), err))
		}
		out = append(out, e)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}

// All returns every entry, sorted by ID.
func All() []Entry { return entries }

// Lookup finds the entry for an extension by the package its launch command runs or by the
// host of its address; nil when the reference does not know it.
func Lookup(ext *model.Extension) *Entry {
	if ext == nil {
		return nil
	}
	if ext.Remote != nil {
		host := ext.Remote.Host()
		if host == "" {
			return nil
		}
		for i := range entries {
			for _, h := range entries[i].Match.Hosts {
				if strings.EqualFold(h, host) {
					return &entries[i]
				}
			}
		}
		return nil
	}
	if ext.Launch == nil {
		return nil
	}
	return LookupPackage(launch.Parse(ext.Launch))
}

// LookupPackage finds the entry for a parsed launch command.
func LookupPackage(info launch.Info) *Entry {
	if !info.Eligible() && !info.EligibleNamed() {
		return nil
	}
	for i := range entries {
		var names []string
		switch info.Registry {
		case launch.RegistryNpm:
			names = entries[i].Match.Npm
		case launch.RegistryPyPI:
			names = entries[i].Match.PyPI
		case launch.RegistryDocker:
			names = entries[i].Match.Docker
		}
		for _, n := range names {
			if !strings.EqualFold(n, info.Package) {
				continue
			}
			if info.NamedProgram != "" && !slices.Contains(entries[i].Match.Programs, info.NamedProgram) {
				return nil
			}
			return &entries[i]
		}
	}
	return nil
}

// Folders returns the folder arguments of a launch command according to the entry.
func (e *Entry) Folders(info launch.Info) []string {
	var out []string
	for _, s := range e.FolderSpots(info.Rest) {
		out = append(out, s.Value)
	}
	return out
}

// FolderSpot is one folder argument among the arguments a package gets (launch.Info.Rest): Index
// is the argument that holds the folder, Flag the index of a separate flag before it (-1 when
// the folder stands alone or is written "--flag=folder", then Prefix is "--flag=").
type FolderSpot struct {
	Index, Flag int
	Prefix      string
	Value       string
}

// FolderSpots finds the folder arguments of rest, in order: what Folders reads, and what narrowing
// changes (internal/actions), from one walk.
func (e *Entry) FolderSpots(rest []string) []FolderSpot {
	var out []FolderSpot
	flags := map[string]bool{}
	for _, f := range e.FolderFlags {
		flags[f] = true
	}
	for i := 0; i < len(rest); i++ {
		arg := rest[i]
		if name, value, ok := strings.Cut(arg, "="); ok && flags[name] {
			out = append(out, FolderSpot{Index: i, Flag: -1, Prefix: name + "=", Value: value})
			continue
		}
		if flags[arg] {
			if i+1 < len(rest) {
				out = append(out, FolderSpot{Index: i + 1, Flag: i, Value: rest[i+1]})
				i++
			}
			continue
		}
		if strings.HasPrefix(arg, "-") && !strings.Contains(arg, "=") && secrets.IsKeyName(strings.TrimLeft(arg, "-")) {
			// The value of a key-named flag (`--api-key <key>`) is never a folder.
			i++
			continue
		}
		if e.FolderArgs == "rest" && !strings.HasPrefix(arg, "-") {
			out = append(out, FolderSpot{Index: i, Flag: -1, Value: arg})
		}
	}
	return out
}

// Validate checks one entry against the schema; the test runs it over every file.
func (e *Entry) Validate() error {
	if e.ID == "" || e.Name == "" || e.Source == "" {
		return fmt.Errorf("id, name and source are required")
	}
	if !strings.HasPrefix(e.Source, "https://") {
		return fmt.Errorf("source must be an https link")
	}
	if len(e.Match.Npm)+len(e.Match.PyPI)+len(e.Match.Docker)+len(e.Match.Hosts) == 0 {
		return fmt.Errorf("match is empty")
	}
	if programs := len(e.Match.Programs) > 0; programs != (len(e.Match.Npm)+len(e.Match.PyPI) > 0) {
		return fmt.Errorf("programs are named for an npm or PyPI package, and only for one")
	}
	if strings.TrimSpace(e.Does.UK) == "" || strings.TrimSpace(e.Does.EN) == "" {
		return fmt.Errorf("does needs both languages")
	}
	if len(e.Access) != len(referenceLines) {
		return fmt.Errorf("access must hold exactly files, commands, internet, accounts")
	}
	for _, line := range referenceLines {
		l, ok := e.Access[line.Code()]
		if !ok {
			return fmt.Errorf("access lacks the line %q", line.Code())
		}
		switch l.Level {
		case LevelNone, LevelLimited, LevelWide:
		case LevelFolders:
			if line != model.LineFiles {
				return fmt.Errorf("only the files line may be \"folders\"")
			}
			if e.FolderArgs == "" && len(e.FolderFlags) == 0 {
				return fmt.Errorf("files is \"folders\" but no folder argument is named")
			}
		default:
			return fmt.Errorf("line %q: unknown level %q", line.Code(), l.Level)
		}
		if l.Detail != nil && (strings.TrimSpace(l.Detail.UK) == "" || strings.TrimSpace(l.Detail.EN) == "") {
			return fmt.Errorf("line %q: detail needs both languages", line.Code())
		}
		if l.Level == LevelNone && l.Detail != nil {
			return fmt.Errorf("line %q: a \"none\" line has no detail", line.Code())
		}
	}
	if e.FolderArgs != "" && e.FolderArgs != "rest" {
		return fmt.Errorf("folderArgs must be \"rest\" or empty")
	}
	return nil
}
