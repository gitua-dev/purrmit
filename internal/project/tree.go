package project

import (
	"path"
	"regexp"
	"slices"
	"sort"
	"strings"

	"github.com/gitua-dev/purrmit/internal/model"
	"github.com/gitua-dev/purrmit/internal/textfile"
)

// Input is a project as far as it is at hand.
type Input struct {
	// Bundle holds the files that were read; paths start at the root of the project.
	Bundle *model.Bundle
	// Listed names every file of the project when the bundle holds only some of them; nil when the
	// bundle is all there is.
	Listed []string
	// Away are the listed ones that are no files: links, which say where they lead once they are
	// read, and submodules, which hold nothing here.
	Away []string
	// Cut is true when the list of files itself is not complete.
	Cut bool
}

// state says what is known of a path of the project.
type state uint8

const (
	absent state = iota
	// folder: something of the project lies under it.
	folder
	read
	// unread: there, and it could not be read.
	unread
	// listed: there, and nobody asked for it yet.
	listed
	// unknown: the list of files is cut, so it may be there.
	unknown
)

// maxLinks bounds the links followed for one path.
const maxLinks = 16

// tree answers questions about the files of a project. Names are looked up without regard to case:
// on Windows and macOS an app opens .Claude/Settings.json as its own.
type tree struct {
	files map[string]*model.BundleFile // by path as written
	state map[string]state             // read, unread or listed, by path as written
	names map[string][]string          // the spellings of a path, by its lower case
	links map[string]string            // targets as written, by path in lower case
	// away are the places that hold something this package does not see, by path in lower case: a
	// link nobody read yet (true), or one that cannot be read and a submodule (false).
	away map[string]bool
	// need are links that have to be read to know what lies behind them, gone the places an app
	// looks into that stay out of sight. Both are filled while the tree is asked.
	need, gone map[string]bool
	// modules are the submodules among the places in away: each is a folder. dirs are the folders of
	// the project, in lower case, and bases its files by the lower case of their last name.
	modules map[string]string
	dirs    map[string]bool
	bases   map[string][]string
	// skipped are the folders that were not read, in lower case, without the slash.
	skipped []string
	paths   []string // every file, sorted
	cut     bool
}

func newTree(in Input) *tree {
	t := &tree{
		files: map[string]*model.BundleFile{}, state: map[string]state{}, names: map[string][]string{},
		links: map[string]string{}, away: map[string]bool{}, need: map[string]bool{}, gone: map[string]bool{},
		modules: map[string]string{}, dirs: map[string]bool{}, bases: map[string][]string{}, cut: in.Cut,
	}
	b := in.Bundle
	if b == nil {
		b = &model.Bundle{}
	}
	set := func(p string, s state) {
		if _, known := t.state[p]; !known {
			low := strings.ToLower(p)
			t.names[low] = append(t.names[low], p)
			t.paths = append(t.paths, p)
		}
		t.state[p] = s
	}
	for _, p := range in.Listed {
		set(p, listed)
	}
	for _, f := range b.Binary {
		set(f.Path, unread)
	}
	for _, u := range b.Unread {
		if dir, isDir := strings.CutSuffix(u.Path, "/"); isDir {
			t.skipped = append(t.skipped, strings.ToLower(dir))
			continue
		}
		set(u.Path, unread)
		t.cut = t.cut || u.Reason == model.UnreadLimit && u.More
	}
	for i := range b.Files {
		f := &b.Files[i]
		t.files[f.Path] = f
		// A file read only in part stays one that was not read to its end.
		if t.state[f.Path] != unread {
			set(f.Path, read)
		}
	}
	for p, target := range b.Links {
		t.links[strings.ToLower(p)] = target
		set(p, unread)
	}
	sort.Strings(t.paths)
	for _, p := range t.paths {
		low := strings.ToLower(p)
		t.bases[path.Base(low)] = append(t.bases[path.Base(low)], low)
		for dir := path.Dir(low); dir != "." && !t.dirs[dir]; dir = path.Dir(dir) {
			t.dirs[dir] = true
		}
	}
	for _, p := range in.Away {
		t.away[strings.ToLower(p)] = t.state[p] == listed
	}
	for _, u := range b.Unread {
		if u.Reason == model.UnreadLink {
			// A link says where it leads; what does not is a submodule.
			at := strings.TrimSuffix(u.Path, "/")
			t.away[strings.ToLower(at)], t.modules[strings.ToLower(at)] = false, at
		}
	}
	for _, p := range t.submodules() {
		t.away[strings.ToLower(p)], t.modules[strings.ToLower(p)] = false, p
	}
	for p := range t.links {
		delete(t.away, p)
		delete(t.modules, p)
	}
	return t
}

// submodule is the line of .gitmodules that says where another repository belongs.
var submodule = regexp.MustCompile(`(?m)^[ \t]*path[ \t]*=[ \t]*(.+?)[ \t\r]*$`)

// submodules are the folders of other repositories that hold nothing here: an archive leaves them
// out without a word.
func (t *tree) submodules() []string {
	f := t.files[".gitmodules"]
	if f == nil {
		return nil
	}
	var out []string
	for _, m := range submodule.FindAllSubmatch(f.Data, -1) {
		if at, ok := inside("", strings.Trim(string(m[1]), `"`)); ok && at != "" && !t.dirs[strings.ToLower(at)] {
			out = append(out, at)
		}
	}
	return out
}

// way says how a path was followed.
type way uint8

const (
	// whole: to its end.
	whole way = iota
	// waits: to a link nobody read yet.
	waits
	// ends: to a place that is out of sight: a submodule, a link that cannot be read, leaves the
	// project or goes round.
	ends
)

// resolve follows the links of a path inside the project. to is the path it comes to, the link to
// read first, or the place on p where the way ends.
func (t *tree) resolve(p string) (to string, w way) {
	first := ""
	for range maxLinks {
		at, rest := "", p
		followed := false
		for rest != "" {
			var part string
			part, rest, _ = strings.Cut(rest, "/")
			at = join(at, part)
			low := strings.ToLower(at)
			target, isLink := t.links[low]
			unreadYet, away := t.away[low]
			if !isLink && !away {
				continue
			}
			if first == "" {
				first = at
			}
			if away && unreadYet {
				return t.spelled(at), waits
			}
			next, ok := inside(path.Dir(at), target)
			if away || !ok {
				return first, ends
			}
			p, followed = join(next, rest), true
			break
		}
		if !followed {
			return p, whole
		}
	}
	return first, ends
}

// spelled is a path as the project spells it.
func (t *tree) spelled(p string) string {
	if names := t.names[strings.ToLower(p)]; len(names) > 0 && !slices.Contains(names, p) {
		return names[0]
	}
	return p
}

// place is where a path that was not read ends: the file itself, or the folder on the way that is
// out of sight as a whole.
func (t *tree) place(p string) string {
	real, w := t.resolve(p)
	if w != whole {
		return real
	}
	if dir := t.skippedAt(real); dir != "" {
		return dir
	}
	return p
}

// skippedAt is the folder that was not read and holds p, "" when there is none.
func (t *tree) skippedAt(p string) string {
	low := strings.ToLower(p)
	for _, dir := range t.skipped {
		if low == dir || strings.HasPrefix(low, dir+"/") {
			return p[:len(dir)]
		}
	}
	return ""
}

// inside is a path as written in folder dir as a path of the project; false when it is absolute or
// leaves the project.
func inside(dir, p string) (string, bool) {
	p = strings.ReplaceAll(p, `\`, "/")
	if p == "" || strings.HasPrefix(p, "/") || strings.HasPrefix(p, "~") || len(p) > 1 && p[1] == ':' {
		return "", false
	}
	p = path.Join(dir, p)
	if p == ".." || strings.HasPrefix(p, "../") {
		return "", false
	}
	if p == "." {
		return "", true
	}
	return p, true
}

// at says what is known of one path, links followed; real is the file it leads to, spelled as the
// project spells it.
func (t *tree) at(p string) (real string, s state) {
	real, w := t.resolve(p)
	switch w {
	case waits:
		return real, listed
	case ends:
		return p, unread
	}
	if real == "" {
		return "", folder
	}
	low := strings.ToLower(real)
	if names := t.names[low]; len(names) > 0 {
		if !slices.Contains(names, real) {
			real = names[0]
		}
		return real, t.state[real]
	}
	if t.skippedAt(real) != "" {
		return real, unread
	}
	if t.dirs[low] {
		return real, folder
	}
	if t.cut {
		return real, unknown
	}
	return real, absent
}

// spellings are the files whose path is p in any case: two of them are two files on Linux, and the
// app takes the one of its own spelling, so all are looked at.
func (t *tree) spellings(p string) []string {
	if names := t.names[strings.ToLower(p)]; len(names) > 0 {
		return names
	}
	if real, s := t.at(p); s == read || s == unread || s == listed {
		return []string{real}
	}
	return nil
}

// under lists the files below folder dir, a link to a folder inside the project followed. Each has
// the path it is reached by and the file it is. A link on the way that was not read yet is needed, a
// place that is out of sight is gone.
func (t *tree) under(dir string) []place { return t.list(dir, false) }

// inside lists the files right inside folder dir: what is in the folders there, or out of sight in
// them, is not looked at.
func (t *tree) inside(dir string) []place { return t.list(dir, true) }

func (t *tree) list(dir string, flat bool) []place {
	var out []place
	seen := map[string]bool{}
	var walk func(shown, real string, depth int)
	walk = func(shown, real string, depth int) {
		if seen[strings.ToLower(real)] {
			return
		}
		if depth > maxLinks {
			t.gone[shown] = true
			return
		}
		seen[strings.ToLower(real)] = true
		for low, at := range t.modules {
			if in := strings.ToLower(real) + "/"; !flat && strings.HasPrefix(low, in) {
				t.gone[shown+"/"+at[len(in):]] = true
			}
		}
		for _, p := range t.below(real) {
			rel := p[len(real):]
			if real == "" {
				rel = "/" + p
			}
			low := strings.ToLower(p)
			if t.modules[low] != "" || flat && strings.Contains(rel[1:], "/") {
				continue
			}
			_, isLink := t.links[low]
			if _, away := t.away[low]; isLink || away {
				switch to, w := t.resolve(p); w {
				case waits:
					t.need[to] = true
					continue
				case ends:
					// Where its name says it is a file, whoever asks for that file tells it.
					if path.Ext(p) == "" && !flat {
						t.gone[shown+rel] = true
					}
				case whole:
					if _, s := t.at(to); s == folder {
						if !flat {
							walk(shown+rel, to, depth+1)
						}
						continue
					}
				}
			}
			out = append(out, place{Path: shown + rel, Real: p})
		}
	}
	real, w := t.resolve(dir)
	switch {
	case w == waits:
		t.need[real] = true
		return nil
	case w == ends:
		t.gone[real] = true
		return nil
	case t.skippedAt(real) != "":
		t.gone[t.skippedAt(real)] = true
		return nil
	}
	for _, d := range t.skipped {
		if low := strings.ToLower(real) + "/"; !flat && strings.HasPrefix(d, low) && openable(d+"/x") {
			t.gone[dir+"/"+d[len(low):]] = true
		}
	}
	walk(dir, real, 0)
	sort.Slice(out, func(i, j int) bool { return out[i].Path < out[j].Path })
	return out
}

// present reports a file or a folder of the project, or a link where one may be. It asks for nothing.
func (t *tree) present(p string) bool {
	real, w := t.resolve(p)
	low := strings.ToLower(real)
	return w != whole || len(t.names[low]) > 0 || t.dirs[low]
}

// place is a file and the path an app reaches it by.
type place struct{ Path, Real string }

// below lists the files whose path starts with a folder, in any case.
func (t *tree) below(dir string) []string {
	if dir == "" {
		return t.paths
	}
	low := strings.ToLower(dir) + "/"
	var out []string
	for _, p := range t.paths {
		if len(p) > len(low) && strings.EqualFold(p[:len(low)], low) {
			out = append(out, p)
		}
	}
	return out
}

// endsWith reports a file of the project whose path ends in p: a command started from another
// folder may mean it.
func (t *tree) endsWith(p string) bool {
	low := strings.ToLower(p)
	for _, f := range t.bases[path.Base(low)] {
		if strings.HasSuffix(f, "/"+low) {
			return true
		}
	}
	return false
}

// openable reports a path in a folder that is made on the computer of the user (dependencies), so
// that it says nothing when it is not in the project.
func openable(p string) bool { return !textfile.InSkippedDir(p) }

func join(a, b string) string {
	switch {
	case a == "":
		return b
	case b == "":
		return a
	}
	return a + "/" + b
}
