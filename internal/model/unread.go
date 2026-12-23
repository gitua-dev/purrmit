package model

import "strings"

// UnreadReason says why an entry of an extension's folder was not read, or not read in full.
type UnreadReason uint8

// The reasons an entry was not read.
const (
	// UnreadBinary: not text.
	UnreadBinary UnreadReason = iota + 1
	// UnreadTooBig: over the size limit of one file; only its first part was read.
	UnreadTooBig
	// UnreadSkippedFolder: a folder of dependencies or compiled files, listed and not read.
	UnreadSkippedFolder
	// UnreadHiddenName: a name with a control, bidi or other invisible character, made to hide.
	UnreadHiddenName
	// UnreadUnsafePath: a path that leaves the folder or is absolute.
	UnreadUnsafePath
	// UnreadLink: a link or a special file, not followed.
	UnreadLink
	// UnreadLimit: beyond the depth, count or size limit of the reading.
	UnreadLimit
	// UnreadFailed: the entry could not be read.
	UnreadFailed
)

// Code is the stable name of the reason, for JSON.
func (r UnreadReason) Code() string {
	switch r {
	case UnreadBinary:
		return "binary"
	case UnreadTooBig:
		return "too-big"
	case UnreadSkippedFolder:
		return "skipped-folder"
	case UnreadHiddenName:
		return "hidden-name"
	case UnreadUnsafePath:
		return "unsafe-path"
	case UnreadLink:
		return "link"
	case UnreadLimit:
		return "limit"
	case UnreadFailed:
		return "failed"
	}
	return ""
}

// Searched says how far the bytes of an entry that was not read were searched all the same: the
// code of a folder of dependencies for hidden commands, the bytes of a file that is not text for
// command lines.
type Searched uint8

// How far an entry was searched, from the zero value (not searched, or not known) up. The order
// matters: of the files of one folder the highest value stands for the folder.
const (
	SearchedNone Searched = iota
	// SearchedWhole: everything the search is for was looked at.
	SearchedWhole
	// SearchedPart: some of it was not looked at for another reason than a limit (it could not be
	// opened, a link out of the extension, a package that was not opened).
	SearchedPart
	// SearchedCut: the search stopped at a limit (the number of files, the bytes, the size of one
	// file, the depth).
	SearchedCut
)

// UnreadEntry is an entry of an extension's folder that was not read, or not read in full.
type UnreadEntry struct {
	// Path is relative to the extension's folder, with forward slashes; a folder ends in "/". It
	// is the name as found, not sanitized: whoever shows it sanitizes it.
	Path   string
	Reason UnreadReason
	// Files is how many files the entry stands for: 1 for a file, the files under a folder.
	Files int
	// More is true when there may be more files than Files: counting stopped at its limit, or
	// the reading stopped before it could see what is left.
	More bool
	// Program is true when the name, the extension, the executable bit or the first bytes say
	// the entry (or a file under the folder) is a program or a script.
	Program bool
	// Digest stands for what is known of the entry without reading more of it, so that a scan
	// can tell it changed: for a file its type and size, plus its bytes when they were read
	// whole (a binary file), plus where it points for a link; for a folder the paths of the
	// files listed under it. What cannot be compared this way: the bytes of a file over the
	// size limit past its first part, the bytes of the files under a folder that is not read,
	// and anything past the point where a reading or a count stopped. Empty when nothing is
	// known (a reader that does not track it, an entry that could not be looked at).
	Digest string
	// Inert is true for an entry known to be no part of what the extension does: an image read
	// whole that a parse of all of it accepts (textfile.Inert), with no command line in its bytes,
	// that no text of the extension runs. Unknown is not inert: the zero value is an entry that could matter.
	Inert bool
	// Entry is true for the file a manifest starts (a package's "bin", "main" or "exports", the
	// command of a server that is a file of the folder), or a folder that holds it: the program
	// itself, not a file that comes with it.
	Entry bool
	// Part is true for a file a plugin's manifest names as one of its parts (a servers file,
	// commands, agents, skills), or one inside a folder it names, or a folder that holds one: text
	// the app reads as the plugin's.
	Part bool
	// Parts is true when this entry stands for a plugin's folder or named parts that were not
	// read (a skipped folder, version control read aside, or a cut): its parts are unknown, not
	// absent.
	Parts bool
	// Searched is how far the bytes of the entry were searched without reading it. It says what
	// purrmit did, not what the entry is: it is no part of the identity of an extension and no
	// change of it.
	Searched Searched
}

// Stop reports an entry that is the place where the listing of a folder stopped at a limit: it was
// not looked at, and neither was anything after it. A file or a folder that was left out at a limit
// while the reading went on is none, nor is a program a manifest names that was never reached.
func (u UnreadEntry) Stop() bool {
	return u.Reason == UnreadLimit && u.More && !u.Entry && !strings.HasSuffix(u.Path, "/")
}

// Cuts reports an entry the reading left at a limit: a file read or searched only in part, or
// what lies past the point where a listing stopped.
func (u UnreadEntry) Cuts() bool {
	return u.Reason == UnreadTooBig || u.Reason == UnreadLimit || u.Reason == UnreadBinary && u.Searched == SearchedCut
}

// CouldChange reports an entry whose text could have changed what the files of an extension
// say: every entry not known to be inert. A file that is not text is not thereby harmless (a
// compiled script, a module, instructions with one stray byte).
func (u UnreadEntry) CouldChange() bool {
	return !u.Inert
}

// Tracked reports an entry that is part of what an extension is, for its identity and for
// telling that it changed: every entry except an inert folder of version control. Git rewrites
// its own files on commands that change nothing of the extension, and a copy of the same files
// without that folder (a download, an archive) is the same extension.
func (u UnreadEntry) Tracked() bool {
	return !u.Inert || u.Reason != UnreadSkippedFolder
}

// TrackedUnread are the unread entries that count for identity and change (UnreadEntry.Tracked).
func (b *Bundle) TrackedUnread() []UnreadEntry {
	if b == nil {
		return nil
	}
	out := make([]UnreadEntry, 0, len(b.Unread))
	for _, u := range b.Unread {
		if u.Tracked() {
			out = append(out, u)
		}
	}
	return out
}

// UnreadFiles is the number of files the unread entries of a bundle stand for, and whether
// there may be more. An inert entry is known, not unread.
func (b *Bundle) UnreadFiles() (n int, more bool) {
	if b == nil {
		return 0, false
	}
	for _, u := range b.Unread {
		if !u.CouldChange() {
			continue
		}
		n += max(u.Files, 1)
		more = more || u.More
	}
	return n, more
}

// CopyIncomplete reports a bundle a copy of which would not be the folder: the reading was cut
// short, or an entry was not opened (a link, a special file, a file or folder without permission).
func (b *Bundle) CopyIncomplete() bool {
	if b == nil || b.Truncated || len(b.Unfollowed) != 0 {
		return true
	}
	for _, u := range b.Unread {
		if u.Reason == UnreadFailed {
			return true
		}
	}
	return false
}

// UnreadCouldChange reports a bundle whose unread part could have changed what its files say: it was
// cut short, or an entry not read could (UnreadEntry.CouldChange).
func (b *Bundle) UnreadCouldChange() bool {
	if b == nil || b.Truncated {
		return b != nil
	}
	for _, u := range b.Unread {
		if u.CouldChange() {
			return true
		}
	}
	return false
}
