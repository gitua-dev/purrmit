package i18n

import (
	"reflect"
	"strings"
	"testing"
)

func TestCatalogIsComplete(t *testing.T) {
	if len(registeredMsgs) == 0 || len(registeredPlurals) == 0 {
		t.Fatal("no messages registered")
	}
	for _, m := range registeredMsgs {
		if strings.TrimSpace(m.uk) == "" || strings.TrimSpace(m.en) == "" {
			t.Errorf("message lacks a language: uk=%q en=%q", m.uk, m.en)
		}
		if uk, en := placeholders(m.uk), placeholders(m.en); !reflect.DeepEqual(uk, en) {
			t.Errorf("placeholders differ: uk=%q %v, en=%q %v", m.uk, uk, m.en, en)
		}
	}
	for _, p := range registeredPlurals {
		forms := map[string]string{
			"uk one": p.uk.One, "uk few": p.uk.Few, "uk many": p.uk.Many,
			"en one": p.en.One, "en other": p.en.Other,
		}
		want := placeholders(p.uk.One)
		for name, text := range forms {
			if strings.TrimSpace(text) == "" {
				t.Errorf("plural %q lacks the form %q", p.uk.One, name)
				continue
			}
			if got := placeholders(text); !reflect.DeepEqual(got, want) {
				t.Errorf("plural %q: form %q has placeholders %v, want %v", p.uk.One, name, got, want)
			}
		}
		if p.uk.Other != "" || p.en.Few != "" || p.en.Many != "" {
			t.Errorf("plural %q sets a form its language does not use", p.uk.One)
		}
	}
}

func TestPluralForms(t *testing.T) {
	uk, en := Loc{UK}, Loc{EN}
	tests := []struct {
		p    *Plural
		n    int
		uk   string
		en   string
		note string
	}{
		{CountPluginParts, 1, "1 частина плагіна", "1 part of a plugin", ""},
		{CountPluginParts, 3, "3 частини плагінів", "3 parts of plugins", ""},
		{CountPluginParts, 45, "45 частин плагінів", "45 parts of plugins", ""},
		{CountExtensions, 1, "1 розширення", "1 extension", "spec"},
		{CountExtensions, 2, "2 розширення", "2 extensions", "spec"},
		{CountExtensions, 5, "5 розширень", "5 extensions", "spec"},
		{CountExtensions, 0, "0 розширень", "0 extensions", ""},
		{CountExtensions, 11, "11 розширень", "11 extensions", "teens are many"},
		{CountExtensions, 14, "14 розширень", "14 extensions", "spec header"},
		{CountExtensions, 21, "21 розширення", "21 extensions", "one again"},
		{CountExtensions, 112, "112 розширень", "112 extensions", ""},
		{CountExtensions, 200, "200 розширень", "200 extensions", ""},
		{CountApps, 1, "1 застосунок", "1 app", "spec"},
		{CountApps, 2, "2 застосунки", "2 apps", "spec"},
		{CountApps, 3, "3 застосунки", "3 apps", "spec greeting"},
		{CountApps, 5, "5 застосунків", "5 apps", "spec"},
		{CountApps, 22, "22 застосунки", "22 apps", ""},
		{CountSkills, 1, "1 скіл", "1 skill", "spec"},
		{CountSkills, 2, "2 скіли", "2 skills", "spec"},
		{CountSkills, 3, "3 скіли", "3 skills", "spec plugin row"},
		{CountSkills, 5, "5 скілів", "5 skills", "spec"},
		{CountSkills, 17, "17 скілів", "17 skills", "spec 3.5"},
		{CountServers, 1, "1 MCP-сервер", "1 MCP server", "spec plugin row"},
		{CountServers, 3, "3 MCP-сервери", "3 MCP servers", ""},
		{CountHooks, 2, "2 хуки", "2 hooks", "spec plugin row"},
		{CountHooks, 5, "5 хуків", "5 hooks", "polish: Ukrainian plural"},
		{CountHooks, 21, "21 хук", "21 hooks", "polish: Ukrainian plural"},
	}
	for _, tt := range tests {
		if got := uk.N(tt.p, tt.n); got != tt.uk {
			t.Errorf("uk %d: %q, want %q", tt.n, got, tt.uk)
		}
		if got := en.N(tt.p, tt.n); got != tt.en {
			t.Errorf("en %d: %q, want %q", tt.n, got, tt.en)
		}
	}
	if got := uk.N(CountKeys, 1, Args{"names": "GITHUB_TOKEN"}); got != "1 ключ: GITHUB_TOKEN" {
		t.Errorf("keys: %q", got)
	}
}

func TestFill(t *testing.T) {
	uk := Loc{UK}
	if got := uk.T(ListAppEmpty, Args{"app": "Claude Desktop"}); got != "У Claude Desktop немає розширень." {
		t.Errorf("got %q", got)
	}
	if got := uk.T(ListAppEmpty); got != "У {app} немає розширень." {
		t.Errorf("a missing argument must stay visible, got %q", got)
	}
	if got := uk.T(ListAppEmpty, Args{"app": "{app}{x}"}); got != "У {app}{x} немає розширень." {
		t.Errorf("argument values are not expanded again, got %q", got)
	}
	if got := fill("a {b", Args{"b": 1}); got != "a {b" {
		t.Errorf("unterminated placeholder: %q", got)
	}
}

func TestDetect(t *testing.T) {
	for locale, want := range map[string]Lang{
		"uk_UA.UTF-8": UK, "uk-UA": UK, "uk": UK, "UK_ua": UK, "uk@latin": UK,
		"en_US.UTF-8": EN, "": EN, "ukr": EN, "de_DE": EN, "C.UTF-8": EN,
	} {
		if got := Detect(locale); got != want {
			t.Errorf("Detect(%q) = %q, want %q", locale, got, want)
		}
	}
}
