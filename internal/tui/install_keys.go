package tui

import (
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	tea "charm.land/bubbletea/v2"

	"github.com/gitua-dev/purrmit/internal/check"
	"github.com/gitua-dev/purrmit/internal/i18n"
	"github.com/gitua-dev/purrmit/internal/model"
	"github.com/gitua-dev/purrmit/internal/present"
	"github.com/gitua-dev/purrmit/internal/sanitize"
)

// The key step of an install: a field per variable the ticked apps
// need, a key masked (one "•" per character, never its text), a plain variable shown as typed;
// then where the key goes, and «Далі» / «Поставити без ключа». The values live only in the fields
// of this screen and the InstallChoice handed to Prepare: they are cleared when the screen closes.
// A key is kept as typed (no sanitizing: a changed key would be a wrong key); Prepare refuses one
// with a control character or a line break, and says so (FailKeyChars).

// maxKeyLen caps what a key field keeps.
const maxKeyLen = 4096

type keysScreen struct {
	n      nav
	check  *checkScreen
	ticked []InstallTarget
	vars   []check.Key
	// values are the texts of the fields, one per variable, as typed or pasted.
	values []string
	note   Words
}

// The choices after the fields.
const (
	keysNext = iota
	keysWithout
)

func newKeys(s *checkScreen, ticked []InstallTarget, vars []check.Key) *keysScreen {
	return &keysScreen{check: s, ticked: ticked, vars: vars, values: make([]string, len(vars))}
}

func (k *keysScreen) nav() *nav { return &k.n }

func (k *keysScreen) crumb(m *Model) string {
	msg := i18n.InstallVarTitle
	if k.secret() {
		msg = i18n.InstallKeyTitle
	}
	return m.loc.T(msg, i18n.Args{"name": sanitize.Line(k.check.flow.offer.Name)})
}

// secret reports that a key is among the variables asked; without one the screen speaks of
// variables, not keys (a plain variable has no «Поставити без ключа»).
func (k *keysScreen) secret() bool {
	return slices.ContainsFunc(k.vars, func(v check.Key) bool { return v.Secret })
}

// withoutWord is the button that installs without what was left empty.
func (k *keysScreen) withoutWord() *i18n.Msg {
	switch {
	case k.secret():
		return i18n.InstallNoKey
	case len(k.vars) == 1:
		return i18n.InstallNoVar
	}
	return i18n.InstallNoVars
}

// clear drops every value typed: the screen closes.
func (k *keysScreen) clear() {
	for i := range k.values {
		k.values[i] = ""
	}
	k.values = nil
}

// field is the index of the field under the cursor; -1 when a choice is.
func (k *keysScreen) field() int {
	if c := k.n.cursor; c >= 0 && c < len(k.vars) && c < len(k.values) {
		return c
	}
	return -1
}

func (k *keysScreen) key(m *Model, kp tea.KeyPressMsg) (bool, tea.Cmd) {
	if m.writing() {
		return true, nil
	}
	f := k.field()
	switch kp.String() {
	case "esc":
		// Back to step 2; what was typed is dropped.
		k.clear()
		m.pop()
		return true, nil
	case "up", "down", "tab", "shift+tab", "pgup", "pgdown":
		return false, nil
	case "enter":
		if f >= 0 {
			k.n.to(f + 1)
			return true, nil
		}
		return false, nil
	}
	if f < 0 {
		return false, nil
	}
	v := &k.values[f]
	switch kp.String() {
	case "backspace":
		if *v != "" {
			_, size := utf8.DecodeLastRuneInString(*v)
			*v = (*v)[:len(*v)-size]
		}
	case "ctrl+u":
		*v = ""
	case "space":
		k.put(f, " ")
	default:
		if printable(kp) {
			k.put(f, kp.Text)
		}
	}
	k.note = nil
	// Every other key stays in the field: digits and q are text here, Esc is the way out.
	return true, nil
}

// put adds text to a field, as typed.
func (k *keysScreen) put(f int, s string) {
	if len(k.values[f])+len(s) <= maxKeyLen {
		k.values[f] += s
	}
}

// paste puts pasted text into the field under the cursor, or into the first field. The line break
// a copied key often ends with is not part of it.
func (k *keysScreen) paste(_ *Model, text string) {
	f := k.field()
	if f < 0 {
		if len(k.values) == 0 {
			return
		}
		f = 0
		k.n.to(0)
	}
	k.put(f, strings.TrimRight(text, "\r\n"))
	k.note = nil
}

func (k *keysScreen) activate(m *Model, i int) tea.Cmd {
	if m.writing() || i < len(k.vars) {
		return nil
	}
	without := i-len(k.vars) == keysWithout
	values := map[string]string{}
	for j, v := range k.vars {
		// What surrounds a value is cut before anything else sees it; empty after that is
		// empty.
		typed := trimValue(k.values[j])
		switch {
		case typed == "":
		case v.Secret && without:
		default:
			values[v.Name] = typed
		}
		if v.Secret && !without && typed == "" {
			k.note = Text(i18n.InstallKeyEmpty)
			return nil
		}
	}
	cmd, err := m.installPrepare(k.check, k.ticked, values)
	if err != nil {
		// Nothing was planned: the map goes; the fields stay for the user to fix.
		clear(values)
		fail, path := failOf(err)
		if fail == FailKeyChars {
			k.note = Text(i18n.InstallKeyChars)
		} else {
			k.note = joinWords(writeFailLines(fail, path, err))
		}
		return nil
	}
	k.clear()
	return cmd
}

// keepers are the ticked apps that keep a key in their own file: every app but VS Code,
// where the entry is new.
func (k *keysScreen) keepers() (apps []model.ClientID, vscode bool) {
	for _, t := range k.ticked {
		switch {
		case t.State == InstallReplace:
		case t.App == appVSCode:
			vscode = true
		default:
			apps = append(apps, t.App)
		}
	}
	return apps, vscode
}

func (k *keysScreen) render(m *Model) page {
	loc, th := m.loc, m.th
	tw := min(m.contentWidth(), textWidthMax)
	pg := page{right: m.headerStep("", i18n.InstallStep2), keepEnter: true, keys: []hint{
		{keyArrows, i18n.KeySelect}, {keyEnter, i18n.KeyConfirm}, {keyEsc, i18n.KeyBack},
	}}
	labelW := present.Width(loc.T(i18n.InstallKeyLabel))
	for _, v := range k.vars {
		if !v.Secret {
			labelW = max(labelW, present.Width(sanitize.Line(v.Name)))
		}
	}
	secret := false
	for j, v := range k.vars {
		name := sanitize.Line(v.Name)
		if v.Required {
			msg := i18n.InstallVarNeed
			if v.Secret {
				msg = i18n.InstallKeyNeed
			}
			pg.add(wrap(loc.T(msg, i18n.Args{"key": name}), tw)...)
		}
		if says := present.AuthorSays(loc, sanitize.Line(v.Description)); says != "" {
			pg.add(dimLines(th, wrap(says, tw))...)
		}
		if len(pg.body) > 0 && pg.body[len(pg.body)-1] != "" {
			pg.add("")
		}
		label := name
		text := sanitize.Line(k.value(j))
		if v.Secret {
			secret = true
			label = loc.T(i18n.InstallKeyLabel)
			text = strings.Repeat("•", utf8.RuneCountInString(k.value(j)))
		}
		room := max(tw-2-labelW-2-1, 4)
		// The end of what was typed stays in view, cut by the cells it takes.
		text = tailCells(text, room)
		if j == k.n.cursor {
			text += th.paint(stKey, cursorMark(th))
		}
		pg.item(m.button(th.pad(label, labelW)+"  "+text, j == k.n.cursor))
		pg.add("")
	}
	if secret {
		pg.add(wrap(loc.T(i18n.InstallKeyWhere), tw)...)
		apps, vscode := k.keepers()
		names := make([]string, len(apps))
		for i, a := range apps {
			names[i] = present.AppName(a)
		}
		switch len(names) {
		case 0:
		case 1:
			pg.add(wrap(loc.T(i18n.InstallKeyPlain, i18n.Args{"app": names[0]}), tw)...)
		default:
			pg.add(wrap(loc.T(i18n.InstallKeyPlainMany, i18n.Args{"apps": present.JoinAnd(loc, names)}), tw)...)
		}
		if vscode {
			pg.add(wrap(loc.T(i18n.InstallKeyVSCode), tw)...)
		}
		pg.add("")
	}
	start := len(pg.body)
	if k.note != nil {
		pg.add(wrap(th.paint(stLook, k.note(loc)), tw)...)
		pg.add("")
	}
	pg.item(m.button(loc.T(i18n.InstallNext), k.n.cursor == len(k.vars)+keysNext))
	pg.item(m.button(loc.T(k.withoutWord()), k.n.cursor == len(k.vars)+keysWithout))
	pg.tail = len(pg.body) - start
	return pg
}

// value is what field j holds; "" once the screen was cleared.
func (k *keysScreen) value(j int) string {
	if j < len(k.values) {
		return k.values[j]
	}
	return ""
}

// cursorMark is the cursor of a text field.
func cursorMark(th theme) string {
	if th.ascii {
		return "_"
	}
	return "▏"
}

// trimValue cuts the spaces, tabs and line breaks around a typed value.
func trimValue(v string) string { return strings.TrimFunc(v, unicode.IsSpace) }

// cleanValues trims every typed value and refuses one with a control character or a line break
// inside it. An empty value is left out.
func cleanValues(in map[string]string) (map[string]string, bool) {
	out := make(map[string]string, len(in))
	for name, v := range in {
		v = trimValue(v)
		for _, r := range v {
			if unicode.IsControl(r) || r == '\u2028' || r == '\u2029' {
				return nil, false
			}
		}
		if v != "" {
			out[name] = v
		}
	}
	return out, true
}

// tailCells is the end of s that fits in room terminal cells.
func tailCells(s string, room int) string {
	if present.Width(s) <= room {
		return s
	}
	cut, used := len(s), 0
	for cut > 0 {
		r, size := utf8.DecodeLastRuneInString(s[:cut])
		w := present.Width(string(r))
		if used+w > room {
			break
		}
		used += w
		cut -= size
	}
	return s[cut:]
}
