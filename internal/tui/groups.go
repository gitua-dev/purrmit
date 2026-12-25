package tui

import (
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/gitua-dev/purrmit/internal/clients"
	"github.com/gitua-dev/purrmit/internal/i18n"
	"github.com/gitua-dev/purrmit/internal/model"
	"github.com/gitua-dev/purrmit/internal/present"
	"github.com/gitua-dev/purrmit/internal/store"
	"github.com/gitua-dev/purrmit/internal/verdict"
)

// Collapsible groups: Overview
// and the page of an app are lists of groups, each with a header that opens or closes it. What
// the user chose is kept between launches (store.View); a closed group opens again when it holds
// a bad or worth-a-look thing it did not hold when it was closed.

// The keys of Overview's groups in store.View. An app's group is "app/<app id>/<kind>".
const (
	groupBad  = "home/bad"
	groupLook = "home/look"
	// groupUpdated holds the ordinary updates nobody answered yet.
	groupUpdated = "home/updated"
	// groupChecked holds what was checked with purrmit before it was installed.
	groupChecked = "home/checked"
	groupFine    = "home/fine"
	// groupOff holds what is turned off, with something bad found in it or not.
	groupOff  = "home/off"
	groupApps = "home/apps"
	// groupSkill is `ПОРАДА`, the offer of the agent skill.
	groupSkill = "home/skill"
)

// kindIDs are the identifiers of the groups of an app's page in store.View, never a localized
// name.
var kindIDs = map[present.Group]string{
	present.GroupSkills: "skills", present.GroupHooks: "hooks", present.GroupServers: "servers",
	present.GroupPlugins: "plugins", present.GroupAllowRules: "allow-rules", present.GroupSettings: "settings",
}

// appGroupKey is the key of a group of an app's page.
func appGroupKey(app *clients.AppResult, g present.Group) string {
	return "app/" + string(app.Spec.ID) + "/" + kindIDs[g]
}

// selection keeps a list's cursor on what it is on: when the entries of
// the list change under it (a group closed in another place, an answer, a rescan), the cursor
// goes back to the same entry; when that entry is gone (answered, moved to another group), to
// the entry that followed it in its group, else the one before it, else the group's header, else
// it stays on its row number, clamped. An entry's identity is "<group key>|<thing>", a header's
// "<group key>|".
type selection struct {
	prev []string
	id   string
}

// keep compares the entries with the ones seen last and moves the cursor when they changed.
func (k *selection) keep(n *nav, ids []string) {
	if len(ids) == 0 {
		k.prev, k.id = nil, ""
		return
	}
	if k.prev != nil && !slices.Equal(ids, k.prev) && k.id != "" {
		at := slices.Index(ids, k.id)
		if at < 0 {
			at = k.neighbour(ids)
		}
		if at >= 0 && at != n.cursor {
			n.to(at)
		}
	}
	n.cursor = clamp(n.cursor, 0, len(ids)-1)
	k.prev, k.id = slices.Clone(ids), ids[n.cursor]
}

// neighbour is where the cursor goes when its entry is gone: the nearest entry of the same group
// that is still there, the ones after it first (the next thing to look at after an answer), then
// the ones before it, ending with the header. -1 when the whole group is gone.
func (k *selection) neighbour(ids []string) int {
	group, _, ok := strings.Cut(k.id, "|")
	old := slices.Index(k.prev, k.id)
	if !ok || old < 0 {
		return -1
	}
	same := func(id string) bool { return strings.HasPrefix(id, group+"|") }
	for j := old + 1; j < len(k.prev) && same(k.prev[j]); j++ {
		if at := slices.Index(ids, k.prev[j]); at >= 0 {
			return at
		}
	}
	for j := old - 1; j >= 0 && same(k.prev[j]); j-- {
		if at := slices.Index(ids, k.prev[j]); at >= 0 {
			return at
		}
	}
	return -1
}

// groupHead is the header row of a group.
type groupHead struct {
	key string
	// v is the verdict whose mark the header carries; VerdictNone for none.
	v model.Verdict
	// off: the header carries the mark of what is off instead.
	off bool
	// updated: the header carries the mark of an ordinary update instead.
	updated bool
	title   string
	count   int
	open    bool
	// flagged gives the keys of the bad and worth-a-look things in the group now; it is called
	// only when the group is closed (toggleGroup), not for every frame.
	flagged func() []string
}

// groupOpen is whether a group is shown open: the user's last choice, else def. A group the user
// closed opens again when it holds a flagged thing it did not hold then; flagged gives those
// keys and is called only when that matters.
func (m *Model) groupOpen(key string, def bool, flagged func() []string) bool {
	st, ok := m.view.Groups[key]
	switch {
	case !ok:
		return def
	case st.Open:
		return true
	}
	for _, k := range flagged() {
		if !slices.Contains(st.Held, k) {
			return true
		}
	}
	return false
}

// toggleGroup opens or closes a group as the user asked and saves the choice at once. A closed
// group remembers what flagged things it held.
func (m *Model) toggleGroup(g groupHead) {
	st := store.GroupState{Open: !g.open}
	if g.open && g.flagged != nil {
		st.Held = g.flagged()
		slices.Sort(st.Held)
	}
	if m.view.Groups == nil {
		m.view.Groups = map[string]store.GroupState{}
	}
	m.view.Groups[g.key] = st
	if m.in.SaveView != nil {
		// The state is a convenience: a failed write keeps it for this launch only, in silence.
		_ = m.in.SaveView(m.view)
	}
}

// itemKeyRuns counts the lists of keys made, for the test that a frame makes none.
var itemKeyRuns int

// itemKeys are the keys of items (verdict.ItemKeys: the index of an app's records is built once).
func (m *Model) itemKeys(items []verdict.Item) []string {
	itemKeyRuns++
	return verdict.ItemKeys(m.in.Env, m.inv.Apps, items)
}

// refID is the identity of a record on screen: its app and its ID (cheap, kept in memory only).
func (m *Model) refID(r verdict.Ref) string {
	app := &m.inv.Apps[r.App]
	return string(app.Spec.ID) + ":" + app.Extensions[r.Ext].ID
}

// itemID is the identity of an item on screen: its first record, or the file it could not read.
func (m *Model) itemID(it verdict.Item) string {
	if it.Problem != nil || len(it.Refs) == 0 {
		file := ""
		if it.Problem != nil {
			file = it.Problem.File
		}
		return "problem:" + strconv.Itoa(it.ProblemApp) + ":" + file
	}
	return m.refID(it.Refs[0])
}

// arrow is the sign of an open or closed group: "▾" / "▸" in the rich look; "[-]" / "[+]" in
// the plain ones and in ASCII, because outside a terminal that paints its own colours the font
// is unknown, and mintty's default one draws the triangles as 3-pixel specks.
func (t theme) arrow(open bool) string {
	switch {
	case (t.ascii || !t.rich) && open:
		return "[-]"
	case t.ascii || !t.rich:
		return "[+]"
	case open:
		return "▾"
	}
	return "▸"
}

// headMark is the symbol in the header of a group; "" for none.
func (t theme) headMark(g groupHead) string {
	switch {
	case g.updated:
		return t.updateMark()
	case g.off:
		return t.paint(stOff, present.StatusMark(present.Status{Off: true}, t.ascii))
	case g.v != model.VerdictNone:
		return t.mark(g.v)
	}
	return ""
}

// groupHeader is the header row of a group and the thin rule under it: the marker when it is
// selected, ▾ or ▸, the verdict mark, the title in capitals, the count on the right.
func (m *Model) groupHeader(g groupHead, title string, selected bool) []string {
	th := m.th
	arrow := th.paint(stDim, th.arrow(g.open))
	switch {
	case g.count == 0:
		// Nothing to open: no sign that promises it.
		arrow = strings.Repeat(" ", present.Width(th.arrow(false)))
	case selected:
		arrow = th.paint(stAccent, th.arrow(g.open))
	}
	text := arrow + " "
	if mark := th.headMark(g); mark != "" {
		text += mark + " "
	}
	text += th.paint(stBold, title)
	count := th.paint(stDim, strconv.Itoa(g.count))
	first := m.spread("  "+text, count)
	if selected {
		first = m.spreadSel(th.onLine(th.selBG(), th.markerPainted()+" "+text), count)
	}
	return []string{first, th.rule(m.contentWidth())}
}

// groupPreview is the pane of a group header: what the group is and what Enter does.
func (m *Model) groupPreview(g groupHead, about *i18n.Msg, w int) []string {
	loc, th := m.loc, m.th
	head := th.paint(stBold, th.truncate(g.title+present.Sep+strconv.Itoa(g.count), w-th.markWidth()-1))
	if mark := th.headMark(g); mark != "" {
		head = mark + " " + head
	}
	state, action := i18n.GroupUnfolded, i18n.PaneCollapse
	if !g.open {
		state, action = i18n.GroupFolded, i18n.PaneExpand
	}
	out := []string{head, th.paint(stDim, loc.T(state)), ""}
	out = append(out, wrap(loc.T(about), w)...)
	if !g.open && m.in.SaveView != nil {
		// Only where the choice is kept: the demo forgets it.
		out = append(out, "")
		for _, l := range wrap(loc.T(i18n.GroupStaysFolded), w) {
			out = append(out, th.paint(stDim, l))
		}
	}
	return append(out, "", th.paint(stKey, keyEnter)+" "+th.paint(stDim, loc.T(action)))
}

// twinRef is one record of the inventory: the app and the extension, by index.
type twinRef struct{ app, ext int }

// findTwins finds the things (verdict.ThingList: one thing may be loaded by several apps) that
// share a name and a kind with another thing in a different folder: two different skills both
// called "summarize" read as one thing listed twice. Every record of
// such a thing gets the part of its folder that differs ("config" and "antigravity" for
// ~/.gemini/config/skills and ~/.gemini/antigravity/skills, ".claude" and ".agents" for the
// skills of ~/.claude and ~/.agents). One map for every place that names a thing (the rows of
// home, of an app and of search, the pane), so none of them loses it (the
// row cut it first, the pane never had it).
func (m *Model) findTwins() map[twinRef]string {
	type entry struct {
		refs []verdict.Ref
		dir  string
	}
	same := map[string][]entry{}
	var order []string
	for _, th := range verdict.ThingList(m.inv.Apps) {
		ext := &m.inv.Apps[th.Refs[0].App].Extensions[th.Refs[0].Ext]
		if ext.File == "" {
			continue
		}
		dir := filepath.Dir(ext.File)
		if ext.Kind == model.KindSkill {
			// A skill's own folder carries its name, which is the same for all of them.
			dir = filepath.Dir(dir)
		}
		key := string(ext.Kind) + "\x00" + present.Name(m.loc, ext)
		if _, ok := same[key]; !ok {
			order = append(order, key)
		}
		same[key] = append(same[key], entry{th.Refs, m.in.Env.ShowPath(dir)})
	}
	out := map[twinRef]string{}
	for _, key := range order {
		var dirs []string
		for _, e := range same[key] {
			if !slices.Contains(dirs, e.dir) {
				dirs = append(dirs, e.dir)
			}
		}
		if len(dirs) < 2 {
			continue
		}
		split := make([][]string, len(dirs))
		for i, d := range dirs {
			split[i] = strings.FieldsFunc(d, func(r rune) bool { return r == '/' || r == '\\' })
		}
		for _, e := range same[key] {
			part := differing(split, slices.Index(dirs, e.dir))
			if part == "" {
				continue
			}
			for _, r := range e.refs {
				out[twinRef{r.App, r.Ext}] = part
			}
		}
	}
	return out
}

// twin is the part of the folder that tells the record from another one with its name and kind,
// or "" when there is none.
func (m *Model) twin(app, ext int) string {
	if m.twins == nil {
		m.twins = m.findTwins()
	}
	return m.twins[twinRef{app, ext}]
}

// withTwin puts the part of the folder (m.twin) in front of a text: the rows are cut at the end,
// so it goes before what is cut first (the app list), not after it.
func (m *Model) withTwin(app, ext int, text string) string {
	part := m.twin(app, ext)
	switch {
	case part == "":
		return text
	case text == "":
		return part
	}
	return part + present.Sep + text
}

// differing is the part of path i that the other paths do not share: the segments between their
// common beginning and their common end.
func differing(paths [][]string, i int) string {
	head, tail := len(paths[i]), len(paths[i])
	for _, p := range paths {
		h := 0
		for h < len(p) && h < len(paths[i]) && p[h] == paths[i][h] {
			h++
		}
		head = min(head, h)
		t := 0
		for t < len(p) && t < len(paths[i]) && p[len(p)-1-t] == paths[i][len(paths[i])-1-t] {
			t++
		}
		tail = min(tail, t)
	}
	if head+tail >= len(paths[i]) {
		return ""
	}
	return strings.Join(paths[i][head:len(paths[i])-tail], "/")
}

// fineRow is the row of a thing that is fine or off on Overview: the mark, the name, its kind, the apps that
// have it, and its state when it is not on.
func (m *Model) fineRow(f verdict.Thing) row {
	loc := m.loc
	ext := &m.inv.Apps[f.Refs[0].App].Extensions[f.Refs[0].Ext]
	// The kind, then the folder of a twin, then the apps: the apps are cut first.
	text := present.Kind(loc, ext.Kind) + present.Sep + m.withTwin(f.Refs[0].App, f.Refs[0].Ext, strings.Join(m.refNames(f.Refs), ", "))
	app, judged := m.shown(f.Refs[0])
	if part := present.PartOf(loc, app, ext); part != "" {
		text += present.Sep + part
	}
	r := row{v: model.VerdictOK, name: present.Name(loc, ext), text: text, dim: true}
	if judged.Judgement.Off || judged.State == model.StateNotApproved {
		r.off = judged.Judgement.Off
		r.tail, r.keepTail = present.StateTail(loc, judged, verdict.IsOffBad(app, judged)), true
	}
	return r
}

// indexOf finds a record of the inventory by its address; -1 when it is not one of them.
func (m *Model) indexOf(app *clients.AppResult, ext *model.Extension) (int, int) {
	for a := range m.inv.Apps {
		if &m.inv.Apps[a] != app {
			continue
		}
		for e := range app.Extensions {
			if &app.Extensions[e] == ext {
				return a, e
			}
		}
	}
	return -1, -1
}
