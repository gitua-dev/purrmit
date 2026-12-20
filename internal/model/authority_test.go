package model

import "testing"

// Remote.Authority: the host part of an address even when it does not parse, never its
// credentials.
func TestRemoteAuthority(t *testing.T) {
	for url, want := range map[string]string{
		"https://Hooks.Example.com:8443/a?k=1": "hooks.example.com",
		"https://${HOOK_HOST}/a":               "${HOOK_HOST}",
		"https://u:secret@${HOOK_HOST}:99/a":   "${HOOK_HOST}",
		"https://<host 1>/<path 1>":            "<host 1>",
		"not a url":                            "",
		"":                                     "",
		"https:///path":                        "",
		"/relative/path://x":                   "",
	} {
		if got := (Remote{URL: url}).Authority(); got != want {
			t.Errorf("%q: %q, want %q", url, got, want)
		}
	}
}
