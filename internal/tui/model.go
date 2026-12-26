package tui

import (
	"context"
	"errors"
	"maps"
	"slices"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/gitua-dev/purrmit/internal/check"
	"github.com/gitua-dev/purrmit/internal/clients"
	"github.com/gitua-dev/purrmit/internal/i18n"
	"github.com/gitua-dev/purrmit/internal/inventory"
	"github.com/gitua-dev/purrmit/internal/present"
	"github.com/gitua-dev/purrmit/internal/store"
)

const defaultScanDelay = 300 * time.Millisecond

// Model is the whole interface. Create it with New and run it with Bubble Tea.
type Model struct {
	in       Input
	settings store.Settings
	loc      i18n.Loc
	th       theme
	w, h     int

	// Discovery state.
	loaded   bool
	showScan bool
	scanned  []clients.AppResult
	inv      inventory.Inventory
	// twins caches findTwins for the inventory on screen; nil until asked.
	twins map[twinRef]string
	// skills caches the targets of the agent skill for the inventory on screen (skill.go).
	skills skillCache

	// greet is true for the whole first session: home shows the cat's greeting.
	greet bool
	// firstSaved: the settings of a first run without the lookups question were saved.
	firstSaved bool
	// ask is true while the one-time lookups question is open.
	ask       bool
	askCursor int
	// saveFailed is set when the last settings change could not be stored.
	saveFailed bool
	// flash is a short line over the footer ("Запам'ятав."), until the next key or click.
	flash Words

	stack []screen

	// depth is the colour depth in use; section is the section the stack belongs to and roots
	// its five root screens, kept so that a section opens where it was left.
	depth   Depth
	section int
	roots   [numSections]screen
	// colW, when set, is the width the screens draw to (a list with a pane next to it).
	colW int

	// menuFocus is true while the arrows move along the menu: ← from the top level
	// of a section puts the focus there, →, Enter or Esc take it back into the content.
	menuFocus bool
	// view is which groups are open or closed, as the user left them (store.View).
	view store.View
	// scannedAt is when the scan on screen finished (the bottom of the sidebar).
	scannedAt time.Time

	// The check of a link: checkSeq tags each run, checkRun is the one running now and
	// checkCancel cancels it (nil when none runs).
	checkSeq, checkRun int
	checkCancel        context.CancelFunc

	// The lookups of what is installed (lookups.go): the phase of this launch's round, its tag
	// and its cancel (nil when none runs).
	lookupPhase  lookupPhase
	lookupSeq    int
	lookupCancel context.CancelFunc
	// lookupAsked are the targets asked about in this launch (key → release), each once: a write
	// that brings a release not asked about gets a round of its own.
	lookupAsked map[string]string
	// lookupMerge: the running round asks about what a write brought; its answers join m.lookups.
	lookupMerge bool
	// lookupRescan: a scan came after the last round started; notAsked is looked at once.
	lookupRescan bool

	// The change being written (write.go): its tag, and what to tell once it and the scan after
	// it are through (nil when none runs). lookups are the answers of this launch's lookups, put
	// back on every new scan.
	writeSeq   int
	writeAfter writeAfter
	// writePlan is the plan of the write in progress: its Seen and Added are read after it.
	writePlan *Plan
	// written: that plan is written, and the scan after it runs.
	written bool
	// then is what a writeAfter left to run next: the writes of an install, or the write a
	// scan was made for (install_done.go). It runs once the write it followed is told.
	then    tea.Cmd
	lookups *check.Lookups

	// opened are the things checked before they were installed whose card was opened in this
	// launch (itemID): they leave home's group "Нове, перевірене".
	opened map[string]bool
}

// New builds the interface from its input.
func New(in Input) *Model {
	if in.ScanDelay == 0 {
		in.ScanDelay = defaultScanDelay
	}
	m := &Model{
		in:       in,
		settings: in.Settings,
		greet:    in.FirstRun,
		ask:      in.Lookups && in.Settings.Lookups != store.LookupsYes && in.Settings.Lookups != store.LookupsNo,
		// The question opens on its recommended answer; the card says what is sent and where.
		askCursor: 0,
	}
	m.loc = m.language()
	m.setDepth(in.Depth)
	m.view = store.View{Groups: maps.Clone(in.View.Groups)}
	return m
}

// setDepth picks the colour depth: DepthAuto follows Input.Color, DepthTerminal draws with 16
// colours until the program reports the terminal's profile. Without Input.Color nothing is
// painted whatever the depth.
func (m *Model) setDepth(d Depth) {
	switch {
	case !m.in.Color:
		d = DepthNone
	case d == DepthAuto, d == DepthTerminal:
		d = Depth16
	}
	m.depth = d
	m.th = newTheme(d, m.in.ASCII)
}

// language follows the command line, then the setting, then the system locale.
func (m *Model) language() i18n.Loc {
	if lang, ok := i18n.Parse(m.in.Language); ok {
		return i18n.Loc{Lang: lang}
	}
	if lang, ok := i18n.Parse(m.settings.Language); ok && m.settings.Language != store.LanguageSystem {
		return i18n.Loc{Lang: lang}
	}
	return i18n.Loc{Lang: i18n.Detect(m.in.Locale)}
}

// Messages of the discovery goroutine.
type (
	scanAppMsg struct {
		app clients.AppResult
		ch  <-chan tea.Msg
	}
	scanDoneMsg struct{ inv inventory.Inventory }
	scanSlowMsg struct{}
)

// Init starts discovery and the timer after which the scan screen appears.
func (m *Model) Init() tea.Cmd {
	return tea.Batch(m.startScan(), tea.Tick(m.in.ScanDelay, func(time.Time) tea.Msg { return scanSlowMsg{} }))
}

func (m *Model) startScan() tea.Cmd {
	ch := make(chan tea.Msg, 4)
	load := m.in.Load
	go func() {
		defer close(ch)
		var inv inventory.Inventory
		if load != nil {
			inv = load(func(app clients.AppResult) { ch <- scanAppMsg{app: app} })
		}
		ch <- scanDoneMsg{inv: inv}
	}()
	return waitScan(ch)
}

func waitScan(ch <-chan tea.Msg) tea.Cmd {
	return func() tea.Msg {
		msg, ok := <-ch
		if !ok {
			return nil
		}
		if a, isApp := msg.(scanAppMsg); isApp {
			a.ch = ch
			return a
		}
		return msg
	}
}

// Update handles one message.
func (m *Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	var cmd tea.Cmd
	// The cursor is put back on what it was on before this message acts, in case the list
	// changed under it since the last frame.
	m.keepSelection()
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.w, m.h = msg.Width, msg.Height
		if a, ok := m.roots[secApps].(*appsSection); ok && !m.wide() {
			// One column has no right pane to keep the focus in.
			a.focusRight = false
		}
	case scanAppMsg:
		m.scanned = append(m.scanned, msg.app)
		cmd = waitScan(msg.ch)
	case tea.ColorProfileMsg:
		if m.in.Depth == DepthTerminal && m.in.Color {
			m.setDepth(depthOf(msg.String()))
		}
	case scanDoneMsg:
		m.inv = msg.inv
		m.twins = nil
		m.skills = skillCache{}
		m.loaded = true
		m.showScan = false
		if m.in.Env != nil {
			m.scannedAt = m.in.Env.Now()
		}
		m.roots = [numSections]screen{newHome(m), newAppsSection(m), newLink(), newSettings(m), newHelp(m)}
		m.switchTo(secOverview)
		if err := m.memoryError(); err != nil && !errors.Is(err, store.ErrNewerState) {
			// The answer could not be kept: the question would come back at every start and cover
			// the line that says why. Settings has the same switch.
			m.ask = false
		}
		if m.in.FirstRun && !m.ask && !m.firstSaved {
			// No question to answer (a build without the lookups): the settings are saved as they
			// are, so the next launch is not a first run again. The lookups stay unanswered and
			// are asked about by the build that does them.
			m.firstSaved = true
			m.saveSettings()
		}
	case scanSlowMsg:
		if !m.loaded {
			m.showScan = true
		}
	case tea.KeyPressMsg:
		m.flash = nil
		cmd = m.onKey(msg)
	case tea.PasteMsg:
		if p, ok := m.top().(paster); ok && m.loaded && !m.ask {
			m.menuFocus = false
			p.paste(m, msg.Content)
		}
	case tea.MouseClickMsg:
		m.flash = nil
		cmd = m.onClick(msg.Mouse())
	case tea.MouseWheelMsg:
		switch msg.Button {
		case tea.MouseWheelUp:
			m.move(-1)
		case tea.MouseWheelDown:
			m.move(1)
		}
	case checkStepMsg, checkDoneMsg:
		cmd = m.onCheck(msg)
	case lookupDoneMsg:
		m.onLookups(msg)
	case writeDoneMsg, rescanDoneMsg:
		cmd = m.onWrite(msg)
	}
	m.dropLeftCheck()
	cmd = tea.Batch(cmd, m.syncLookups())
	m.syncScroll()
	return m, cmd
}

// screen is one screen of the interface. Each lives in its own file and is listed in
// screens.go.
type screen interface {
	render(m *Model) page
	nav() *nav
	// key sees a key before the shared keys; handled stops the shared handling.
	key(m *Model, k tea.KeyPressMsg) (handled bool, cmd tea.Cmd)
	// activate runs item i of the page (Enter, or a click on it).
	activate(m *Model, i int) tea.Cmd
}

// keeper is a screen whose list can change under its cursor (a group opened or closed elsewhere, an
// answer, a rescan): keep puts the cursor back on what it was on.
type keeper interface{ keep(m *Model) }

// keepSelection keeps the selection of the screen on top, and of the pane beside it.
func (m *Model) keepSelection() {
	if k, ok := m.top().(keeper); ok && m.loaded {
		k.keep(m)
	}
}

// paster is a screen with a text field that takes pasted text.
type paster interface{ paste(m *Model, s string) }

// paneClicker is a screen whose pane is a list too (the two panes of "2 Застосунки"): a click on
// row y of the pane's rows.
type paneClicker interface{ paneClick(m *Model, y int) tea.Cmd }

// nav is the cursor and the scroll offset of a screen. A screen opens at its top, whatever the
// place of its first item: the verdict of a page is its first lines. follow is set once the
// cursor moves, and from then on the window keeps the cursor in view; the arrows that scroll
// the page by lines (move) drop it again.
type nav struct {
	cursor, scroll int
	follow         bool
}

// to puts the cursor on item i and brings it into view.
func (n *nav) to(i int) { n.cursor, n.follow = i, true }

func (m *Model) top() screen {
	if len(m.stack) == 0 {
		return nil
	}
	return m.stack[len(m.stack)-1]
}

func (m *Model) push(s screen) {
	if s != nil {
		m.stack = append(m.stack, s)
	}
}

func (m *Model) pop() {
	if len(m.stack) > 1 {
		m.stack = m.stack[:len(m.stack)-1]
	}
}

func (m *Model) onKey(k tea.KeyPressMsg) tea.Cmd {
	if isInterrupt(k) {
		return tea.Quit
	}
	if !m.typing() {
		k = asCommandKey(k, m.pathStart())
	}
	if !m.loaded || m.tooSmall() {
		if k.String() == "q" || k.String() == "esc" {
			return tea.Quit
		}
		return nil
	}
	if m.ask {
		return m.askKey(k)
	}
	if m.menuFocus {
		return m.menuKey(k)
	}
	top := m.top()
	if handled, cmd := top.key(m, k); handled {
		return cmd
	}
	if d := k.String(); len(d) == 1 && d[0] >= '1' && d[0] < '1'+numSections {
		m.enter(int(d[0] - '1'))
		return nil
	}
	switch k.String() {
	case "up", "k", "shift+tab":
		m.move(-1)
	case "down", "j", "tab":
		m.move(1)
	case "pgup":
		m.move(-max(m.bodyHeight()-1, 1))
	case "pgdown":
		m.move(max(m.bodyHeight()-1, 1))
	case "home":
		m.move(-edge)
	case "end":
		m.move(edge)
	case "enter", "space", "right", "l":
		// → on an item of a list opens it, as Enter does.
		return m.activateCursor()
	case "esc", "left", "h":
		// One level out: back to the screen below, and from the top level of a section to the
		// menu.
		if len(m.stack) > 1 {
			m.pop()
		} else {
			m.menuFocus = true
		}
	case "backspace":
		m.pop()
	case "q":
		return tea.Quit
	case "/":
		m.open(ScreenSearch, nil)
	case ",":
		m.enter(secSettings)
	case "?":
		m.enter(secHelp)
	}
	return nil
}

// activateCursor runs the selected item of the top screen, once the window shows it.
func (m *Model) activateCursor() tea.Cmd {
	top := m.top()
	pg := m.page()
	n := top.nav()
	if n.cursor < 0 || n.cursor >= len(pg.items) {
		return nil
	}
	if flow, h := m.layout(pg); !shown(pg.items[n.cursor], n.scroll, flow, h) {
		// The choice is outside the window: show it first, nothing is done unseen.
		n.follow = true
		return nil
	}
	return top.activate(m, n.cursor)
}

// menuKey is a key while the menu has the focus: in the sidebar ↑↓ switch the section at once and
// →, Enter, Space or Esc go back into the content; in the top row of a narrow window ←→ switch and
// ↓, Enter, Space or Esc go back. A digit switches and goes into the content, as anywhere.
func (m *Model) menuKey(k tea.KeyPressMsg) tea.Cmd {
	s := k.String()
	if len(s) == 1 && s[0] >= '1' && s[0] < '1'+numSections {
		m.enter(int(s[0] - '1'))
		return nil
	}
	prev, next, in := "up", "down", []string{"right", "l", "enter", "space", "esc"}
	alt := map[string]string{"k": "up", "j": "down"}
	if !m.wide() {
		prev, next, in = "left", "right", []string{"down", "j", "enter", "space", "esc"}
		alt = map[string]string{"h": "left", "l": "right"}
	}
	if a, ok := alt[s]; ok {
		s = a
	}
	switch {
	case s == prev:
		m.switchTo(max(m.section-1, 0))
	case s == next:
		m.switchTo(min(m.section+1, numSections-1))
	case slices.Contains(in, s):
		m.menuFocus = false
	case s == "q":
		return tea.Quit
	case s == "/":
		m.menuFocus = false
		m.open(ScreenSearch, nil)
	case s == ",":
		m.enter(secSettings)
	case s == "?":
		m.enter(secHelp)
	}
	return nil
}

// edge is a move to the first or the last item and line of a page (Home, End).
const edge = 1 << 30

// move shifts the cursor of the top screen. Where there is no item to go to, or the next one is
// far beyond the window, it scrolls the page by lines instead, so that the text above the first
// item, below the last one and between two distant ones can always be read.
func (m *Model) move(delta int) {
	top := m.top()
	if top == nil || m.ask {
		return
	}
	n := top.nav()
	pg := m.page()
	if len(pg.items) == 0 {
		n.scroll += delta
		return
	}
	flow, h := m.layout(pg)
	next := clamp(n.cursor+delta, 0, len(pg.items)-1)
	switch {
	case (delta < -1 || delta > 1) && (n.cursor < 0 || pg.items[clamp(n.cursor, 0, len(pg.items)-1)].start >= flow):
		// The choice is in the tail (the answers of a card), or nothing is chosen yet (a card as
		// it opens): the arrows choose, and PgUp, PgDn, Home and End
		// scroll the text above. Without this the text could be read only with the wheel on a
		// small window.
		if delta > -edge && delta < edge {
			// A page is the part above the answers, not the whole window.
			delta = max(h-1, 1) * (delta / max(abs(delta), 1))
		}
		n.follow = false
		n.scroll = clamp(n.scroll+delta, 0, flow-h)
		if n.scroll > 0 && isRule(pg.body[n.scroll]) {
			// Not the rule of a section without its title.
			n.scroll--
		}
	case delta <= -edge || delta >= edge:
		n.cursor, n.follow = next, false
		n.scroll = clamp(delta, 0, flow-h)
	case next == n.cursor, (delta == 1 || delta == -1) && far(pg.items[next], n.scroll, flow, h):
		n.follow = false
		n.scroll = clamp(n.scroll+delta, 0, flow-h)
	default:
		n.to(next)
	}
}

// far reports that showing the item would jump over lines nobody has seen: the window would
// have to move by more than half of its height (and by more than the item itself).
func far(it span, scroll, flow, h int) bool {
	need := 0
	switch {
	case it.start >= flow:
		// An item of the tail is always in the window.
	case it.end > scroll+h:
		need = it.end - scroll - h
	case it.start < scroll:
		need = scroll - it.start
	}
	return need > max(h/2, it.end-it.start)
}

func abs(v int) int { return max(v, -v) }

func clamp(v, lo, hi int) int {
	if hi < lo {
		return lo
	}
	return min(max(v, lo), hi)
}

// syncScroll keeps the cursor of the top screen in view once it has moved (nav.follow).
func (m *Model) syncScroll() {
	top := m.top()
	if top == nil || m.w == 0 {
		return
	}
	n := top.nav()
	pg := m.page()
	flow, h := m.layout(pg)
	// A cursor below zero is "nothing chosen" (a card as it opens): it stays so until an arrow
	// chooses.
	if len(pg.items) > 0 && n.cursor >= 0 {
		n.cursor = min(n.cursor, len(pg.items)-1)
		if it := pg.items[n.cursor]; n.follow && it.start < flow {
			if it.start < n.scroll {
				n.scroll = it.start
			}
			if it.end > n.scroll+h {
				n.scroll = it.end - h
			}
			if n.cursor == 0 && it.end <= h {
				// The first item fits with everything above it: show the page from its top.
				n.scroll = 0
			}
		}
	}
	n.scroll = clamp(n.scroll, 0, flow-h)
}

func (m *Model) onClick(ms tea.Mouse) tea.Cmd {
	if ms.Button != tea.MouseLeft || !m.loaded || m.tooSmall() {
		return nil
	}
	if m.ask {
		return m.askClick(ms)
	}
	if m.shellClick(ms.X, ms.Y) {
		return nil
	}
	// A click in the content takes the focus there.
	m.menuFocus = false
	top := m.top()
	pg := m.page()
	if ms.Y == m.headerY() {
		// The crumbs lead back.
		if ms.X >= m.contentX() && ms.X < m.contentX()+present.Width(m.crumbs(pg)) {
			m.pop()
		}
		return nil
	}
	row := ms.Y - m.bodyTop()
	if row < 0 || row >= m.bodyHeightOf(pg) || ms.X < m.contentX() || ms.X >= m.contentX()+m.fullWidth() {
		return nil
	}
	flow, h := m.layout(pg)
	scroll := top.nav().scroll
	line := scroll + row
	// Rows the orphan rule left empty are drawn under the tail (frame.go compose).
	shown := h - m.orphanRows(pg, scroll, flow, h)
	switch {
	case flow < len(pg.body) && row > shown:
		// The tail starts after the scrolling lines and the blank line under them.
		line = len(pg.body) - pg.tail + row - shown - 1
		if line >= len(pg.body) {
			return nil
		}
	case row >= shown || line >= flow:
		return nil
	}
	if p := pg.pane; p != nil && m.wide() && line >= p.from && (p.to < 0 || line < p.to) {
		paneX, listX := m.contentX()+p.listW+m.fullWidth()-p.listW-p.width, m.contentX()
		if p.left {
			paneX, listX = m.contentX(), m.contentX()+m.fullWidth()-p.listW
		}
		if ms.X >= paneX && ms.X < paneX+p.width {
			// A preview is not a place to choose from; a list beside the focused one is.
			if pc, ok := top.(paneClicker); ok && p.flat {
				return pc.paneClick(m, row)
			}
			return nil
		}
		if ms.X < listX || ms.X >= listX+p.listW {
			return nil
		}
	}
	for i, it := range pg.items {
		if line >= it.start && line < it.end {
			top.nav().to(i)
			// What the click chose is the selection the list keeps from now on.
			m.keepSelection()
			return top.activate(m, i)
		}
	}
	return nil
}

// open pushes a registered screen; an unregistered one does nothing. The root of
// a section switches to that section.
func (m *Model) open(id ScreenID, arg any) {
	if sec, ok := sectionOf[id]; ok {
		m.enter(sec)
		return
	}
	if mk, ok := registry[id]; ok {
		m.push(mk(m, arg))
	}
}

// saveSettings stores the settings and applies the language at once.
func (m *Model) saveSettings() {
	m.loc = m.language()
	m.saveFailed = false
	if m.in.Save != nil {
		if err := m.in.Save(m.settings); err != nil {
			m.saveFailed = true
		}
	}
}

// memoryError is why the answers of this launch will be forgotten; nil when they are kept.
func (m *Model) memoryError() error {
	if m.in.NotSaved == nil {
		return nil
	}
	return m.in.NotSaved()
}

// notSavedLines say on home that answers and settings end with this launch, w cells wide; none
// when they are saved. Without them every launch would ask the same things again and not say why.
func (m *Model) notSavedLines(w int) []string {
	err := m.memoryError()
	if err == nil && !m.saveFailed {
		return nil
	}
	text := m.loc.T(i18n.HomeNotSaved, i18n.Args{"dir": m.in.Env.ShowPath(m.in.Env.StateDir())})
	if !errors.Is(err, store.ErrNewerState) {
		// A memory of a newer version is left alone on purpose: the folder is not the cause.
		text += " " + m.loc.T(i18n.HomeNotSavedCheck)
	}
	out := wrap(text, w)
	for i, l := range out {
		out[i] = m.th.paint(stLook, l)
	}
	return out
}

// Settings returns the settings as they are now (tests).
func (m *Model) Settings() store.Settings { return m.settings }

// Lang returns the interface language as it is now (tests).
func (m *Model) Lang() i18n.Lang { return m.loc.Lang }

func (m *Model) tooSmall() bool { return m.w > 0 && (m.w < minW || m.h < minH) }
