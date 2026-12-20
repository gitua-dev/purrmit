// Package i18n holds every user-facing string of purrmit in Ukrainian and English.
//
// A message is declared once, with both languages side by side, as a package-level variable:
//
//	var ListEmpty = M("У {app} немає розширень.", "{app} has no extensions.")
//
// and used through a Loc: loc.T(i18n.ListEmpty, i18n.Args{"app": name}). Placeholders are named
// because word order differs between the languages. Each group of screens adds its own msg_*.go
// file; a test walks the registry and fails on a missing language, a missing plural form or
// placeholders that differ between the two languages.
//
// Values that come from files must be sanitized by the caller before they are passed as Args.
package i18n

import (
	"fmt"
	"sort"
	"strings"
)

// Lang is an interface language.
type Lang string

// The two languages of v0.1.
const (
	UK Lang = "uk"
	EN Lang = "en"
)

// Langs lists the supported languages in display order.
var Langs = []Lang{UK, EN}

// Msg is one message in both languages.
type Msg struct{ uk, en string }

// Forms are the plural forms of one language. Ukrainian uses One (1, 21, 101), Few (2-4, 22-24)
// and Many (0, 5-20, 25-30); English uses One and Other.
type Forms struct{ One, Few, Many, Other string }

// Plural is one counted message in both languages. The count is available as {n}.
type Plural struct{ uk, en Forms }

// Args are the named values of a message's placeholders.
type Args map[string]any

var (
	registeredMsgs    []*Msg
	registeredPlurals []*Plural
)

// M declares a message. Call it only in package-level variable declarations.
func M(uk, en string) *Msg {
	m := &Msg{uk: uk, en: en}
	registeredMsgs = append(registeredMsgs, m)
	return m
}

// P declares a counted message. Call it only in package-level variable declarations.
func P(uk, en Forms) *Plural {
	p := &Plural{uk: uk, en: en}
	registeredPlurals = append(registeredPlurals, p)
	return p
}

// Loc renders messages in one language.
type Loc struct{ Lang Lang }

// T renders a message.
func (l Loc) T(m *Msg, args ...Args) string {
	text := m.en
	if l.Lang == UK {
		text = m.uk
	}
	return fill(text, merge(args))
}

// N renders a counted message for n, which is also available as {n}.
func (l Loc) N(p *Plural, n int, args ...Args) string {
	a := merge(args)
	if a == nil {
		a = Args{}
	}
	if _, ok := a["n"]; !ok {
		a["n"] = n
	}
	return fill(l.form(p, n), a)
}

func (l Loc) form(p *Plural, n int) string {
	if n < 0 {
		n = -n
	}
	if l.Lang != UK {
		if n == 1 {
			return p.en.One
		}
		return p.en.Other
	}
	switch mod10, mod100 := n%10, n%100; {
	case mod10 == 1 && mod100 != 11:
		return p.uk.One
	case mod10 >= 2 && mod10 <= 4 && (mod100 < 12 || mod100 > 14):
		return p.uk.Few
	default:
		return p.uk.Many
	}
}

func merge(args []Args) Args {
	switch len(args) {
	case 0:
		return nil
	case 1:
		return args[0]
	}
	out := Args{}
	for _, a := range args {
		for k, v := range a {
			out[k] = v
		}
	}
	return out
}

// fill replaces {name} placeholders. An unknown placeholder stays visible as written, so a
// mistake shows up in a golden frame instead of silently vanishing.
func fill(text string, args Args) string {
	if !strings.Contains(text, "{") {
		return text
	}
	var b strings.Builder
	for text != "" {
		i := strings.IndexByte(text, '{')
		if i < 0 {
			break
		}
		j := strings.IndexByte(text[i:], '}')
		if j < 0 {
			break
		}
		b.WriteString(text[:i])
		name := text[i+1 : i+j]
		if v, ok := args[name]; ok {
			fmt.Fprint(&b, v)
		} else {
			b.WriteString(text[i : i+j+1])
		}
		text = text[i+j+1:]
	}
	b.WriteString(text)
	return b.String()
}

// placeholders returns the sorted, de-duplicated placeholder names of a text.
func placeholders(text string) []string {
	seen := map[string]bool{}
	for {
		i := strings.IndexByte(text, '{')
		if i < 0 {
			break
		}
		j := strings.IndexByte(text[i:], '}')
		if j < 0 {
			break
		}
		seen[text[i+1:i+j]] = true
		text = text[i+j+1:]
	}
	names := make([]string, 0, len(seen))
	for n := range seen {
		names = append(names, n)
	}
	sort.Strings(names)
	return names
}

// Detect maps a locale name ("uk_UA.UTF-8", "uk-UA", "en_US") to a supported language.
// Anything that is not Ukrainian gets English.
func Detect(locale string) Lang {
	l := strings.ToLower(locale)
	if l == "uk" || strings.HasPrefix(l, "uk_") || strings.HasPrefix(l, "uk-") ||
		strings.HasPrefix(l, "uk.") || strings.HasPrefix(l, "uk@") {
		return UK
	}
	return EN
}

// Parse reads a language code given by the user ("uk", "en"); ok is false for anything else.
func Parse(code string) (Lang, bool) {
	switch strings.ToLower(strings.TrimSpace(code)) {
	case "uk", "ua", "ukr":
		return UK, true
	case "en", "eng":
		return EN, true
	}
	return "", false
}
