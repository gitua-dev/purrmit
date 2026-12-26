package model

import (
	"crypto/sha256"
	"encoding/hex"
	"strings"
)

// Machine-readable codes of the enumerations. They appear in JSON output, in IDs and in
// purrmit's own state files, so they must never change once released.

// Code returns the stable code of a kind.
func (k Kind) Code() string {
	switch k {
	case KindLocalServer:
		return "local-server"
	case KindRemoteServer:
		return "remote-server"
	case KindSkill:
		return "skill"
	case KindPlugin:
		return "plugin"
	case KindHook:
		return "hook"
	case KindDesktopExtension:
		return "desktop-extension"
	case KindAllowRule:
		return "allow-rule"
	case KindSetting:
		return "app-setting"
	case KindProject:
		return "project"
	}
	return "unknown"
}

// Code returns the stable code of a state.
func (s State) Code() string {
	switch s {
	case StateEnabled:
		return "enabled"
	case StateDisabled:
		return "disabled"
	case StateDisabledByPurrmit:
		return "disabled-by-purrmit"
	case StateNotApproved:
		return "not-approved"
	}
	return "unknown"
}

// Code returns the stable code of a scope.
func (s Scope) Code() string {
	switch s {
	case ScopeUser:
		return "user"
	case ScopeProject:
		return "project"
	case ScopeLocal:
		return "local"
	case ScopeManaged:
		return "managed"
	case ScopePlugin:
		return "plugin"
	}
	return "unknown"
}

// ScopeFromCode is the scope of a code Scope.Code returned; ScopeUnknown for any other text.
func ScopeFromCode(code string) Scope {
	for s := ScopeUser; s <= ScopePlugin; s++ {
		if s.Code() == code {
			return s
		}
	}
	return ScopeUnknown
}

// Code returns the stable code of an access line.
func (l Line) Code() string {
	switch l {
	case LineFiles:
		return "files"
	case LineCommands:
		return "commands"
	case LineInternet:
		return "internet"
	case LineAccounts:
		return "accounts"
	case LineSecrets:
		return "secrets"
	}
	return "unknown"
}

// Code returns the stable code of a level.
func (l Level) Code() string {
	switch l {
	case LevelNone:
		return "none"
	case LevelLimited:
		return "limited"
	case LevelWide:
		return "wide"
	}
	return "unknown"
}

// Code returns the stable code of a source; "" for SourceNone.
func (s Source) Code() string {
	switch s {
	case SourceConfig:
		return "config"
	case SourceReference:
		return "reference"
	case SourceAuthor:
		return "author"
	case SourceFiles:
		return "files"
	}
	return ""
}

// Code returns the stable code of an outcome.
func (o Outcome) Code() string {
	switch o {
	case OutcomeNote:
		return "note"
	case OutcomeNothingFound:
		return "nothing-found"
	case OutcomeWorthALook:
		return "worth-a-look"
	case OutcomeBad:
		return "bad"
	}
	return "not-checked"
}

// MakeID builds the stable identity of an installed extension. file is the home-relative
// ("~/...") form of the path, so the identity survives a moved home directory.
func MakeID(client ClientID, scope Scope, file, name string) string {
	return strings.Join([]string{string(client), scope.Code(), file, name}, "|")
}

// IDName is the part of an extension's identity that tells it from the others of its file: its
// name, except for a hook, which is known by the program it starts (Program, the key its file's
// handlers are grouped by). A hook's name is only shown: several programs of one file may share
// a name and are then told apart by " #2" in file order, so the name of one hook changes when
// another is added before it or taken out, and an identity built on it would pass what was seen
// and answered about one hook to another. The program is kept as a digest: an HTTP
// hook's address may hold a key, and IDs are printed by `list --json`.
func IDName(ext *Extension) string {
	if ext.Kind != KindHook || ext.Program == "" {
		return ext.Name
	}
	sum := sha256.Sum256([]byte(ext.Program))
	return "hook:" + hex.EncodeToString(sum[:8])
}
