// Package verdict answers "is this fine, and what should I look at?" for an extension, an app and
// the whole computer. It is the one place that turns
// findings, what purrmit saw before and the user's answers into the three verdicts; the
// interface, the plain list, JSON and exit codes all read its result.
//
// On a discovery epoch change nothing is called new: a key first found during the upgrade is
// known (the new discovery may simply recognise what was there all along), and what a build
// before legacyNewEpoch recorded as new is settled once. Answers and changes are kept.
package verdict

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"slices"
	"sort"
	"strconv"
	"strings"

	"github.com/gitua-dev/purrmit/internal/env"
	"github.com/gitua-dev/purrmit/internal/launch"
	"github.com/gitua-dev/purrmit/internal/model"
)

// Epoch versions what discovery finds and how a fingerprint is taken.
//
//  5. Hook names from shell lines, app presence, OpenCode plugins and built-in Antigravity skills.
//  6. Treat `case` as shell syntax, prefer the script for a hook name and spell paths in home as
//     the home directory does.
//  7. Shell builtins such as `echo` never name a hook.
//  8. Claude Code plugin modules count as hooks.
//  9. Read plugin hook files once and only within the plugin. Key registry findings by stable facts.
//  10. Report unread plugin hooks when a link points outside the plugin.
//  11. Record non-command hooks. Codex and Antigravity plugins also report unread hooks.
//  12. Record unread handlers from the app's own settings. Name HTTP hooks by address.
//  13. Restore taken-out records from their copies under their original IDs and migrate old hook keys.
//  14. Mark records from app-shipped roots so they are never new. Identities stay the same.
//  15. Display names for `python -m` and `$(program)` hooks and keep programs found on PATH for
//     doctor. Identities stay the same.
//  16. Unread files make a skill's levels unknown; launch text is read as the app passes it
//     (hidden characters, other sources, wrappers); Windows-side records seen from WSL keep
//     their project and plugin parent in their IDs.
//  18. Data files (sounds, videos, fonts, office documents) are inert by their signature; scripts
//     are read whole up to 4 MiB; fields an older build did not take are taken on the upgrade.
//  19. On the upgrade the files are taken as this reader sees them unless a file both builds
//     read whole differs (rebaseFiles).
//  20. The code in folders of dependencies is read to look for hidden commands. Identities and
//     fingerprints stay the same.
//  21. An unread entry says how far it was searched, and no permission is not a limit.
//     Identities and fingerprints stay the same.
//  22. Scripts are read for what they send and run. The empty file macOS keeps a folder's icon in
//     is no file of a skill: one that had it shows as changed once, which is better than taking all
//     files anew and missing a real change. Identities stay the same.
//  23. A text is read whole as far as a script is. Nothing is migrated: an extension with a text
//     the older build read in part shows once as an ordinary update, and the files epoch stays,
//     so a real change made before the upgrade is not taken in silence. The hook line an agent
//     manager writes on Windows (launch: guardedCall) is known by the script it calls, not by
//     its line: its key is new, and as a key first found on the upgrade it is accepted as
//     known, so an answer given about its line is not carried over.
//  24. The hooks of Cursor and Gemini CLI are read, and settings of Gemini CLI with comments.
//     Identities and fingerprints of the rest stay the same.
//  25. What Claude Code runs by itself from the text of a skill is read. Identities and
//     fingerprints stay the same.
//
// Raise it when discovery identities or fingerprint fields change. TestEpochSignature
// tracks both. Field format changes need a baseline migration, and identity changes need
// a key migration (see legacyHookKey). A key first found on upgrade is accepted as known,
// so without migration what was seen and answered about it is lost.
const Epoch = 25

// A fingerprint covers the meaningful parts of an extension. A change of one of
// them is a reason to look; a rewrite of a settings file that changes none is not.
const (
	FieldCommand = "command"
	FieldEvents  = "events"
	FieldAddress = "address"
	FieldKeys    = "keys"
	FieldFiles   = "files"
	FieldVersion = "version"
)

// Fields lists the fingerprint fields in the order a change is reported.
var Fields = []string{FieldCommand, FieldEvents, FieldAddress, FieldKeys, FieldFiles, FieldVersion}

func digest(parts ...string) string {
	h := sha256.New()
	for _, p := range parts {
		h.Write([]byte(p))
		h.Write([]byte{0})
	}
	return hex.EncodeToString(h.Sum(nil))[:16]
}

// Fingerprint returns a digest per meaningful field of an extension. Only digests leave this
// function: a command line or an address may hold a key, and the result is written to disk.
func Fingerprint(e *env.Env, ext *model.Extension) map[string]string {
	fp := map[string]string{}
	switch {
	case ext.Kind == model.KindHook && len(ext.Events) > 0:
		// "command" is the set of command lines; "events" says which of them runs on which event,
		// so two events that swap their commands are a change too.
		lineOf := func(ev model.HookEvent) string { return hookLine(ext, ev) }
		lines := make([]string, 0, len(ext.Events))
		for _, ev := range ext.Events {
			lines = append(lines, lineOf(ev))
		}
		sort.Strings(lines)
		events := make([]string, 0, len(ext.Events))
		for _, ev := range ext.Events {
			events = append(events, ev.Name+"\x01"+ev.Matcher+"\x01"+strconv.Itoa(sort.SearchStrings(lines, lineOf(ev))))
		}
		sort.Strings(events)
		fp[FieldCommand] = digest(lines...)
		fp[FieldEvents] = digest(events...)
	case ext.Launch != nil:
		fp[FieldCommand] = digest(append([]string{ext.Launch.Command}, ext.Launch.Args...)...)
	}
	if ext.Remote != nil {
		fp[FieldAddress] = digest(ext.Remote.URL, ext.Remote.Transport)
	}
	if vars := ext.Vars(); len(vars) > 0 || (ext.Launch != nil && ext.Launch.EnvAll) {
		names := make([]string, 0, len(vars)+1)
		for _, v := range vars {
			name := v.Name
			// A name-only pass-through (env_vars) has no configured value.
			if ext.Launch != nil && launch.InjectionVar(name) && (!v.Reference || v.Value.Reveal() != name) {
				name += "\x01" + digest(v.Value.Reveal())
			}
			names = append(names, name)
		}
		sort.Strings(names)
		if ext.Launch != nil && ext.Launch.EnvAll {
			names = append(names, "\x01all")
		}
		fp[FieldKeys] = digest(names...)
	}
	if ext.Bundle != nil {
		fp[FieldFiles] = bundleDigest(ext.Bundle, normalizeBundleText, true)
	}
	if ext.Kind == model.KindPlugin {
		// A plugin lives in a folder named by its version: the folder is its version.
		fp[FieldVersion] = digest(e.TildePath(ext.File))
	}
	return fp
}

// bundleDigest is the digest of the files of a bundle. With unread, the entries that were not
// read, or not read in full, count too, by what is known of each without reading it
// (unreadFact): a program not read that is replaced by another is a change. A bundle read in
// full has the same digest either way, so two complete readings of one folder compare equal
// whatever reader made them.
func bundleDigest(bundle *model.Bundle, normalize func([]byte) []byte, unread bool) string {
	files := make([]string, 0, len(bundle.Files)+len(bundle.Unread))
	for _, f := range ownFiles(bundle) {
		data := f.Data
		if normalize != nil {
			data = normalize(data)
		}
		sum := sha256.Sum256(data)
		files = append(files, f.Path+"\x01"+hex.EncodeToString(sum[:]))
	}
	if unread {
		for _, u := range bundle.TrackedUnread() {
			files = append(files, "\x02"+u.Path+"\x01"+unreadFact(u))
		}
	}
	sort.Strings(files)
	return digest(files...)
}

// unreadFact is what the memory keeps of an entry that was not read: why, how many files it
// stands for, whether there may be more, and its digest (model.UnreadEntry.Digest).
func unreadFact(u model.UnreadEntry) string {
	more := ""
	if u.More {
		more = "+"
	}
	return digest(u.Reason.Code(), strconv.Itoa(u.Files)+more, u.Digest)
}

func normalizeBundleText(data []byte) []byte {
	data = bytes.TrimPrefix(data, []byte("\xef\xbb\xbf"))
	if bytes.Contains(data, []byte("\r\n")) {
		return bytes.ReplaceAll(data, []byte("\r\n"), []byte("\n"))
	}
	return data
}

// changedFields lists the fields whose digest differs between what was accepted and what is
// there now, in the order of Fields. A field that came or went is a change too.
func changedFields(accepted, now map[string]string) []string {
	var out []string
	for _, f := range Fields {
		a, hadA := accepted[f]
		n, hasN := now[f]
		if hadA != hasN || a != n {
			out = append(out, f)
		}
	}
	return out
}

// key is the identity an extension is remembered by: a digest of the record's ID, except that
// the folder of a plugin, which carries the plugin's version, is replaced by the plugin's own
// key first: an update of a plugin is a change of the same plugin, not a new one.
//
// A digest, because the memory is a file on disk and an ID holds a name that came from a
// settings file: nothing of it is written in clear.
func key(e *env.Env, ext, root *model.Extension) string {
	id := ext.ID
	if root != nil && root.AppKey != "" && root.File != "" {
		id = strings.Replace(id, e.TildePath(root.File), "plugin:"+root.AppKey, 1)
	}
	sum := sha256.Sum256([]byte(id))
	return hex.EncodeToString(sum[:16])
}

// token is what an answer remembers of a finding it covered: the finding's ID, and a digest of
// its named values when it has any. A finding of the same kind about something else (another
// server, another count) is then a finding the answer did not cover.
func token(f *model.Finding) string {
	if f.Key != "" {
		return f.ID + "#" + digest(f.Key)
	}
	if len(f.Params) == 0 {
		return f.ID
	}
	names := make([]string, 0, len(f.Params))
	for name := range f.Params {
		names = append(names, name)
	}
	sort.Strings(names)
	parts := make([]string, 0, 2*len(names))
	for _, name := range names {
		parts = append(parts, name, f.Params[name])
	}
	return f.ID + "#" + digest(parts...)
}

// hookLine is one line of a hook as the fingerprint compares it: the command and its arguments,
// or for a hook that starts no program what it is given (its address, tool or prompt).
func hookLine(ext *model.Extension, ev model.HookEvent) string {
	if ext.Handler != "" {
		return ext.Handler + "\x01" + ev.Target
	}
	return ev.Command + "\x01" + strings.Join(ev.Args, "\x01")
}

// LineDigest is the digest of one line of a hook, as the memory keeps the lines the user
// accepted (store.SeenItem.AcceptedLines).
func LineDigest(ext *model.Extension, ev model.HookEvent) string { return digest(hookLine(ext, ev)) }

// LineDigests are the digests of the lines of a hook, sorted, each once; nil for a record that is
// no hook with lines.
func LineDigests(ext *model.Extension) []string {
	if ext == nil || ext.Kind != model.KindHook || len(ext.Events) == 0 {
		return nil
	}
	var out []string
	for _, ev := range ext.Events {
		if d := LineDigest(ext, ev); !slices.Contains(out, d) {
			out = append(out, d)
		}
	}
	sort.Strings(out)
	return out
}
