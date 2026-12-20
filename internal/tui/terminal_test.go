package tui_test

import (
	"bytes"
	"fmt"
	"io"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
	"unicode/utf8"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/gitua-dev/purrmit/internal/env/envtest"
	"github.com/gitua-dev/purrmit/internal/tui"
)

// What reaches the terminal: the frame string is not what the
// terminal shows, the Bubble Tea renderer diffs frames and writes erase and repeat sequences. These
// tests run the real program, replay every byte it writes on a small terminal emulator and look
// at the cells. The emulator does back colour erase, as xterm, tmux and Windows Terminal do, and
// the renderer assumes.

// vtCell is one cell of the emulated screen: its text and the SGR of its colours ("" = the
// terminal's default).
type vtCell struct {
	text   string
	fg, bg string
}

// vt is a minimal xterm: printing with pending wrap, CR, LF, cursor moves, SGR colours, erase in
// line and display, erase and repeat characters, scroll regions. Any other sequence that would
// change the screen fails the test, so nothing is replayed wrong in silence.
type vt struct {
	t            *testing.T
	w, h         int
	cells        [][]vtCell
	x, y         int
	wrap         bool
	fg, bg       string
	top, bottom  int
	last         vtCell
	lastPrintedX int
	insert       bool // IRM: a printed character pushes the rest of the line right
	// onlcr: a newline also returns the carriage, as a terminal device does with ONLCR. The
	// renderer counts on it everywhere but on Windows, where it moves the column itself.
	onlcr bool
}

func newVT(t *testing.T, w, h int) *vt {
	v := &vt{t: t, w: w, h: h, bottom: h - 1, onlcr: runtime.GOOS != "windows"}
	v.cells = make([][]vtCell, h)
	for y := range v.cells {
		v.cells[y] = v.blankRow("")
	}
	return v
}

func (v *vt) blankRow(bg string) []vtCell {
	row := make([]vtCell, v.w)
	for x := range row {
		row[x] = vtCell{text: " ", bg: bg}
	}
	return row
}

func (v *vt) erase(y, from, to int) {
	for x := max(from, 0); x < min(to, v.w); x++ {
		v.cells[y][x] = vtCell{text: " ", bg: v.bg}
	}
}

func (v *vt) lineFeed() {
	if v.y == v.bottom {
		copy(v.cells[v.top:v.bottom], v.cells[v.top+1:v.bottom+1])
		v.cells[v.bottom] = v.blankRow(v.bg)
		return
	}
	v.y = min(v.y+1, v.h-1)
}

func (v *vt) print(s string) {
	w := ansi.StringWidth(s)
	if w == 0 {
		// A combining mark joins the cell before it.
		if v.lastPrintedX >= 0 && v.lastPrintedX < v.w {
			v.cells[v.y][v.lastPrintedX].text += s
		}
		return
	}
	if v.wrap {
		v.x, v.wrap = 0, false
		v.lineFeed()
	}
	if v.insert {
		row := v.cells[v.y]
		k := min(w, v.w-v.x)
		copy(row[v.x+k:], row[v.x:v.w-k])
	}
	c := vtCell{text: s, fg: v.fg, bg: v.bg}
	v.cells[v.y][v.x] = c
	for k := 1; k < w && v.x+k < v.w; k++ {
		v.cells[v.y][v.x+k] = vtCell{fg: v.fg, bg: v.bg}
	}
	v.last, v.lastPrintedX = c, v.x
	if v.x+w >= v.w {
		v.x, v.wrap = v.w-1, true
	} else {
		v.x += w
	}
}

// sgr applies one SGR sequence to the pen.
func (v *vt) sgr(params string) {
	ps := strings.FieldsFunc(params, func(r rune) bool { return r == ';' || r == ':' })
	if len(ps) == 0 {
		v.fg, v.bg = "", ""
		return
	}
	for k := 0; k < len(ps); k++ {
		n, _ := strconv.Atoi(ps[k])
		switch {
		case n == 0:
			v.fg, v.bg = "", ""
		case n == 39:
			v.fg = ""
		case n == 49:
			v.bg = ""
		case n >= 30 && n <= 37, n >= 90 && n <= 97:
			v.fg = ps[k]
		case n >= 40 && n <= 47, n >= 100 && n <= 107:
			v.bg = ps[k]
		case n == 38 || n == 48:
			end := k + 3
			if k+1 < len(ps) && ps[k+1] == "2" {
				end = k + 5
			}
			end = min(end, len(ps))
			if n == 38 {
				v.fg = strings.Join(ps[k:end], ";")
			} else {
				v.bg = strings.Join(ps[k:end], ";")
			}
			k = end - 1
		}
	}
}

func arg(ps []int, i, def int) int {
	if i < len(ps) && ps[i] > 0 {
		return ps[i]
	}
	return def
}

func (v *vt) csi(private byte, params string, final byte) {
	if final == 'm' && private == 0 {
		v.sgr(params)
		return
	}
	if private != 0 {
		return // modes, queries and keyboard flags: nothing on the screen
	}
	var ps []int
	for _, p := range strings.Split(params, ";") {
		n, _ := strconv.Atoi(p)
		ps = append(ps, n)
	}
	n := arg(ps, 0, 1)
	switch final {
	case 'h', 'l':
		if params == "4" {
			v.insert = final == 'h'
		}
	case 'H', 'f':
		v.y, v.x = min(arg(ps, 0, 1), v.h)-1, min(arg(ps, 1, 1), v.w)-1
	case '`', 'G':
		v.x = min(n, v.w) - 1
	case 'd':
		v.y = min(n, v.h) - 1
	case 'A':
		v.y = max(v.y-n, 0)
	case 'B':
		v.y = min(v.y+n, v.h-1)
	case 'C':
		v.x = min(v.x+n, v.w-1)
	case 'D':
		v.x = max(v.x-n, 0)
	case 'E':
		v.x, v.y = 0, min(v.y+n, v.h-1)
	case 'F':
		v.x, v.y = 0, max(v.y-n, 0)
	case 'K':
		switch arg(ps, 0, 0) {
		case 0:
			v.erase(v.y, v.x, v.w)
		case 1:
			v.erase(v.y, 0, v.x+1)
		case 2:
			v.erase(v.y, 0, v.w)
		}
	case 'X':
		v.erase(v.y, v.x, v.x+n)
	case 'J':
		switch arg(ps, 0, 0) {
		case 0:
			v.erase(v.y, v.x, v.w)
			for y := v.y + 1; y < v.h; y++ {
				v.erase(y, 0, v.w)
			}
		case 1:
			for y := 0; y < v.y; y++ {
				v.erase(y, 0, v.w)
			}
			v.erase(v.y, 0, v.x+1)
		case 2, 3:
			for y := 0; y < v.h; y++ {
				v.erase(y, 0, v.w)
			}
		}
	case 'P', '@':
		row := v.cells[v.y]
		n = min(n, v.w-v.x)
		if final == 'P' {
			copy(row[v.x:], row[v.x+n:])
			v.erase(v.y, v.w-n, v.w)
		} else {
			copy(row[v.x+n:], row[v.x:v.w-n])
			v.erase(v.y, v.x, v.x+n)
		}
	case 'b':
		for range n {
			v.print(v.last.text)
		}
	case 'r':
		v.top, v.bottom = arg(ps, 0, 1)-1, min(arg(ps, 1, v.h), v.h)-1
		v.x, v.y = 0, 0
	case 'S', 'T', 'L', 'M':
		top := v.top
		if final == 'L' || final == 'M' {
			top = v.y
		}
		for range n {
			if final == 'S' || final == 'M' {
				copy(v.cells[top:v.bottom], v.cells[top+1:v.bottom+1])
				v.cells[v.bottom] = v.blankRow(v.bg)
			} else {
				copy(v.cells[top+1:v.bottom+1], v.cells[top:v.bottom])
				v.cells[top] = v.blankRow(v.bg)
			}
		}
	default:
		v.t.Fatalf("the emulator does not know CSI %q%c", params, final)
	}
	v.wrap = false
}

// write replays bytes the program wrote.
func (v *vt) write(b []byte) {
	for i := 0; i < len(b); {
		switch c := b[i]; {
		case c == 0x1b && i+1 < len(b) && b[i+1] == '[':
			j := i + 2
			var private byte
			if j < len(b) && strings.IndexByte("?<=>", b[j]) >= 0 {
				private = b[j]
				j++
			}
			start := j
			for j < len(b) && (b[j] < 0x40 || b[j] > 0x7e) {
				j++
			}
			if j >= len(b) {
				return
			}
			params := string(b[start:j])
			if k := strings.IndexAny(params, " $\"'!"); k >= 0 {
				private = params[k] // an intermediate byte: a query or a mode report
				params = params[:k]
			}
			v.csi(private, params, b[j])
			i = j + 1
		case c == 0x1b && i+1 < len(b) && (b[i+1] == ']' || b[i+1] == 'P' || b[i+1] == '_'):
			// OSC, DCS, APC: up to BEL or ST.
			j := i + 2
			for j < len(b) && b[j] != 0x07 && (b[j] != 0x1b || j+1 >= len(b) || b[j+1] != '\\') {
				j++
			}
			if j < len(b) && b[j] == 0x1b {
				j++
			}
			i = j + 1
		case c == 0x1b:
			i += 2 // ESC 7, ESC 8, ESC = and the like: nothing on the screen here
		case c == '\r':
			v.x, v.wrap = 0, false
			i++
		case c == '\n':
			if v.onlcr {
				v.x = 0
			}
			v.lineFeed()
			v.wrap = false
			i++
		case c == '\b':
			v.x = max(v.x-1, 0)
			i++
		case c < 0x20 || c == 0x7f:
			i++
		default:
			r, size := utf8.DecodeRune(b[i:])
			v.print(string(r))
			i += size
		}
	}
}

func (v *vt) text() string {
	var out []string
	for _, row := range v.cells {
		var b strings.Builder
		for _, c := range row {
			b.WriteString(c.text)
		}
		out = append(out, strings.TrimRight(b.String(), " "))
	}
	return strings.Join(out, "\n")
}

// unpainted counts the cells that show the terminal's default background, and names the first.
func (v *vt) unpainted() (int, string) {
	n, first := 0, ""
	for y, row := range v.cells {
		for x, c := range row {
			if c.bg == "" {
				if n == 0 {
					first = fmt.Sprintf("line %d, column %d", y, x)
				}
				n++
			}
		}
	}
	return n, first
}

// lockedBuffer is the program's output, read while it is written.
type lockedBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *lockedBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *lockedBuffer) Bytes() []byte {
	b.mu.Lock()
	defer b.mu.Unlock()
	return append([]byte(nil), b.buf.Bytes()...)
}

// live runs the program on a terminal of the given size and colour profile.
type live struct {
	t      *testing.T
	w, h   int
	out    *lockedBuffer
	typing *io.PipeWriter
	done   chan struct{}
}

func runLive(t *testing.T, in tui.Input, w, h int, env ...string) *live {
	t.Helper()
	pr, pw := io.Pipe()
	l := &live{t: t, w: w, h: h, out: &lockedBuffer{}, typing: pw, done: make(chan struct{})}
	p := tea.NewProgram(tui.New(in),
		tea.WithInput(pr), tea.WithOutput(l.out), tea.WithWindowSize(w, h), tea.WithoutSignals(),
		tea.WithEnvironment(append([]string{"TTY_FORCE=1", "TERM=xterm-256color"}, env...)))
	go func() {
		_, _ = p.Run()
		close(l.done)
	}()
	t.Cleanup(func() {
		p.Quit()
		_ = pw.Close()
		<-l.done
	})
	return l
}

// screen replays everything written so far.
func (l *live) screen() *vt {
	v := newVT(l.t, l.w, l.h)
	v.write(l.out.Bytes())
	return v
}

// waitFor waits until the screen shows the text, then a little longer for the frame to settle.
func (l *live) waitFor(text string) *vt {
	l.t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for {
		v := l.screen()
		if strings.Contains(v.text(), text) {
			time.Sleep(150 * time.Millisecond)
			return l.screen()
		}
		if time.Now().After(deadline) {
			l.t.Fatalf("%d×%d: the screen never showed %q:\n%s", l.w, l.h, text, v.text())
		}
		time.Sleep(20 * time.Millisecond)
	}
}

func (l *live) send(keys string) {
	time.Sleep(100 * time.Millisecond)
	_, _ = l.typing.Write([]byte(keys))
}

// liveSteps is the walk of a live run: the first-run question answered with Enter, home,
// a card on both tabs, the apps section and its right pane, settings, help and the menu.
var liveSteps = []struct{ keys, want string }{
	{"", "Перевіряти пакети онлайн"},
	{"\r", "ВАРТО ГЛЯНУТИ"},
	{"\r", "Суть"},
	{"\t", "Джерело"},
	{"2", "ЗАСТОСУНКИ"},
	{"\x1b[C", "Скіли"},
	{"4", "НАЛАШТУВАННЯ"},
	{"5", "ДОВІДКА"},
	{"\x1b[D", "до вмісту"},
}

// The two links of the sidebar, as the program writes them.
var (
	linkChannel  = []byte("\x1b]8;;https://t.me/git_ua")
	linkReleases = []byte("\x1b]8;;https://github.com/gitua-dev/purrmit/releases")
)

// On a truecolor terminal every cell of every screen the program leaves on the terminal has a
// background: wide and narrow, at every size of the look.
func TestTerminalTruecolorPaintsEveryCell(t *testing.T) {
	envtest.SkipUnderRace(t)
	for _, size := range [][2]int{{134, 40}, {112, 30}, {100, 30}, {80, 24}} {
		t.Run(sizeName(size), func(t *testing.T) {
			in := demoInput()
			in.Depth = tui.DepthTerminal
			l := runLive(t, in, size[0], size[1], "COLORTERM=truecolor")
			for _, st := range liveSteps {
				l.send(st.keys)
				v := l.waitFor(st.want)
				if n, first := v.unpainted(); n > 0 {
					t.Fatalf("after %q: %d cells without a background, the first at %s:\n%s", st.keys, n, first, v.text())
				}
			}
			// The links of the sidebar are written in the wide layout; a link takes no cell, so the
			// screen above stays painted and in its columns (TestTerminalLinksKeepWidth).
			if out := l.out.Bytes(); size[0] >= 112 && (!bytes.Contains(out, linkChannel) || !bytes.Contains(out, linkReleases)) {
				t.Error("the sidebar's links were not written")
			}
		})
	}
}

// The linked rows of the sidebar keep their cell width: the screen the terminal shows is the
// frame of the model without its escape codes, cell for cell, in truecolor and in 256 colours.
func TestTerminalLinksKeepWidth(t *testing.T) {
	for _, env := range [][]string{{"COLORTERM=truecolor"}, nil} {
		in := demoInput()
		in.Depth = tui.DepthTerminal
		l := runLive(t, in, 134, 40, env...)
		l.send("\r")
		v := l.waitFor("ВАРТО ГЛЯНУТИ")
		if !bytes.Contains(l.out.Bytes(), linkChannel) {
			t.Fatalf("%v: no link to the channel", env)
		}
		// The same screen drawn by the model: every line of the terminal is the frame's line.
		drawn := demoInput()
		drawn.Depth = tui.Depth16
		if env != nil {
			drawn.Depth = tui.DepthRich
		}
		m := start(t, drawn, 134, 40)
		press(m, "enter")
		got := strings.Split(v.text(), "\n")
		want := strings.Split(plain(m), "\n")
		for y := range min(len(got), len(want)) {
			if g, w := strings.TrimRight(got[y], " "), strings.TrimRight(want[y], " "); g != w {
				t.Errorf("%v: line %d on the terminal:\n%q\nin the frame:\n%q", env, y, g, w)
			}
		}
		for _, s := range []string{"  GitUA", "  test"} {
			if !strings.Contains(v.text(), "\n"+s) {
				t.Errorf("%v: no linked row %q:\n%s", env, s, v.text())
			}
		}
	}
}

// Links only where colour is drawn: no colour and ASCII write none.
func TestLinksOnlyWithColour(t *testing.T) {
	for _, mode := range modes {
		in := secondLaunch(demoInput())
		mode.set(&in)
		m := start(t, in, 134, 40)
		has := strings.Contains(m.Frame(), "\x1b]8;;https://t.me/git_ua")
		if want := mode.name == "rich" || mode.name == "16"; has != want {
			t.Errorf("%s: link %v, want %v", mode.name, has, want)
		}
	}
}

// On a 256-colour terminal nothing paints a background.
// namedColour is an SGR with one of the 16 named foreground colours.
var namedColour = regexp.MustCompile(`\x1b\[[0-9;]*\b(3[0-7]|9[0-7])m`)

func TestTerminal256PaintsNoBackground(t *testing.T) {
	envtest.SkipUnderRace(t)
	for _, size := range [][2]int{{134, 40}, {100, 30}, {80, 24}} {
		t.Run(sizeName(size), func(t *testing.T) {
			in := demoInput()
			in.Depth = tui.DepthTerminal
			l := runLive(t, in, size[0], size[1])
			for _, st := range liveSteps {
				l.send(st.keys)
				v := l.waitFor(st.want)
				for y, row := range v.cells {
					for x, c := range row {
						if c.bg != "" {
							t.Fatalf("after %q: a background %q at line %d, column %d (%q):\n%s", st.keys, c.bg, y, x, c.text, v.text())
						}
					}
				}
			}
			// The plain modes draw with the terminal's named colours, so
			// a 256-colour terminal shows itself by colour without any truecolor code.
			if bytes.Contains(l.out.Bytes(), []byte("38;2;")) {
				t.Error("a truecolor foreground: the terminal was taken for a truecolor one")
			}
			if !namedColour.Match(l.out.Bytes()) {
				t.Error("no named colour at all: the terminal was taken for one without colour")
			}
			if bytes.Contains(l.out.Bytes(), []byte("48;")) {
				t.Error("a background code was written on a 256-colour terminal")
			}
			if out := l.out.Bytes(); size[0] >= 112 && !bytes.Contains(out, linkChannel) {
				t.Error("the 16-colour mode writes the sidebar's links too")
			}
		})
	}
}
