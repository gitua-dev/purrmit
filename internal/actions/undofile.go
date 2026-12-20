package actions

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"sort"
	"strings"

	"github.com/gitua-dev/purrmit/internal/clients"
	"github.com/gitua-dev/purrmit/internal/env"
	"github.com/gitua-dev/purrmit/internal/formats"
	"github.com/gitua-dev/purrmit/internal/model"
	"github.com/gitua-dev/purrmit/internal/store"
	"github.com/gitua-dev/purrmit/internal/writer"
)

// undoVersion is the version of the undo file below; another one is not read.
const undoVersion = 1

// undoFile is what a history row needs to be undone, kept as the row's copy in purrmit's state
// folder (store.AddPending), readable by the user alone. A take-out keeps the entry's exact text
// with its own secrets so undo can restore it. The copy is never printed.
type undoFile struct {
	Version int    `json:"v"`
	App     string `json:"app"`
	Role    string `json:"role"`
	Scope   string `json:"scope"`
	File    string `json:"file"`
	Project string `json:"project,omitempty"`
	Format  string `json:"format"`
	// Entry is the path from the root of the file to the entry; its last key is the entry's key.
	Entry path `json:"entry"`

	// Name and Program are the hook record's name and program (Role clients.RoleHook); Hooks
	// are its taken-out handlers.
	Name    string     `json:"name,omitempty"`
	Program string     `json:"program,omitempty"`
	Hooks   []hookCopy `json:"hooks,omitempty"`

	// Args is the path of a server's "args" array purrmit rewrote (HowArgs), ArgsText the array
	// as it was written before.
	Args     path   `json:"args,omitempty"`
	ArgsText string `json:"args_text,omitempty"`

	// Moved is where a moved skill folder lies now (HowMove); File is where it was.
	Moved string `json:"moved,omitempty"`

	// Text is a taken-out entry exactly as it was written: in JSON its value, in TOML its tables
	// with their headers (writer.Plan.Removed).
	Text string `json:"text,omitempty"`

	// Switch is the path of the key a switch set (HowSwitch), Was its value before (nil: the key
	// was not there) and Now the value purrmit wrote.
	Switch path  `json:"switch,omitempty"`
	Was    *bool `json:"was,omitempty"`
	Now    bool  `json:"now,omitempty"`
	// Created is the outermost object on the switch's path that the switch created (it was
	// missing); empty when only the key was new or it was there. The undo takes it away when it
	// still holds nothing but the switch.
	Created path `json:"created,omitempty"`

	// List is the path of an array of strings purrmit added Item to (Taken false) or took Item
	// out of (Taken true): a rule of the app's own (store.HowRule), such as Claude Code's
	// disabledMcpjsonServers. The undo does the opposite, finding the item by its value.
	List  path   `json:"list,omitempty"`
	Item  string `json:"item,omitempty"`
	Taken bool   `json:"taken,omitempty"`
	// ListNew: purrmit created the list for Item (it was missing). The undo takes the list away
	// when it holds nothing but Item, so no empty list is left behind.
	ListNew bool `json:"list_new,omitempty"`

	HookSwitches []hookSwitch `json:"hook_switches,omitempty"`
	// HookSource is the file whose handlers the HookSwitches keys name (a hooks.json, or the
	// config file itself for inline [hooks]); empty in copies written before it was kept.
	HookSource string `json:"hook_source,omitempty"`

	// Masked holds only variable names, never values. The installed entry's digest
	// leaves out these values because a short key could be guessed from its digest.
	Masked []string `json:"masked,omitempty"`
	// Inputs are the ids of the VS Code inputs an install added with its server, InputDigests
	// the tree digest of each as written (no value: an input holds a prompt), InputsNew whether
	// the list of inputs came with them.
	Inputs       []string          `json:"inputs,omitempty"`
	InputDigests map[string]string `json:"input_digests,omitempty"`
	InputsNew    bool              `json:"inputs_new,omitempty"`

	// Command is the digest of the entry's command when purrmit rewrote its arguments (HowArgs):
	// the undo puts old arguments back only under the same command.
	Command string `json:"command,omitempty"`
}

var errBadUndo = fmt.Errorf("%w: it does not decode", ErrNoCopy)

// path is a writer.Path as an undo file keeps it: a key ({"k":"x"}) or an index ({"i":0}) per step.
type path []step

type step struct {
	Key   *string `json:"k,omitempty"`
	Index *int    `json:"i,omitempty"`
}

func pathOf(p writer.Path) path {
	out := make(path, len(p))
	for i, st := range p {
		if st.Index < 0 {
			k := st.Key
			out[i].Key = &k
		} else {
			n := st.Index
			out[i].Index = &n
		}
	}
	return out
}

func (p path) writer() (writer.Path, bool) {
	out := make(writer.Path, len(p))
	for i, st := range p {
		switch {
		case st.Key != nil && st.Index == nil:
			out[i] = writer.K(*st.Key)
		case st.Index != nil && st.Key == nil && *st.Index >= 0:
			out[i] = writer.I(*st.Index)
		default:
			return nil, false
		}
	}
	return out, true
}

func formatName(f formats.Format) string {
	switch f {
	case formats.JSON:
		return "json"
	case formats.JSONC:
		return "jsonc"
	case formats.TOML:
		return "toml"
	}
	return ""
}

func (u *undoFile) format() (formats.Format, bool) {
	switch u.Format {
	case "json":
		return formats.JSON, true
	case "jsonc":
		return formats.JSONC, true
	case "toml":
		return formats.TOML, true
	}
	return 0, false
}

func (u *undoFile) entry() writer.Path {
	p, _ := u.Entry.writer()
	return p
}

// key is the entry's own key: the last key step of its path.
func (u *undoFile) key() string {
	for i := len(u.Entry) - 1; i >= 0; i-- {
		if u.Entry[i].Key != nil {
			return *u.Entry[i].Key
		}
	}
	return ""
}

func readUndo(e *env.Env, id string) (*undoFile, error) {
	data, err := store.ReadCopy(e, id)
	if errors.Is(err, store.ErrNoSuchChange) {
		return nil, err
	}
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrNoCopy, err)
	}
	var u undoFile
	if json.Unmarshal(data, &u) != nil || u.Version != undoVersion || u.File == "" {
		return nil, errBadUndo
	}
	if u.Moved != "" {
		if !filepath.IsAbs(u.Moved) || !within(u.Moved, movedDir(e)) {
			return nil, errBadUndo
		}
		return &u, nil
	}
	if len(u.HookSwitches) > 0 {
		if !validHookSwitchCopy(&u) {
			return nil, errBadUndo
		}
		return &u, nil
	}
	if len(u.Entry) == 0 {
		return nil, errBadUndo
	}
	if _, ok := u.format(); !ok {
		return nil, errBadUndo
	}
	if (u.Role == clients.RoleHook) != (len(u.Hooks) > 0) || (len(u.Hooks) > 0 && (u.Name == "" || u.Program == "")) {
		return nil, errBadUndo
	}
	if _, ok := u.Entry.writer(); !ok {
		return nil, errBadUndo
	}
	if _, ok := u.Switch.writer(); !ok {
		return nil, errBadUndo
	}
	if _, ok := u.Created.writer(); !ok {
		return nil, errBadUndo
	}
	if _, ok := u.List.writer(); !ok {
		return nil, errBadUndo
	}
	if _, ok := u.Args.writer(); !ok || (len(u.Args) > 0) != (u.ArgsText != "") {
		return nil, errBadUndo
	}
	return &u, nil
}

// takenOut parses the text of a taken-out entry: in JSON the value, in TOML the tables, of which
// the entry is the node at its path.
func (u *undoFile) takenOut() (*formats.Node, error) {
	format, _ := u.format()
	if format != formats.TOML {
		format = formats.JSONC
	}
	doc, err := formats.Parse([]byte(u.Text), format)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", errBadUndo, err)
	}
	if format == formats.TOML {
		keys := make([]string, 0, len(u.Entry))
		for _, st := range u.Entry {
			if st.Key == nil {
				return nil, errBadUndo
			}
			keys = append(keys, *st.Key)
		}
		if n := doc.Root.Path(keys...); n != nil {
			return n, nil
		}
		return nil, errBadUndo
	}
	return doc.Root, nil
}

// copied is a taken-out entry as the clients package reads it back into a record.
func (u *undoFile) copied() (clients.Copied, error) {
	if u.Moved != "" {
		return clients.Copied{
			App: model.ClientID(u.App), Role: u.Role, Scope: model.ScopeFromCode(u.Scope),
			File: u.File, Project: u.Project, Dir: u.Moved,
		}, nil
	}
	if u.Role == clients.RoleHook {
		events, err := hookEvents(u.Hooks)
		if err != nil {
			return clients.Copied{}, err
		}
		return clients.Copied{
			App: model.ClientID(u.App), Role: u.Role, Scope: model.ScopeFromCode(u.Scope),
			File: u.File, Project: u.Project, Key: u.Name, Entry: events,
		}, nil
	}
	node, err := u.takenOut()
	if err != nil {
		return clients.Copied{}, err
	}
	return clients.Copied{
		App: model.ClientID(u.App), Role: u.Role, Scope: model.ScopeFromCode(u.Scope),
		File: u.File, Project: u.Project, Key: u.key(), Entry: node,
	}, nil
}

// digest is what a history row keeps of an entry: enough to tell a change, nothing to read back.
func digest(text string) string {
	sum := sha256.Sum256([]byte(text))
	return hex.EncodeToString(sum[:16])
}

// treeDigest is the digest of a parsed entry, the same whatever its formatting and the order of
// its keys: a switch flipped back by hand and a file reformatted by its app are not a change.
func treeDigest(n *formats.Node) string {
	var b []byte
	var walk func(n *formats.Node)
	walk = func(n *formats.Node) {
		if n == nil {
			b = append(b, 0)
			return
		}
		b = append(b, byte(n.Kind))
		switch n.Kind {
		case formats.Object:
			last := map[string]*formats.Node{}
			keys := []string{}
			for _, m := range n.Members {
				if _, dup := last[m.Key]; !dup {
					keys = append(keys, m.Key)
				}
				last[m.Key] = m.Value
			}
			sort.Strings(keys)
			b = fmt.Appendf(b, "{%d", len(keys))
			for _, k := range keys {
				b = fmt.Appendf(b, "%q:", k)
				walk(last[k])
			}
		case formats.Array:
			b = fmt.Appendf(b, "[%d", len(n.Items))
			for _, it := range n.Items {
				walk(it)
			}
		case formats.Bool:
			b = fmt.Appendf(b, "%t", n.Bool)
		default:
			b = fmt.Appendf(b, "%q", n.Text)
		}
	}
	walk(n)
	return digest(string(b))
}

// at returns the node at a writer path, nil when it is missing.
func at(root *formats.Node, p writer.Path) *formats.Node {
	n := root
	for _, st := range p {
		if n == nil {
			return nil
		}
		if st.Index < 0 {
			n = n.Get(st.Key)
			continue
		}
		if n.Kind != formats.Array || st.Index >= len(n.Items) {
			return nil
		}
		n = n.Items[st.Index]
	}
	return n
}

// parseAfter parses the result of a plan (verified already, so it parses).
func parseAfter(p *writer.Plan) (*formats.Node, error) {
	doc, err := formats.Parse(p.After, p.Format)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", writer.ErrUnsafe, err)
	}
	return doc.Root, nil
}

// within reports path strictly inside dir (a moved folder is never the moved folder itself).
func within(path, dir string) bool {
	rel, err := filepath.Rel(dir, path)
	return err == nil && rel != "." && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) && !filepath.IsAbs(rel)
}
