package textfile

import (
	"bytes"
	"encoding/binary"
	"hash/crc32"
	"io/fs"
	"path"
	"sort"
	"strings"
)

// imageExtensions are the names an image purrmit can read through is saved under. Fonts, sounds,
// videos and other images are not read: their formats are not parsed, so such a file is never
// inert.
var imageExtensions = map[string]bool{
	".png": true, ".jpg": true, ".jpeg": true, ".gif": true, ".webp": true, ".ico": true, ".cur": true,
}

// Inert reports a file that is not text and is no part of what an extension does: an image, by
// what the file is, not by what it is called. All must hold: the name has the extension of an
// image (a name never makes a file inert, it only stops one that says otherwise), the file has no
// executable bit, and a parse of the whole file (data is all of it) accepts it as a PNG, a JPEG, a
// GIF, a WebP or an icon, with no part where a format keeps text the byte view does not show (a
// compressed PNG text chunk) or keeps a comment (JPEG, GIF), and nothing after its end. A file over the reading limit, cut,
// is not inert. Whether its bytes hold a command is decided by the command rules over its byte
// view (a file with one is never inert); whether a text of the extension runs it, over the whole
// bundle (MarkPointed).
func Inert(name string, mode fs.FileMode, data []byte) bool {
	if mode&0o111 != 0 || !ImageName(name) {
		return false
	}
	return Image(data)
}

// ImageName reports a name with the extension of an image purrmit can parse (imageExtensions).
func ImageName(name string) bool { return imageExtensions[strings.ToLower(path.Ext(name))] }

// Image reports bytes that a parse of the whole of them accepts as one image (Inert).
func Image(data []byte) bool {
	switch {
	case bytes.HasPrefix(data, pngSignature):
		return validPNG(data)
	case bytes.HasPrefix(data, []byte{0xFF, 0xD8}):
		return validJPEG(data)
	case bytes.HasPrefix(data, []byte("GIF87a")), bytes.HasPrefix(data, []byte("GIF89a")):
		return validGIF(data)
	case len(data) >= 12 && string(data[:4]) == "RIFF" && string(data[8:12]) == "WEBP":
		return validWebP(data)
	case bytes.HasPrefix(data, []byte{0, 0, 1, 0}), bytes.HasPrefix(data, []byte{0, 0, 2, 0}):
		return validICO(data)
	}
	return false
}

var pngSignature = []byte("\x89PNG\r\n\x1a\n")

// pngTextChunks are the chunks where a PNG keeps text or metadata. One whose bytes are the text
// itself (tEXt, eXIf, an iTXt that is not compressed) is let through: its text stands in the
// file's byte view, which the command rules read, and design tools and screenshots write such
// chunks into most PNGs. One that is compressed (zTXt, a compressed iTXt) hides its text from
// the byte view: a file with one is not inert.
var pngTextChunks = map[string]bool{"tEXt": true, "zTXt": true, "iTXt": true, "eXIf": true}

// pngTextHidden reports a text chunk whose text is not in its bytes as they stand: a zTXt, or an
// iTXt with its compression flag set or a keyword that does not end where the format says.
func pngTextHidden(name string, data []byte) bool {
	switch name {
	case "zTXt":
		return true
	case "iTXt":
		k := bytes.IndexByte(data, 0)
		return k < 1 || k > 79 || k+1 >= len(data) || data[k+1] != 0
	}
	return false
}

// validPNG walks every chunk of a PNG: the header chunk first, each chunk named by four letters,
// inside the file and with its checksum right, no compressed text chunk (pngTextChunks), and the
// end chunk last, empty, with no byte after it.
func validPNG(d []byte) bool {
	if !bytes.HasPrefix(d, pngSignature) {
		return false
	}
	at := len(pngSignature)
	for first := true; at+12 <= len(d); first = false {
		n := binary.BigEndian.Uint32(d[at:])
		if n > uint32(len(d)-at-12) {
			return false
		}
		end := at + 8 + int(n)
		name := string(d[at+4 : at+8])
		if !letters(d[at+4:at+8]) || pngTextChunks[name] && pngTextHidden(name, d[at+8:end]) || first != (name == "IHDR") ||
			crc32.ChecksumIEEE(d[at+4:end]) != binary.BigEndian.Uint32(d[end:]) {
			return false
		}
		at = end + 4
		if name == "IEND" {
			return n == 0 && at == len(d)
		}
	}
	return false
}

// letters reports bytes that are all ASCII letters.
func letters(b []byte) bool {
	for _, c := range b {
		if (c < 'a' || c > 'z') && (c < 'A' || c > 'Z') {
			return false
		}
	}
	return true
}

// validJPEG walks the markers of a JPEG from its start to its end marker: every segment inside
// the file, the coded image after each start of scan up to the next marker, no comment segment,
// and no byte after the end.
func validJPEG(d []byte) bool {
	if !bytes.HasPrefix(d, []byte{0xFF, 0xD8}) {
		return false
	}
	at := 2
	for {
		if at+2 > len(d) || d[at] != 0xFF {
			return false
		}
		// Fill bytes before a marker.
		for at+2 < len(d) && d[at+1] == 0xFF {
			at++
		}
		marker := d[at+1]
		at += 2
		switch {
		case marker == 0xD9:
			return at == len(d)
		case marker == 0xFE, marker == 0x00, marker == 0xD8, marker == 0xFF:
			// A comment, a stuffed byte or a second start outside the coded image.
			return false
		case marker == 0x01, marker >= 0xD0 && marker <= 0xD7:
			continue
		}
		if at+2 > len(d) {
			return false
		}
		n := int(binary.BigEndian.Uint16(d[at:]))
		if n < 2 || n > len(d)-at {
			return false
		}
		at += n
		if marker != 0xDA {
			continue
		}
		// The coded image runs to the next marker that is not a stuffed byte, a restart or a
		// fill byte.
		for ; ; at++ {
			if at+1 >= len(d) {
				return false
			}
			if d[at] == 0xFF && d[at+1] != 0 && d[at+1] != 0xFF && (d[at+1] < 0xD0 || d[at+1] > 0xD7) {
				break
			}
		}
	}
}

// validGIF walks the blocks of a GIF from its header to its trailer: images with their colour
// tables and data, graphic control and application extensions (a comment or a plain text
// extension is not let through), every block inside the file, no byte after the trailer.
func validGIF(d []byte) bool {
	if len(d) < 13 {
		return false
	}
	at := 13
	if flags := d[10]; flags&0x80 != 0 {
		at += 3 << (flags&7 + 1)
	}
	for at < len(d) {
		ok := false
		switch d[at] {
		case 0x3B:
			return at+1 == len(d)
		case 0x21:
			if at+2 > len(d) || d[at+1] != 0xF9 && d[at+1] != 0xFF {
				return false
			}
			at, ok = gifSubBlocks(d, at+2)
		case 0x2C:
			if at+11 > len(d) {
				return false
			}
			flags := d[at+9]
			at += 10
			if flags&0x80 != 0 {
				at += 3 << (flags&7 + 1)
			}
			if at >= len(d) || d[at] < 1 || d[at] > 11 {
				// The smallest code size of the image data.
				return false
			}
			at, ok = gifSubBlocks(d, at+1)
		}
		if !ok {
			return false
		}
	}
	return false
}

// gifSubBlocks skips the sub-blocks of a GIF block up to the empty one that ends them.
func gifSubBlocks(d []byte, at int) (int, bool) {
	for at < len(d) {
		n := int(d[at])
		at++
		if n == 0 {
			return at, true
		}
		at += n
	}
	return at, false
}

// webpChunks are the chunks of a WebP file.
var webpChunks = map[string]bool{
	"VP8 ": true, "VP8L": true, "VP8X": true, "ALPH": true, "ANIM": true, "ANMF": true, "ICCP": true, "EXIF": true, "XMP ": true,
}

// validWebP walks the chunks of a WebP file: the size its RIFF header gives is the size of the
// file, and the chunks, each one WebP knows, fill it to the end.
func validWebP(d []byte) bool {
	if len(d) < 20 || uint64(binary.LittleEndian.Uint32(d[4:]))+8 != uint64(len(d)) {
		return false
	}
	at := 12
	for at < len(d) {
		if at+8 > len(d) || !webpChunks[string(d[at:at+4])] {
			return false
		}
		n := uint64(binary.LittleEndian.Uint32(d[at+4:]))
		n += n & 1
		if n > uint64(len(d)-at-8) {
			return false
		}
		at += 8 + int(n)
	}
	return true
}

// validICO reads an icon or a cursor: its directory names the images, which fill the file after
// it with no gap and no overlap, each a PNG or a bitmap that passes.
func validICO(d []byte) bool {
	if len(d) < 6 {
		return false
	}
	n := int(binary.LittleEndian.Uint16(d[4:]))
	dir := 6 + 16*n
	if n == 0 || dir > len(d) {
		return false
	}
	type image struct{ at, size int }
	images := make([]image, 0, n)
	for i := range n {
		e := d[6+16*i:]
		size, at := binary.LittleEndian.Uint32(e[8:]), binary.LittleEndian.Uint32(e[12:])
		if uint64(at)+uint64(size) > uint64(len(d)) || size == 0 {
			return false
		}
		images = append(images, image{int(at), int(size)})
	}
	sort.Slice(images, func(i, j int) bool { return images[i].at < images[j].at })
	next := dir
	for i, im := range images {
		if i > 0 && im == images[i-1] {
			// Two entries for the same image.
			continue
		}
		data := d[im.at : im.at+im.size]
		if im.at != next || !validPNG(data) && !validDIB(data) {
			return false
		}
		next = im.at + im.size
	}
	return next == len(d)
}

// validDIB reads a bitmap of an icon (a bitmap without the header of a .bmp file): an info
// header of a known size, one plane, a known depth, no compression or bit fields, and the
// colours, the image and its mask that the header calls for. What follows them is zero bytes.
func validDIB(d []byte) bool {
	if len(d) < 40 {
		return false
	}
	header := int(binary.LittleEndian.Uint32(d))
	width, height := int32(binary.LittleEndian.Uint32(d[4:])), int32(binary.LittleEndian.Uint32(d[8:]))
	planes, depth := binary.LittleEndian.Uint16(d[12:]), int(binary.LittleEndian.Uint16(d[14:]))
	compression, used := binary.LittleEndian.Uint32(d[16:]), int64(binary.LittleEndian.Uint32(d[32:]))
	if header != 40 && header != 108 && header != 124 || planes != 1 || compression != 0 && compression != 3 ||
		width <= 0 || width > 1024 || height <= 0 || height > 2048 || height%2 != 0 || used > 256 {
		return false
	}
	switch depth {
	case 1, 4, 8, 16, 24, 32:
	default:
		return false
	}
	need := int64(header)
	if depth <= 8 {
		if used == 0 {
			used = 1 << depth
		}
		need += 4 * used
	} else if used != 0 {
		return false
	}
	if compression == 3 && header == 40 {
		need += 12
	}
	rows := int64(height / 2)
	need += rows * ((int64(width)*int64(depth) + 31) / 32 * 4)
	need += rows * ((int64(width) + 31) / 32 * 4)
	if need > int64(len(d)) {
		return false
	}
	for _, c := range d[need:] {
		if c != 0 {
			return false
		}
	}
	return true
}
