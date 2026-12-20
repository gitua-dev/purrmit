package tui

import (
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/gitua-dev/purrmit/internal/i18n"
	"github.com/gitua-dev/purrmit/internal/present"
	"github.com/gitua-dev/purrmit/internal/sanitize"
)

// brand is the product name in the sidebar. It is a name, not a translatable text.
const brand = "PURRMIT"

// span is the body lines [start, end) of one selectable item.
type span struct{ start, end int }

// hint is one key of the footer ("↑↓ вибір").
type hint struct {
	key  string
	word *i18n.Msg
}

// page is what a screen draws: a title, a scrollable body with selectable items, footer keys;
// the shell around it (sidebar or top menu, header, footer) is drawn by the frame.
type page struct {
	// title is the screen's own crumb of the header when it has no crumb method; right is the
	// note on the right of the header, already styled.
	title string
	right string
	body  []string
	// bgs are the backgrounds of body lines that have their own (a selected row, a callout).
	bgs   map[int]lineBG
	items []span
	keys  []hint
	// tail is the number of last body lines that stay at the bottom of the window when the page
	// is taller than it (the choices of a card); the lines above them scroll.
	tail int
	// pane is the preview drawn to the right of the body in the wide layout.
	pane *pane
	// keepEnter keeps Enter in the footer of a page without items (a text field).
	keepEnter bool
	// heads are the body lines that are a title of the lines under them without a rule (the
	// headings of a check, a card block, help): like a section title, never left alone at the
	// bottom of the window.
	heads map[int]bool
	// onShown, when set, is told which lines of the body [from, to) the window draws.
	onShown func(from, to int)
}

// pane is a non-interactive preview next to the body lines [from, to) (to < 0: down to the
// bottom of the window), on the surface background. The body lines beside it are listW wide.
//
// A flat pane is the other list of a screen with two (the apps and the page of the selected app
// in "2 Застосунки"): no surface, no margin, its lines already scrolled to the window's first row,
// and on the left of the body when left is set.
type pane struct {
	from, to     int
	listW, width int
	lines        []string
	flat, left   bool
}

// add appends lines to the body and returns their span. A line may start with a background
// mark (theme.onLine); it is taken off and kept in bgs.
func (p *page) add(lines ...string) span {
	s := span{start: len(p.body)}
	for _, l := range lines {
		bg, text := splitBG(l)
		if bg != lineBase {
			if p.bgs == nil {
				p.bgs = map[int]lineBG{}
			}
			p.bgs[len(p.body)] = bg
		}
		p.body = append(p.body, text)
	}
	s.end = len(p.body)
	return s
}

// head appends a title of the lines that follow it.
func (p *page) head(line string) {
	if p.heads == nil {
		p.heads = map[int]bool{}
	}
	p.heads[len(p.body)] = true
	p.add(line)
}

// item appends a selectable item.
func (p *page) item(lines ...string) {
	p.items = append(p.items, p.add(lines...))
}

// Footer keys shared by several screens.
var (
	keyArrows  = "↑↓"
	keyEnter   = "Enter"
	keyEsc     = "Esc"
	keySection = "1-5"
)

func (m *Model) page() page {
	top := m.top()
	if top == nil {
		return page{}
	}
	m.keepSelection()
	if m.menuFocus || m.ask {
		// The arrows move the menu or the question: no selection of the page is theirs.
		defer m.blurred()()
	}
	return top.render(m)
}

// blurred draws the selections as ones the arrows do not move until the returned function is
// called.
func (m *Model) blurred() func() {
	old := m.th.blur
	m.th.blur = true
	return func() { m.th.blur = old }
}

// crumber is a screen with its own crumb in the header ("ОГЛЯД › CLAUDE CODE").
type crumber interface{ crumb(m *Model) string }

// crumbs is the path of the open screens, from the section down.
func (m *Model) crumbs(pg page) string {
	var parts []string
	for i, s := range m.stack {
		c, ok := s.(crumber)
		switch {
		case ok:
			parts = append(parts, c.crumb(m))
		case i == len(m.stack)-1 && pg.title != "":
			parts = append(parts, pg.title)
		}
	}
	if len(parts) == 0 {
		parts = append(parts, pg.title)
	}
	return strings.ToUpper(strings.Join(parts, " › "))
}

// header is the line at the top of the page: the crumbs on the left, a note on the right.
func (m *Model) header(pg page) string {
	return m.spread(m.th.paint(stTitle, m.crumbs(pg)), pg.right)
}

// spread puts left and right on one line of the content width; left is cut when both do not fit.
func (m *Model) spread(left, right string) string {
	cw := m.contentWidth()
	rw := ansi.StringWidth(right)
	if rw > 0 {
		left = m.th.truncate(left, max(cw-rw-2, 1))
	}
	gap := cw - ansi.StringWidth(left) - rw
	if gap < 1 {
		return m.th.truncate(left+" "+right, cw)
	}
	return left + strings.Repeat(" ", gap) + right
}

// sectionTitle is a title with a note on the right and a thin rule under it ("ВАРТО ГЛЯНУТИ 4").
func (m *Model) sectionTitle(title, note string) []string {
	return []string{
		m.spread(m.th.paint(stBold, strings.ToUpper(title)), m.th.paint(stDim, note)),
		m.th.rule(m.contentWidth()),
	}
}

func (m *Model) bodyHeight() int { return m.bodyHeightOf(m.page()) }

// bodyHeightOf is the number of body lines a page shows: the window minus the shell above the
// body, the line of marks under it and the footer.
func (m *Model) bodyHeightOf(page) int {
	return max(m.h-m.bodyTop()-2, 1)
}

// minFlow is the least number of scrolling lines a page with a tail keeps; in a window smaller
// than that the tail scrolls with the rest.
const minFlow = 6

// orphanTitle is the number of lines at the bottom of a window that ends before body line end
// and that hold only a section title (the title, or the title and its rule, or a heading of
// pg.heads) whose text is below. The header of a closed group has no text below it:
// it is never an orphan.
func orphanTitle(pg page, end int) int {
	body := pg.body
	title := func(i int) bool {
		s := strings.TrimSpace(ansi.Strip(body[i]))
		return s != "" && !strings.Contains(s, "▸") && !strings.Contains(s, "[+]")
	}
	switch {
	case end >= 2 && isRule(body[end-1]) && title(end-2):
		return 2
	case end < len(body) && isRule(body[end]) && title(end-1):
		return 1
	case end >= 1 && end < len(body) && pg.heads[end-1]:
		return 1
	}
	return 0
}

// orphanRows is the number of rows at the bottom of the scrolling window that orphanTitle keeps
// empty. A page with a tail draws the tail that many rows higher, so no empty band stands between
// the text and the answers (three empty rows above «ЩО ЗРОБИТИ» at 80×24);
// a page without one leaves them empty at the bottom. A title the cursor is on stays: it is what
// the arrows chose.
func (m *Model) orphanRows(pg page, scroll, flow, h int) int {
	end := scroll + h
	if end >= flow || h <= 4 {
		return 0
	}
	cut := orphanTitle(pg, end)
	if c := m.cursorSpan(pg); c.end > end-cut && c.start < end {
		return 0
	}
	return cut
}

// isRule reports a line that is only the thin rule under a section title.
func isRule(line string) bool {
	_, line = splitBG(line)
	s := strings.TrimSpace(ansi.Strip(line))
	return s != "" && strings.Trim(s, "─-") == ""
}

// layout is how a page sits in the window: lines [scroll, scroll+h) of its first flow lines,
// and under them, after a blank line, the tail. A page without a tail, or one that fits, has
// flow == len(body) and the whole window for it.
func (m *Model) layout(pg page) (flow, h int) {
	bodyH := m.bodyHeightOf(pg)
	if pg.tail > 0 && len(pg.body) > bodyH && bodyH-pg.tail-1 >= minFlow {
		flow = len(pg.body) - pg.tail
		for flow > 0 && pg.body[flow-1] == "" {
			// The blank line between the two is drawn by the frame.
			flow--
		}
		return flow, bodyH - pg.tail - 1
	}
	return len(pg.body), bodyH
}

// shown reports that a part of the item is in the window.
func shown(it span, scroll, flow, h int) bool {
	return it.start >= flow || (it.end > scroll && it.start < scroll+h)
}

// footer is the line of keys. When they do not fit, the gaps narrow first, then the keys that
// are not the way out are left out from the right, whole, not cut in the middle: help and quit
// stay on every width (at 80 columns the line ended after "/ пошук").
func (m *Model) footer(keys []hint) string {
	width := func(keys []hint, gap int) int {
		w := 2
		for i, k := range keys {
			if i > 0 {
				w += gap
			}
			w += present.Width(k.key + " " + m.loc.T(k.word))
		}
		return w
	}
	gap := 3
	if width(keys, gap) > m.w-1 {
		gap = 2
	}
	keys = slices.Clone(keys)
	for width(keys, gap) > m.w-1 {
		drop := -1
		for i := len(keys) - 1; i > 0; i-- {
			if keys[i].key != "?" && keys[i].key != "q" {
				drop = i
				break
			}
		}
		if drop < 0 {
			break
		}
		keys = slices.Delete(keys, drop, drop+1)
	}
	out, w := "  ", 2
	for i, k := range keys {
		text := k.key + " " + m.loc.T(k.word)
		sep := ""
		if i > 0 {
			sep = strings.Repeat(" ", gap)
		}
		if w+len(sep)+present.Width(text) > m.w-1 {
			break
		}
		out += sep + m.th.paint(stKey, k.key) + " " + m.th.paint(stDim, m.loc.T(k.word))
		w += len(sep) + present.Width(text)
	}
	return out
}

// View draws the interface.
func (m *Model) View() tea.View {
	v := tea.NewView(m.frame())
	v.AltScreen = true
	v.MouseMode = tea.MouseModeCellMotion
	v.WindowTitle = "purrmit"
	return v
}

// piece is a part of one window line: a text drawn into width cells on a background.
type piece struct {
	text  string
	width int
	bg    lineBG
}

// frame is the whole screen as text, exactly h lines of exactly w cells.
func (m *Model) frame() string {
	switch {
	case m.w == 0 || m.h == 0:
		return ""
	case m.tooSmall():
		rows := make([][]piece, m.h)
		for i, l := range wrap(m.loc.T(i18n.TUITooSmall), m.w-2) {
			if i < m.h {
				rows[i] = []piece{{" ", 1, lineBase}, {l, m.w - 2, lineBase}, {" ", 1, lineBase}}
			}
		}
		return m.finish(rows, nil)
	case !m.loaded:
		if m.showScan {
			return m.compose(m.scanPage(), 0)
		}
		return ""
	}
	return m.compose(m.page(), m.top().nav().scroll)
}

// compose lays a page into the window inside the shell.
func (m *Model) compose(pg page, scroll int) string {
	cw := m.fullWidth()
	rows := make([][]piece, m.h)
	rows[m.headerY()] = []piece{{m.header(pg), cw, lineBase}}
	top := m.bodyTop()
	bodyH := m.bodyHeightOf(pg)
	flow, h := m.layout(pg)
	if pg.pane != nil && !pg.pane.flat {
		pg.pane = fitPane(*pg.pane, scroll, h, m.th.paint(stDim, "…"))
	}
	// A section title whose text is all below the window is not left at its bottom: it would
	// read as an empty section. The "↓" says that more follows.
	cut := m.orphanRows(pg, scroll, flow, h)
	if pg.onShown != nil {
		pg.onShown(scroll, min(scroll+h-cut, flow))
	}
	for i := 0; i < h-cut; i++ {
		rows[top+i] = m.bodyRow(pg, scroll+i, i, scroll+i < flow)
	}
	for i := h - cut; i < h; i++ {
		rows[top+i] = []piece{{"", cw, lineBase}}
	}
	// The page goes on below the window.
	below := ""
	if scroll+h < flow {
		below = m.th.paint(stKey, "↓")
	}
	if flow < len(pg.body) {
		// The tail under the scrolling lines; the mark stands between the two. Rows the orphan
		// rule left empty go under the tail.
		at := top + h - cut
		rows[at] = []piece{{m.spread("", below), cw, lineBase}}
		for k := range pg.tail {
			rows[at+1+k] = m.bodyRow(pg, len(pg.body)-pg.tail+k, h-cut+1+k, true)
		}
		for y := at + 1 + pg.tail; y <= top+h+pg.tail; y++ {
			rows[y] = []piece{{"", cw, lineBase}}
		}
		below = ""
	}
	keys := liveKeys(pg, bodyH)
	if flow < len(pg.body) && flow > h {
		// The text above the answers scrolls: say how, next to the arrows that choose.
		keys = append(keys[:1:1], append([]hint{{"PgDn", i18n.KeyScroll}}, keys[1:]...)...)
	}
	switch {
	case m.ask && m.loaded:
		keys = []hint{{keyArrows, i18n.KeySelect}, {keyEnter, i18n.KeyConfirm}}
	case m.menuFocus && m.loaded:
		keys = m.menuKeys()
	}
	left := ""
	if m.flash != nil {
		left = m.th.paint(stOK, m.flash(m.loc))
	}
	if left != "" || below != "" {
		rows[m.h-2] = []piece{{m.spread(left, below), cw, lineBase}}
	}
	return m.finish(rows, keys)
}

// fitPane keeps a preview inside the rows the window gives it. It starts at the first row of the
// window when the lines it stands next to begin above it: the list scrolls, the preview of the
// selected entry does not (after PgDn its name and kind must not go up
// with the list). When its lines do not fit, the middle is cut and its last line (what Enter
// does) stays, after a line with "…" that says the text goes on in the card, so a cut never ends
// on half a sentence without a sign and never falls under the window.
func fitPane(p pane, scroll, h int, cut string) *pane {
	p.from = max(p.from, scroll)
	end := scroll + h
	if p.to >= 0 && p.to < end {
		end = p.to
	}
	room := end - p.from - 1 // the empty line above the preview
	if room <= 0 || len(p.lines) <= room {
		return &p
	}
	last := p.lines[len(p.lines)-1]
	keep := max(room-2, 0)
	// No step of a trail is left as a bare head or connector at the cut.
	for keep > 0 {
		l := strings.TrimSpace(ansi.Strip(p.lines[keep-1]))
		if l != "" && l != "│" && !strings.HasPrefix(l, "■") {
			break
		}
		keep--
	}
	p.lines = append(append(slices.Clip(p.lines[:keep]), cut), last)
	if len(p.lines) > room {
		p.lines = p.lines[len(p.lines)-room:]
	}
	return &p
}

// bodyRow is the window line of body line j, row i of the body: the line, and next to it the line
// of the pane.
func (m *Model) bodyRow(pg page, j, i int, has bool) []piece {
	line, bg := "", lineBase
	if has && j >= 0 && j < len(pg.body) {
		line, bg = pg.body[j], pg.bgs[j]
	}
	if p := pg.pane; p != nil && m.wide() && j >= p.from && (p.to < 0 || j < p.to) {
		text, pbg := "", lineSurf
		// One empty painted line above the preview; the rows of the pane below
		// its last line stay empty too.
		k := j - p.from - 1
		if p.flat {
			k, pbg = i, lineBase
		}
		if k >= 0 && k < len(p.lines) {
			lbg, l := splitBG(p.lines[k])
			if lbg != lineBase {
				pbg = lbg
			}
			text = l
			if !p.flat {
				text = "  " + l
			}
		}
		gap := piece{"", m.fullWidth() - p.listW - p.width, lineBase}
		if p.left {
			return []piece{{text, p.width, pbg}, gap, {line, p.listW, bg}}
		}
		return []piece{{line, p.listW, bg}, gap, {text, p.width, pbg}}
	}
	return []piece{{line, m.fullWidth(), bg}}
}

// cursorSpan is the body lines of the selected item of the top screen; empty when none.
func (m *Model) cursorSpan(pg page) span {
	top := m.top()
	if top == nil || !m.loaded {
		return span{}
	}
	if c := top.nav().cursor; c >= 0 && c < len(pg.items) {
		return pg.items[c]
	}
	return span{}
}

// liveKeys drops the footer keys that would do nothing on the page: Enter
// and the arrows without anything to choose, the arrows also stay when the page scrolls.
func liveKeys(pg page, bodyH int) []hint {
	out := make([]hint, 0, len(pg.keys))
	for _, k := range pg.keys {
		switch {
		case k.key == keyEnter && len(pg.items) == 0 && !pg.keepEnter:
			continue
		case k.key == keyArrows && len(pg.items) < 2 && len(pg.body) <= bodyH:
			continue
		}
		out = append(out, k)
	}
	return out
}

// finish puts the shell around the content rows (the sidebar or the top menu, the margins, the
// footer), paints every piece, lays the open question over the screen and, in ASCII mode, swaps
// the remaining non-ASCII chrome. keys nil draws no shell (the "too small" message).
func (m *Model) finish(rows [][]piece, keys []hint) string {
	out := make([]string, m.h)
	for y := range out {
		var line []piece
		switch {
		case keys == nil:
			line = rows[y]
			if line == nil {
				line = []piece{{"", m.w, lineBase}}
			}
		case y == m.h-1:
			line = []piece{{m.footer(keys), m.w, lineSide}}
		case !m.wide() && y == 0:
			line = []piece{{m.menuBar(), m.w, lineSide}}
		default:
			content := rows[y]
			if content == nil {
				content = []piece{{"", m.fullWidth(), lineBase}}
			}
			if m.wide() {
				line = append(m.sidebarRow(y), piece{"", sideGap, lineBase})
				line = append(line, content...)
				line = append(line, piece{"", sideRight, lineBase})
			} else {
				line = append([]piece{{"", 1, lineBase}}, content...)
				line = append(line, piece{"", 1, lineBase})
			}
		}
		var b strings.Builder
		for _, p := range line {
			b.WriteString(m.th.fill(p.text, p.width, bgColor(p.bg, lineScreen)))
		}
		out[y] = b.String()
	}
	if m.ask && m.loaded && !m.tooSmall() {
		m.overlayQuestion(out)
	}
	s := strings.Join(out, "\n")
	if m.th.ascii {
		s = asciiMap.Replace(s)
	}
	return sanitize.Frame(s, keepInFrame)
}

// keepInFrame decides which escape sequences stay in a frame; a test replaces it to see every
// sequence the frame is made with.
var keepInFrame = ownSequence

// ownSequence reports the escape sequences a frame may carry: the colours and styles the theme
// writes (themeOwns) and the links of the sidebar. Every other sequence, and every control or invisible
// character, is taken out of the frame before it is drawn (sanitize.Frame), whatever text it
// came with.
func ownSequence(seq string) bool {
	if themeOwns(seq) {
		return true
	}
	target, ok := sanitize.LinkTarget(seq)
	return ok && (target == "" || target == linkChannel || target == linkReleases)
}

// wrap breaks a text into lines of at most width cells; explicit line breaks are kept.
func wrap(s string, width int) []string {
	if width < 1 {
		width = 1
	}
	return strings.Split(ansi.Wrap(s, width, ""), "\n")
}

// indent prefixes every line.
func indent(prefix string, lines []string) []string {
	out := make([]string, len(lines))
	for i, l := range lines {
		out[i] = prefix + l
	}
	return out
}

// sideBySide joins two blocks of lines column by column; the left block is padded to leftW.
func (m *Model) sideBySide(left []string, leftW int, right []string) []string {
	n := max(len(left), len(right))
	out := make([]string, n)
	for i := range n {
		l, r := "", ""
		if i < len(left) {
			l = left[i]
		}
		if i < len(right) {
			r = right[i]
		}
		out[i] = m.th.pad(l, leftW) + r
	}
	return out
}
