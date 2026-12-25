package fetch

import (
	"archive/zip"
	"bytes"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/gitua-dev/purrmit/internal/model"
	"github.com/gitua-dev/purrmit/internal/textfile"
)

func TestArchiveBinaryLimitsAndDuplicates(t *testing.T) {
	font := "\x00" + strings.Repeat("font", textfile.MaxOtherBytes/4)
	image := "\x89PNG\x00"
	files := []model.BundleFile{
		{Path: "SKILL.md", Data: []byte("# Skill")},
		{Path: "assets/preview.png", Data: []byte("obsolete text")},
		{Path: "assets/preview.png", Data: []byte(image)},
		{Path: "assets/obsolete.png", Data: []byte(image)},
		{Path: "assets/obsolete.png", Data: []byte("latest text")},
		{Path: "assets/font.ttf", Data: []byte(font)},
	}
	for _, tc := range []struct {
		name  string
		build func(t *testing.T, files []model.BundleFile) []byte
	}{
		{"tar", func(t *testing.T, files []model.BundleFile) []byte {
			var entries []tarEntry
			for _, f := range files {
				entries = append(entries, tarEntry{name: "skill/" + f.Path, body: string(f.Data)})
			}
			return buildTar(t, entries)
		}},
		{"zip", func(t *testing.T, files []model.BundleFile) []byte {
			var entries []zipEntry
			for _, f := range files {
				entries = append(entries, zipEntry{name: f.Path, body: string(f.Data), method: zip.Deflate})
			}
			return buildZip(t, entries)
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			raw := tc.build(t, files)
			opts := ArchiveOptions{KeepBinary: true}
			b, info, err := ReadArchive(ctxBG, bytes.NewReader(raw), "", opts)
			if err != nil {
				t.Fatal(err)
			}
			if b.Truncated || !b.Skipped || info.Duplicates != 2 || !slices.Equal(info.BinaryFiles, []string{"assets/font.ttf", "assets/preview.png"}) {
				t.Fatalf("truncated=%v skipped=%v info=%+v", b.Truncated, b.Skipped, info)
			}
			if len(b.Binary) != 2 || b.Binary[0].Path != "assets/font.ttf" || string(b.Binary[0].Data) != font ||
				b.Binary[1].Path != "assets/preview.png" || string(b.Binary[1].Data) != image {
				t.Fatal("binary bytes or paths changed")
			}
			if b.File("assets/preview.png") != nil || string(b.File("assets/obsolete.png").Data) != "latest text" {
				t.Fatal("duplicate did not replace previous content")
			}

			// Duplicate bytes count towards the total even when only the last copy can survive.
			large := model.BundleFile{Path: "assets/font.ttf", Data: []byte("\x00" + strings.Repeat("x", MaxUnpackedBytes/2))}
			_, _, err = ReadArchive(ctxBG, bytes.NewReader(tc.build(t, []model.BundleFile{large, large})), "", opts)
			var size *TooLargeError
			if !errors.As(err, &size) || size.Limit != LimitUnpacked {
				t.Fatalf("unpacked limit: %v", err)
			}
		})
	}
}
