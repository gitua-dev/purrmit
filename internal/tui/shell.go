package tui

import (
	"strconv"
	"strings"

	"charm.land/lipgloss/v2"

	"github.com/gitua-dev/purrmit/internal/clients"
	"github.com/gitua-dev/purrmit/internal/i18n"
	"github.com/gitua-dev/purrmit/internal/present"
	"github.com/gitua-dev/purrmit/internal/verdict"
)

// The shell: in a wide window a sidebar with
// the brand and the menu of the five sections; in a narrow one a menu line on top. The GitUA cat
// was dropped.
// The footer bar is the last line. Pages are drawn inside it and never know about it, except
// through contentWidth.

// Layout thresholds: the sidebar and the panes from wideW columns,
// below minW×minH only a message is drawn.
const (
	minW, minH = 60, 16
	wideW      = 112
	sideW      = 22
	// sideGap is the space between the sidebar and the page, sideRight the margin on the right.
	sideGap, sideRight = 3, 2
	// narrowNames is the width from which the top menu names every section.
	narrowNames = 80
)

// The five sections, the roots of the stack.
const (
	secOverview = iota
	secApps
	secCheck
	secSettings
	secHelp
	numSections
)

var sectionNames = [numSections]*i18n.Msg{i18n.MenuOverview, i18n.MenuApps, i18n.MenuCheck, i18n.MenuSettings, i18n.MenuHelp}

// sectionOf maps the screens that are section roots to their section.
var sectionOf = map[ScreenID]int{
	ScreenHome: secOverview, ScreenApps: secApps, ScreenLink: secCheck, ScreenSettings: secSettings, ScreenHelp: secHelp,
}

func (m *Model) wide() bool { return m.w >= wideW }

// fullWidth is the width of the page: the window minus the sidebar or the margins.
func (m *Model) fullWidth() int {
	if m.wide() {
		return max(m.w-sideW-sideGap-sideRight, 1)
	}
	return max(m.w-2, 1)
}

// contentWidth is the width every screen draws to: the page, or the column of a list that has a
// pane next to it while that list is drawn (column).
func (m *Model) contentWidth() int {
	if m.colW > 0 {
		return m.colW
	}
	return m.fullWidth()
}

// column makes the screens draw w cells wide until the returned function is called.
func (m *Model) column(w int) func() {
	old := m.colW
	m.colW = max(w, 1)
	return func() { m.colW = old }
}

// contentX is the window column where the page starts.
func (m *Model) contentX() int {
	if m.wide() {
		return sideW + sideGap
	}
	return 1
}

// headerY is the row of the header; bodyTop the first row of the body.
func (m *Model) headerY() int { return 1 }

func (m *Model) bodyTop() int {
	if m.wide() {
		return 3
	}
	return 2
}

// split is the widths of a list and of the preview pane next to it, in the page width.
func (m *Model) split() (listW, paneW int) {
	cw := m.fullWidth()
	paneW = clamp(cw*2/5, 30, 44)
	return cw - paneW - 3, paneW
}

// enter switches to a section and puts the focus into its content (a digit, a click on the menu,
// "," and "?").
func (m *Model) enter(sec int) {
	m.switchTo(sec)
	m.menuFocus = false
}

// switchTo replaces the stack with the root of a section (digits 1 to 5, a click on the menu, ↑↓
// in the menu).
func (m *Model) switchTo(sec int) {
	if sec < 0 || sec >= numSections || m.roots[sec] == nil {
		return
	}
	m.section = sec
	m.stack = []screen{m.roots[sec]}
	if l, ok := m.roots[sec].(*linkScreen); ok {
		// The field waits for a letter, a paste or Enter: until then the digits keep switching
		// sections, so "3" never traps the keyboard.
		l.focus = false
	}
}

// menuRow is the sidebar row of a section (no empty row between 3 and 4).
func menuRow(sec int) int { return 5 + sec }

// Links of the sidebar: the channel under the brand, the releases
// under the version.
const (
	linkChannel  = "https://t.me/git_ua"
	linkReleases = "https://github.com/gitua-dev/purrmit/releases"
)

// menuFocused reports that the arrows move along the menu now.
func (m *Model) menuFocused() bool { return m.menuFocus && m.loaded && !m.ask }

// menuKeys are the footer of the focused menu.
func (m *Model) menuKeys() []hint {
	if m.wide() {
		return []hint{{keyArrows, i18n.KeySection}, {"→ " + keyEnter, i18n.KeyToContent}, {keyEsc, i18n.KeyBackToContent}, {"q", i18n.KeyQuit}}
	}
	return []hint{{"←→", i18n.KeySection}, {"↓ " + keyEnter, i18n.KeyToContent}, {"q", i18n.KeyQuit}}
}

// version is the build's version as the sidebar shows it: without the "+commit" part.
func (m *Model) version() string {
	v, _, _ := strings.Cut(m.in.Version, "+")
	return v
}

// checkedAt is when the scan on screen was made, on one line; "" before it is done.
func (m *Model) checkedAt() string {
	if m.scannedAt.IsZero() || m.in.Env == nil {
		return ""
	}
	return present.CheckedAt(m.loc, m.scannedAt, m.in.Env.Now())
}

// checkedAtLines is checkedAt for the sidebar: the day and the time on two lines when the scan
// was made on another day.
func (m *Model) checkedAtLines() []string {
	if m.scannedAt.IsZero() || m.in.Env == nil {
		return nil
	}
	return present.CheckedAtLines(m.loc, m.scannedAt, m.in.Env.Now())
}

// sidebarBottom is the block at the bottom of the sidebar, top to bottom: the scan time (two lines
// for a scan of another day), the network, the computer label, the version. In a
// short window the items that do not fit below the menu (with one empty row between) are
// dropped, the version first: the time goes last, its two lines as one item (and its one-line
// form when only one row is left). The version links to the releases.
func (m *Model) sidebarBottom() []string {
	th := m.th
	type item struct {
		lines []string
		url   string
	}
	var items []item
	if t := m.checkedAtLines(); len(t) > 0 {
		items = append(items, item{lines: t})
	}
	computer := i18n.SidebarThisComputer
	if m.in.Demo {
		computer = i18n.SidebarDemoComputer
	}
	items = append(items, item{lines: []string{m.network()}}, item{lines: []string{m.loc.T(computer)}})
	if v := m.version(); v != "" {
		items = append(items, item{lines: []string{v}, url: linkReleases})
	}
	room := max(m.h-3-(menuRow(secHelp)+2)+1, 0)
	count := func() int {
		n := 0
		for _, it := range items {
			n += len(it.lines)
		}
		return n
	}
	for len(items) > 1 && count() > room {
		items = items[:len(items)-1]
	}
	if count() > room && len(items) == 1 && room == 1 && len(items[0].lines) > 1 {
		items[0].lines = []string{m.checkedAt()}
	}
	if count() > room {
		items = nil
	}
	var out []string
	for _, it := range items {
		for _, l := range it.lines {
			s := th.paint(stDim, th.truncate(l, sideW-3))
			if it.url != "" {
				s = th.link(it.url, s)
			}
			out = append(out, s)
		}
	}
	return out
}

// brandMark is the mark and the name: "◢●●◣ PURRMIT", two glyphs in brand blue and two in brand
// yellow; only the name in ASCII.
func (m *Model) brandMark() string {
	th := m.th
	if th.ascii {
		return th.paint(stBold, brand)
	}
	return th.paint(stBrandB, "◢●") + th.paint(stBrandY, "●◣") + " " + th.paint(stBold, brand)
}

// sidebarRow is row y of the sidebar: sideW cells.
func (m *Model) sidebarRow(y int) []piece {
	th := m.th
	inner := sideW - 1
	end := piece{"", 1, lineSide}
	if !th.rich {
		end.text = th.paint(stDim, "│")
	}
	text := ""
	bottom := m.sidebarBottom()
	switch {
	case y == 1:
		text = "  " + m.brandMark()
	case y == 2:
		text = "  " + th.link(linkChannel, th.paint(stDim, m.loc.T(i18n.SidebarProject)))
	case y > m.h-3-len(bottom) && y <= m.h-3:
		text = "  " + bottom[y-(m.h-2-len(bottom))]
	}
	for sec := range numSections {
		if y != menuRow(sec) {
			continue
		}
		digit, name := strconv.Itoa(sec+1), m.loc.T(sectionNames[sec])
		if sec != m.section || !m.loaded {
			text = "   " + th.paint(stDim, digit) + " " + th.paint(stDim, name)
			break
		}
		// The active section: the blue bar on the selection while the menu has the focus, a grey
		// bar and the bold name while the content has it.
		th.blur = !m.menuFocused()
		active := th.paint(stKey, digit) + " " + th.paint(stBold, name)
		if th.rich && !th.blur {
			return []piece{{"", 1, lineSide}, {th.markerPainted() + " " + active, inner - 1, lineSel}, end}
		}
		text = " " + th.markerPainted() + " " + active
	}
	return []piece{{text, inner, lineSide}, end}
}

// menuItem is the place of a section in the top menu.
type menuItem struct{ x0, x1 int }

// menuItems are the places of the sections in the top menu, after the brand.
func (m *Model) menuItems() [numSections]menuItem {
	var out [numSections]menuItem
	x := 1 + present.Width(m.plainBrand()) + 3
	for sec := range numSections {
		w := present.Width(m.menuText(sec))
		out[sec] = menuItem{x, x + w}
		x += w
	}
	return out
}

// menuText is a section in the top menu: " 1 Огляд ", or " 2 " when the window is too narrow
// to name every section.
func (m *Model) menuText(sec int) string {
	digit := strconv.Itoa(sec + 1)
	if m.w >= narrowNames || sec == m.section {
		return " " + digit + " " + m.loc.T(sectionNames[sec]) + " "
	}
	return " " + digit + " "
}

func (m *Model) plainBrand() string {
	if m.th.ascii {
		return brand
	}
	return "◢●●◣ " + brand
}

// menuBar is the top line of the narrow layout: the brand and the five sections (below
// narrowNames columns the digits and only the name of the active one).
func (m *Model) menuBar() string {
	th := m.th
	var b strings.Builder
	b.WriteString(" " + m.brandMark())
	x := 1 + present.Width(m.plainBrand())
	th.blur = !m.menuFocused()
	for sec, it := range m.menuItems() {
		b.WriteString(strings.Repeat(" ", max(it.x0-x, 0)))
		text := m.menuText(sec)
		digit, name, _ := strings.Cut(strings.TrimPrefix(text, " "), " ")
		switch {
		case sec == m.section && m.loaded && th.rich && !th.blur:
			// The focused menu: the bar on the selection colour (it draws a line under the
			// item; the bar keeps one sign of the focus everywhere and the content in its place).
			sel := lipgloss.NewStyle().Background(colSelBG)
			b.WriteString(sel.Foreground(colBlue).Render(th.marker()) + sel.Foreground(colText).Bold(true).Render(strings.TrimPrefix(text, " ")))
		case sec == m.section && m.loaded:
			b.WriteString(th.markerPainted() + th.paint(stKey, digit) + " " + th.paint(stBold, name))
		default:
			b.WriteString(" " + th.paint(stDim, digit) + " " + th.paint(stDim, name))
		}
		x = it.x1
	}
	return b.String()
}

// shellClick handles a click on the sidebar or the top menu; ok is false for a click elsewhere.
func (m *Model) shellClick(x, y int) (ok bool) {
	if m.wide() {
		if x >= sideW {
			return false
		}
		for sec := range numSections {
			if y == menuRow(sec) {
				m.enter(sec)
			}
		}
		return true
	}
	if y != 0 {
		return false
	}
	for sec, it := range m.menuItems() {
		if x >= it.x0 && x < it.x1 {
			m.enter(sec)
		}
	}
	return true
}

// counts is the right side of the header of a list of apps: "14 розширень · 5 застосунків". In
// one column, where no sidebar shows them, the network state and the scan time follow:
// the network state goes first and then the counts when they do not fit next to the title
// of room cells.
func (m *Model) counts(apps []int, room int) string {
	shown := make([]clients.AppResult, 0, len(apps))
	for _, i := range apps {
		shown = append(shown, m.inv.Apps[i])
	}
	total := verdict.Things(shown)
	counts := present.ExtensionCount(m.loc, total, present.ListPart(shown)) + present.Sep + present.Apps(m.loc, len(apps))
	if m.wide() {
		return counts
	}
	// What does not fit goes in this order: the scan time, then the counts (the greeting says
	// them too). The network state stays: whether purrmit talks to the internet matters more.
	parts := []string{counts, m.network(), m.checkedAt()}
	for _, drop := range []int{-1, 2, 0} {
		if drop >= 0 {
			parts[drop] = ""
		}
		var keep []string
		for _, p := range parts {
			if p != "" {
				keep = append(keep, p)
			}
		}
		if s := strings.Join(keep, present.Sep); present.Width(s) <= room || drop == 0 {
			return s
		}
	}
	return m.network()
}
