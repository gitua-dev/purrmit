package secrets

import (
	"strings"
	"unicode"
)

// keyWords mark a variable or header name as carrying a key. Matching is by whole word of the
// upper-cased name, split on "_", "-", "." and spaces.
var keyWords = map[string]bool{
	"TOKEN": true, "KEY": true, "APIKEY": true, "SECRET": true, "PASSWORD": true, "PASSWD": true,
	"PASS": true, "PWD": true, "CREDENTIAL": true, "CREDENTIALS": true, "AUTH": true,
	"AUTHORIZATION": true, "COOKIE": true, "SESSION": true, "BEARER": true, "PAT": true,
	"PRIVATE": true, "SIGNATURE": true, "DSN": true, "PASSPHRASE": true, "PW": true,
}

// keySuffixes end a name written as one word that says it holds a key (PGPASSWORD, GHTOKEN).
// Short words such as KEY or PASS are not taken as an ending: MONKEY, BYPASS.
var keySuffixes = []string{"PASSWORD", "PASSWD", "PASSPHRASE", "SECRET", "TOKEN", "APIKEY", "CREDENTIAL", "CREDENTIALS"}

// IsKeyName reports whether a variable, header, flag or parameter name says it holds a key
// (GITHUB_TOKEN, X-Api-Key, Authorization, accessToken, clientSecret, PGPASSWORD) rather than a
// plain setting (LOG_LEVEL) or a word that only contains one (keyboard, tokenizer).
func IsKeyName(name string) bool {
	parts := keyNameParts(name)
	if len(parts) == 2 && parts[0] == "SESSION" && (parts[1] == "START" || parts[1] == "END") {
		// The events of a hook, given to its script as a word: `node hook.js sessionStart cursor`.
		return false
	}
	for _, w := range parts {
		if keyWords[w] {
			return true
		}
		for _, suffix := range keySuffixes {
			if strings.HasSuffix(w, suffix) {
				return true
			}
		}
	}
	return false
}

// keyNameParts splits a name into its words, upper-cased: at "_", "-", "." and spaces, and where
// camelCase starts a new word (accessToken → ACCESS TOKEN, APIKey → API KEY).
func keyNameParts(name string) []string {
	var parts []string
	runes := []rune(name)
	start := 0
	flush := func(end int) {
		if end > start {
			parts = append(parts, strings.ToUpper(string(runes[start:end])))
		}
		start = end
	}
	for i, r := range runes {
		switch {
		case r == '_' || r == '-' || r == '.' || r == ' ':
			flush(i)
			start = i + 1
		case i > start && unicode.IsUpper(r):
			prev := runes[i-1]
			nextLower := i+1 < len(runes) && unicode.IsLower(runes[i+1])
			if unicode.IsLower(prev) || unicode.IsDigit(prev) || unicode.IsUpper(prev) && nextLower {
				flush(i)
			}
		}
	}
	flush(len(runes))
	return parts
}
