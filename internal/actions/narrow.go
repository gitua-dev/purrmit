package actions

import (
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/gitua-dev/purrmit/internal/env"
	"github.com/gitua-dev/purrmit/internal/formats"
	"github.com/gitua-dev/purrmit/internal/knowledge"
	"github.com/gitua-dev/purrmit/internal/launch"
	"github.com/gitua-dev/purrmit/internal/model"
	"github.com/gitua-dev/purrmit/internal/store"
	"github.com/gitua-dev/purrmit/internal/writer"
)

// «Звузити до папки» is offered for a server whose program the reference knows to take
// folders as arguments (knowledge.Entry.FolderSpots: the filesystem server's paths, the git
// server's --repository) and whose entry names at least one: the folder arguments are replaced by
// the one folder the user gives, in the entry's "args" as the app's file writes them. A server
// that gets its folders some other way (a container's mounts, the app's roots) is not narrowed
// here: the card says it cannot be.

// Errors of narrowing.
var (
	// ErrNoFolder: the folder to narrow to does not exist, or is not a folder
	// (`Папки ~/Notez не існує.`, the field stays open).
	ErrNoFolder = errors.New("actions: the folder does not exist")
	// ErrSame: the server already sees only that folder; nothing to write.
	ErrSame = errors.New("actions: the server already sees only that folder")
)

// narrowed is a server entry found again for narrowing: its file, its arguments as written and
// where the folder arguments are among them.
type narrowed struct {
	loc    located
	before []byte
	args   []string
	array  writer.Path // the path of the "args" array
	text   string      // the exact bytes of that array
	offset int         // index in args of the first argument the package gets (launch.Info.Rest)
	spots  []knowledge.FolderSpot
}

// narrowTarget finds a server again with the app's reader and reads its folder arguments from
// the file itself (the record's text is cleaned for display, the file's is what is rewritten).
func narrowTarget(e *env.Env, ext *model.Extension) (*narrowed, error) {
	if ext.State == model.StateDisabledByPurrmit || ext.Launch == nil {
		return nil, ErrNotOffered
	}
	r, ok := rule(ext)
	if !ok || !r.narrow || r.locate == nil {
		return nil, ErrNotOffered
	}
	loc, err := r.locate(e, ext)
	if errors.Is(err, writer.ErrUnsafe) {
		// An entry purrmit does not write (an inline TOML table): no narrowing on the card.
		return nil, ErrNotOffered
	}
	if err != nil {
		return nil, err
	}
	before, doc, err := readDoc(e, loc)
	if err != nil {
		return nil, err
	}
	entry := at(doc.Root, loc.entry)
	command, _ := entry.Get("command").Str()
	node := entry.Get("args")
	args, isList := node.Strings()
	if !isList || len(args) == 0 {
		return nil, ErrNotOffered
	}
	l := &model.Launch{Command: command, Args: args}
	info := launch.Parse(l)
	ref := knowledge.Lookup(&model.Extension{Launch: l})
	if ref == nil || ref.Access[model.LineFiles.Code()].Level != knowledge.LevelFolders || info.Runner == launch.RunnerDocker {
		return nil, ErrNotOffered
	}
	offset := len(args) - len(info.Rest)
	if offset < 0 || !slices.Equal(args[offset:], info.Rest) {
		return nil, ErrNotOffered
	}
	spots := ref.FolderSpots(info.Rest)
	if len(spots) == 0 {
		return nil, ErrNotOffered
	}
	array := append(slices.Clone(loc.entry), writer.K("args"))
	text, err := writer.StringArrayText(doc, array)
	if err != nil {
		return nil, err
	}
	return &narrowed{loc: loc, before: before, args: args, array: array, text: text, offset: offset, spots: spots}, nil
}

// NarrowFolders returns the folders a server is given now, as its file writes them (the card's
// `Зараз:` and the folders the field offers); ErrNotOffered when it cannot be narrowed.
func NarrowFolders(e *env.Env, ext *model.Extension) ([]string, error) {
	t, err := narrowTarget(e, ext)
	if err != nil {
		return nil, err
	}
	out := make([]string, 0, len(t.spots))
	for _, s := range t.spots {
		out = append(out, s.Value)
	}
	return out, nil
}

// PrepareNarrow plans narrowing a server to one folder: the first folder argument becomes folder,
// the others go (with their flags). A folder given as "~/..." is written as the full path: the
// app starts the server without a shell, so "~" would not be read as the home folder.
func PrepareNarrow(e *env.Env, ext *model.Extension, folder string) (*Change, error) {
	return writable(e)(prepareNarrow(e, ext, folder))
}

func prepareNarrow(e *env.Env, ext *model.Extension, folder string) (*Change, error) {
	t, err := narrowTarget(e, ext)
	if err != nil {
		return nil, err
	}
	path, resolution, err := narrowPath(e, folder)
	if err != nil {
		return nil, err
	}
	argPath := func(i int) writer.Path {
		return append(slices.Clone(t.array), writer.I(t.offset+i))
	}
	first := t.spots[0]
	var edits []writer.Edit
	if replacement := first.Prefix + path; replacement != t.args[t.offset+first.Index] {
		edits = append(edits, writer.Set(argPath(first.Index), writer.String(replacement)))
	}
	for _, spot := range t.spots[1:] {
		if spot.Flag >= 0 {
			edits = append(edits, writer.Delete(argPath(spot.Flag)))
		}
		edits = append(edits, writer.Delete(argPath(spot.Index)))
	}
	if len(edits) == 0 {
		return nil, ErrSame
	}
	plan, err := writer.Make(t.loc.file, t.loc.format, t.before, edits...)
	if err != nil {
		return nil, err
	}
	after, err := formats.Parse(plan.After, plan.Format)
	if err != nil {
		return nil, err
	}
	written, err := writer.StringArrayText(after, t.array)
	if err != nil {
		return nil, err
	}
	u := undoOf(ext, t.loc)
	u.Args, u.ArgsText = pathOf(t.array), t.text
	if entry := at(after.Root, t.loc.entry); entry != nil {
		command, _ := entry.Get("command").Str()
		u.Command = digest(command)
	}
	data, err := json.Marshal(u)
	if err != nil {
		return nil, err
	}
	row := rowOf(e, ext, store.ActionNarrow, store.HowArgs, digest(written))
	row.Folder = e.TildePath(path)
	now := make([]folderLocation, len(t.spots))
	wider := true
	for i, spot := range t.spots {
		now[i] = locateFolder(e, spot.Value)
		if now[i].known && pathWithin(resolution.path, now[i].path) {
			wider = false
		}
	}
	plan.CheckBeforeApply = func(e *env.Env) error {
		if got := locateFolder(e, path); got != resolution {
			return writer.ErrChanged
		}
		for i, spot := range t.spots {
			if locateFolder(e, spot.Value) != now[i] {
				return writer.ErrChanged
			}
		}
		return nil
	}
	return &Change{plan: plan, add: &row, copy: data, wider: wider}, nil
}

// narrowPath checks the folder the user gave and returns it as it is written into the file.
func narrowPath(e *env.Env, folder string) (string, folderLocation, error) {
	path := expandFolder(e, folder)
	if !absoluteFolder(e.OS, path) {
		return "", folderLocation{}, ErrNoFolder
	}
	location := locateFolder(e, path)
	if !location.exists {
		return "", folderLocation{}, fmt.Errorf("%w: %s", ErrNoFolder, e.TildePath(path))
	}
	return path, location, nil
}

// absoluteFolder uses the client's path syntax. A slash-rooted fixture also works for an
// injected Windows environment on a POSIX test host.
func absoluteFolder(goos, p string) bool {
	if strings.HasPrefix(p, "/") {
		return true
	}
	if goos != "windows" {
		return false
	}
	if strings.HasPrefix(p, `\\`) {
		return true
	}
	return len(p) >= 3 && p[1] == ':' && (p[2] == '\\' || p[2] == '/') &&
		(p[0] >= 'a' && p[0] <= 'z' || p[0] >= 'A' && p[0] <= 'Z')
}

// argsBack puts the arguments back as they were written before purrmit narrowed them. It also
// accepts the tree digest stored by older versions that recorded only semantic changes.
func argsBack(u *undoFile, row store.HistoryRow, doc *formats.Doc, replace bool) (writer.Edit, error) {
	argsPath, _ := u.Args.writer()
	now := at(doc.Root, argsPath)
	if now == nil {
		return writer.Edit{}, ErrGone
	}
	var old *writer.Value
	var err error
	if doc.Format == formats.TOML {
		old, err = writer.RawTOMLStringArray(u.ArgsText)
	} else {
		old, err = writer.RawJSON(u.ArgsText)
	}
	if err != nil {
		return writer.Edit{}, fmt.Errorf("%w: %w", errBadUndo, err)
	}
	// An exact restoration already satisfies undo. If only the values were restored, the spelling
	// still matters and the normal undo conflict applies.
	current, textErr := writer.StringArrayText(doc, argsPath)
	if textErr == nil && current == u.ArgsText {
		return writer.Edit{}, errAlreadyBack
	}
	unchanged := textErr == nil && digest(current) == row.Digest
	if !replace && !unchanged && treeDigest(now) != row.Digest {
		return writer.Edit{}, ErrArgsChanged
	}
	if u.Command != "" && !replace {
		// The saved arguments can only be restored under their original command. Under another one
		// they are not put back without asking.
		command, _ := at(doc.Root, u.entry()).Get("command").Str()
		if digest(command) != u.Command {
			return writer.Edit{}, ErrConflict
		}
	}
	return writer.Set(argsPath, old), nil
}
