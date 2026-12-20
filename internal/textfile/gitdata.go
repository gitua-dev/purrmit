package textfile

import (
	"bytes"
	"compress/zlib"
	"crypto/sha1"
	"crypto/sha256"
	"encoding/binary"
	"io"
	"strconv"
)

// MaxGitInflate bounds the bytes that the objects of one data file of git inflate to when its
// layout is checked: past it the file is not read.
const MaxGitInflate = 64 << 20

// hashSizes are the sizes of an object name in git: SHA-1 and SHA-256.
var hashSizes = []int{sha1.Size, sha256.Size}

// checksumTrailer reports bytes that end with the hash of all that comes before it, of the given
// size: the trailer every data file of git has.
func checksumTrailer(d []byte, h int) bool {
	if len(d) < h {
		return false
	}
	body, sum := d[:len(d)-h], d[len(d)-h:]
	switch h {
	case sha1.Size:
		s := sha1.Sum(body)
		return bytes.Equal(s[:], sum)
	case sha256.Size:
		s := sha256.Sum256(body)
		return bytes.Equal(s[:], sum)
	}
	return false
}

// validIndex reads an index (or a shared index) of git, versions 2 to 4: the number of entries
// its header gives, each with its fixed fields, its name and its padding, then extensions, each
// with a size that fits, up to the checksum trailer.
func validIndex(d []byte) bool {
	if len(d) < 12 || !bytes.HasPrefix(d, []byte("DIRC")) {
		return false
	}
	version := binary.BigEndian.Uint32(d[4:])
	if version < 2 || version > 4 {
		return false
	}
	n := binary.BigEndian.Uint32(d[8:])
	for _, h := range hashSizes {
		if len(d) >= 12+h && indexBody(d[:len(d)-h], version, n, h) && checksumTrailer(d, h) {
			return true
		}
	}
	return false
}

// indexBody reads the entries and extensions of an index, without its trailer.
func indexBody(d []byte, version, n uint32, h int) bool {
	fixed := 40 + h + 2
	if uint64(n) > uint64(len(d)/fixed) {
		return false
	}
	at := 12
	var prev []byte
	for range n {
		start := at
		if at+fixed > len(d) {
			return false
		}
		flags := binary.BigEndian.Uint16(d[at+40+h:])
		at += fixed
		if flags&0x4000 != 0 {
			// An extended entry has two more bytes of flags.
			if version < 3 || at+2 > len(d) {
				return false
			}
			at += 2
		}
		size := int(flags & 0xFFF)
		if version == 4 {
			// The name is the previous one, cut by a number of bytes, and a new end.
			strip, k, ok := gitVarint(d[at:])
			if !ok || strip > uint64(len(prev)) {
				return false
			}
			at += k
			end := bytes.IndexByte(d[at:], 0)
			if end < 0 {
				return false
			}
			prev = append(prev[:len(prev)-int(strip)], d[at:at+end]...)
			at += end + 1
			if len(prev) == 0 || size < 0xFFF && size != len(prev) {
				return false
			}
			continue
		}
		end := bytes.IndexByte(d[at:], 0)
		if end <= 0 || size < 0xFFF && size != end {
			return false
		}
		at += end
		// One to eight zero bytes pad the entry to a multiple of eight.
		padded := start + (at-start+8)&^7
		if padded > len(d) || bytes.ContainsFunc(d[at:padded], func(r rune) bool { return r != 0 }) {
			return false
		}
		at = padded
	}
	return gitExtensions(d, at)
}

// gitExtensions reads the extensions of an index from at to the end: a name of four bytes and a
// size that fits.
func gitExtensions(d []byte, at int) bool {
	for at < len(d) {
		if at+8 > len(d) {
			return false
		}
		size := binary.BigEndian.Uint32(d[at+4:])
		if uint64(size) > uint64(len(d)-at-8) {
			return false
		}
		at += 8 + int(size)
	}
	return at == len(d)
}

// gitVarint decodes a number as git writes offsets and name cuts: seven bits a byte, high byte
// first, one added at each continuation.
func gitVarint(b []byte) (v uint64, n int, ok bool) {
	if len(b) == 0 {
		return 0, 0, false
	}
	c := b[0]
	v = uint64(c & 0x7F)
	n = 1
	for c&0x80 != 0 {
		if n >= len(b) || v >= 1<<56 {
			return 0, 0, false
		}
		c = b[n]
		n++
		v = (v+1)<<7 | uint64(c&0x7F)
	}
	return v, n, true
}

// validPack reads a pack, versions 2 and 3: the number of objects its header gives, each with
// its type and size, a delta with its base, and its data that inflates to exactly that size
// with its own checksum, and nothing between the last object and the checksum trailer.
func validPack(d []byte) bool {
	if len(d) < 12 || !bytes.HasPrefix(d, []byte("PACK")) {
		return false
	}
	if v := binary.BigEndian.Uint32(d[4:]); v != 2 && v != 3 {
		return false
	}
	n := binary.BigEndian.Uint32(d[8:])
	for _, h := range hashSizes {
		if len(d) >= 12+h && checksumTrailer(d, h) && packBody(d[:len(d)-h], n, h) {
			return true
		}
	}
	return false
}

// packBody reads the objects of a pack, without its trailer.
func packBody(d []byte, n uint32, h int) bool {
	// An object takes at least a byte of header and the eight bytes of an empty zlib stream.
	if uint64(n) > uint64(len(d)/9) {
		return false
	}
	at := 12
	var inflated uint64
	z := &inflater{}
	for range n {
		start := at
		if at >= len(d) {
			return false
		}
		c := d[at]
		at++
		kind := c >> 4 & 7
		size := uint64(c & 0x0F)
		for shift := 4; c&0x80 != 0; shift += 7 {
			if at >= len(d) || shift > 57 {
				return false
			}
			c = d[at]
			at++
			size |= uint64(c&0x7F) << shift
		}
		switch kind {
		case 1, 2, 3, 4:
			// A commit, a tree, a blob, a tag.
		case 6:
			// A delta against an object earlier in the pack.
			offset, k, ok := gitVarint(d[at:])
			if !ok || offset == 0 || offset > uint64(start-12) {
				return false
			}
			at += k
		case 7:
			// A delta against an object named by its hash.
			if at+h > len(d) {
				return false
			}
			at += h
		default:
			return false
		}
		if inflated += size; inflated > MaxGitInflate {
			return false
		}
		end, ok := z.exactly(d, at, size)
		if !ok {
			return false
		}
		at = end
	}
	return at == len(d)
}

// inflater inflates zlib streams one after the other, with one reader.
type inflater struct {
	r  io.ReadCloser
	br bytes.Reader
}

// exactly inflates the zlib stream that starts at d[at:] and reports where it ends: ok only
// when it inflates to exactly size bytes and its checksum is right.
func (z *inflater) exactly(d []byte, at int, size uint64) (int, bool) {
	z.br.Reset(d[at:])
	var err error
	if z.r == nil {
		z.r, err = zlib.NewReader(&z.br)
	} else {
		err = z.r.(zlib.Resetter).Reset(&z.br, nil)
	}
	if err != nil {
		return 0, false
	}
	// The bytes reader is read byte by byte by the inflater: what it has left is what follows
	// the stream.
	got, err := io.Copy(io.Discard, io.LimitReader(z.r, int64(size)+1))
	if err != nil || uint64(got) != size {
		return 0, false
	}
	return len(d) - z.br.Len(), true
}

// gitObjectTypes are the types of a loose object.
var gitObjectTypes = map[string]bool{"blob": true, "tree": true, "commit": true, "tag": true}

// validLoose reads a loose object: one zlib stream that fills the file and inflates to
// "<type> <size>", a zero byte, and exactly size bytes.
func validLoose(d []byte) bool {
	z := &inflater{}
	z.br.Reset(d)
	r, err := zlib.NewReader(&z.br)
	if err != nil {
		return false
	}
	var header []byte
	one := make([]byte, 1)
	for {
		n, err := r.Read(one)
		if n == 1 && one[0] == 0 {
			break
		}
		if n == 1 && len(header) < 32 {
			header = append(header, one[0])
			continue
		}
		if n == 1 || err != nil {
			return false
		}
	}
	kind, number, ok := bytes.Cut(header, []byte(" "))
	if !ok || !gitObjectTypes[string(kind)] || len(number) == 0 || number[0] == '0' && len(number) > 1 {
		return false
	}
	size, err := strconv.ParseUint(string(number), 10, 63)
	if err != nil || size > MaxGitInflate {
		return false
	}
	got, err := io.Copy(io.Discard, io.LimitReader(r, int64(size)+1))
	return err == nil && uint64(got) == size && z.br.Len() == 0
}

// validIdx reads the index of a pack, version 2: a fan-out table that only grows, the names,
// checksums and offsets of as many objects as its last entry says, the large offsets its offsets
// call for, and the two checksums, the last of them over the file.
func validIdx(d []byte) bool {
	const fanout = 8 + 256*4
	if len(d) < fanout || !bytes.HasPrefix(d, []byte("\xfftOc\x00\x00\x00\x02")) {
		return false
	}
	var n uint32
	for i := range 256 {
		v := binary.BigEndian.Uint32(d[8+4*i:])
		if v < n {
			return false
		}
		n = v
	}
	for _, h := range hashSizes {
		offsets := uint64(fanout) + uint64(n)*uint64(h+4)
		if offsets+uint64(n)*4+uint64(2*h) > uint64(len(d)) {
			continue
		}
		large := uint64(0)
		for i := range uint64(n) {
			if d[offsets+4*i]&0x80 != 0 {
				large++
			}
		}
		if offsets+uint64(n)*4+large*8+uint64(2*h) == uint64(len(d)) && checksumTrailer(d, h) {
			return true
		}
	}
	return false
}

// hashOf is the size of the object names a file of git says it uses: 1 for SHA-1, 2 for SHA-256.
func hashOf(id uint32) int {
	switch id {
	case 1:
		return sha1.Size
	case 2:
		return sha256.Size
	}
	return 0
}

// validTable reads the reverse index or the modification times of a pack: a header of twelve
// bytes (magic, version 1, hash), a table of four-byte entries, the checksum of the pack and the
// checksum of the file. In a reverse index every entry is a position in the table.
func validTable(d []byte, magic string) bool {
	if len(d) < 12 || !bytes.HasPrefix(d, []byte(magic)) || binary.BigEndian.Uint32(d[4:]) != 1 {
		return false
	}
	h := hashOf(binary.BigEndian.Uint32(d[8:]))
	if h == 0 || len(d) < 12+2*h || (len(d)-12-2*h)%4 != 0 {
		return false
	}
	n := uint32((len(d) - 12 - 2*h) / 4)
	if magic == "RIDX" {
		for at := 12; at < 12+4*int(n); at += 4 {
			if binary.BigEndian.Uint32(d[at:]) >= n {
				return false
			}
		}
	}
	return checksumTrailer(d, h)
}

// validChunked reads a file of chunks (a commit graph, a multi-pack index): its header, a table
// of contents whose offsets start right after it, only grow and end where the checksum trailer
// starts, and the trailer.
func validChunked(d []byte, magic string) bool {
	header := 8
	if magic == "MIDX" {
		header = 12
	}
	if len(d) < header || !bytes.HasPrefix(d, []byte(magic)) || d[4] != 1 && (magic != "MIDX" || d[4] != 2) {
		return false
	}
	h := hashOf(uint32(d[5]))
	chunks := int(d[6])
	toc := header + 12*(chunks+1)
	if h == 0 || chunks == 0 || toc+h > len(d) {
		return false
	}
	prev := uint64(toc)
	for i := 0; i <= chunks; i++ {
		e := d[header+12*i:]
		id, offset := binary.BigEndian.Uint32(e), binary.BigEndian.Uint64(e[4:])
		if (id == 0) != (i == chunks) || offset < prev || i == 0 && offset != prev {
			return false
		}
		prev = offset
	}
	return prev == uint64(len(d)-h) && checksumTrailer(d, h)
}
