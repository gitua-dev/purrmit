package textfile

import (
	"bytes"
	"io/fs"
	"path"
	"strings"
)

// Data files. Sounds, videos, fonts, office documents and PDF files come with skills as
// material: templates, previews, music, the fonts of a slide. No app runs them, and their
// formats are not parsed whole, so purrmit does not read them; a file is data, and so inert
// (model.UnreadEntry.Inert), when its name has one of these extensions, it has no executable
// bit and its first bytes are the signature of that very format. A name alone never makes a
// file data. Whether a text of the extension runs it is decided over the whole bundle
// (MarkPointed): a data file a script runs is a program like any other. Archives (.zip, .tar)
// are not data: unpacking one is the usual way to bring files in.

// DataHeadBytes is how much of a data file is read: its signature and the start of its byte
// view.
const DataHeadBytes = 4 << 10

// dataFormats maps the extensions of data files to the signatures their first bytes start with.
var dataFormats = func() map[string]func([]byte) bool {
	prefix := func(sigs ...string) func([]byte) bool {
		return func(b []byte) bool {
			for _, s := range sigs {
				if bytes.HasPrefix(b, []byte(s)) {
					return true
				}
			}
			return false
		}
	}
	riff := func(kind string) func([]byte) bool {
		return func(b []byte) bool { return len(b) >= 12 && string(b[:4]) == "RIFF" && string(b[8:12]) == kind }
	}
	// ISO media (MP4, MOV, M4A, HEIC, AVIF): a box "ftyp" after its 4-byte size.
	ftyp := func(b []byte) bool { return len(b) >= 12 && string(b[4:8]) == "ftyp" }
	mp3 := func(b []byte) bool {
		return bytes.HasPrefix(b, []byte("ID3")) || len(b) >= 2 && b[0] == 0xFF && b[1]&0xE0 == 0xE0
	}
	aac := func(b []byte) bool { return len(b) >= 2 && b[0] == 0xFF && b[1]&0xF6 == 0xF0 }
	ebml := prefix("\x1a\x45\xdf\xa3")
	zip := prefix("PK\x03\x04")
	sfnt := prefix("\x00\x01\x00\x00", "true", "OTTO", "ttcf")
	tiff := prefix("II*\x00", "MM\x00*")
	return map[string]func([]byte) bool{
		".mp3": mp3, ".aac": aac, ".m4a": ftyp, ".wav": riff("WAVE"), ".ogg": prefix("OggS"),
		".oga": prefix("OggS"), ".opus": prefix("OggS"), ".flac": prefix("fLaC"),
		".mp4": ftyp, ".m4v": ftyp, ".mov": ftyp, ".webm": ebml, ".mkv": ebml, ".avi": riff("AVI "),
		".woff": prefix("wOFF"), ".woff2": prefix("wOF2"), ".ttf": sfnt, ".otf": sfnt, ".ttc": sfnt,
		".pdf":  prefix("%PDF-"),
		".docx": zip, ".xlsx": zip, ".pptx": zip, ".odt": zip, ".ods": zip, ".odp": zip, ".epub": zip,
		".bmp": prefix("BM"), ".tif": tiff, ".tiff": tiff, ".heic": ftyp, ".avif": ftyp, ".psd": prefix("8BPS"),
	}
}()

// DataName reports a name with the extension of a data file.
func DataName(name string) bool { return dataFormats[strings.ToLower(path.Ext(name))] != nil }

// DataFile reports a file that is data (see above): head is its first bytes.
func DataFile(name string, mode fs.FileMode, head []byte) bool {
	if mode&0o111 != 0 {
		return false
	}
	sig := dataFormats[strings.ToLower(path.Ext(name))]
	return sig != nil && sig(head)
}
