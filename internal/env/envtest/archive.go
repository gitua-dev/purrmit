package envtest

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"sort"
	"strings"
	"testing"
)

// Codeload builds a tarball in the shape codeload.github.com sends (the recorded
// tests/fixtures/archives/github_mysql_mcp_server_943ce83.tar.gz): a pax global header whose
// comment is the commit, then every file under "<repo>-<ref>/".
func Codeload(tb testing.TB, repo, ref, commit string, files map[string]string) []byte {
	tb.Helper()
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	if err := tw.WriteHeader(&tar.Header{Typeflag: tar.TypeXGlobalHeader, Name: "pax_global_header",
		PAXRecords: map[string]string{"comment": commit}, Format: tar.FormatPAX}); err != nil {
		tb.Fatal(err)
	}
	root := repo + "-" + strings.ReplaceAll(ref, "/", "-") + "/"
	names := make([]string, 0, len(files))
	for n := range files {
		names = append(names, n)
	}
	sort.Strings(names)
	for _, n := range names {
		data := files[n]
		if err := tw.WriteHeader(&tar.Header{Typeflag: tar.TypeReg, Name: root + n, Mode: 0o644, Size: int64(len(data)), Format: tar.FormatPAX}); err != nil {
			tb.Fatal(err)
		}
		if _, err := tw.Write([]byte(data)); err != nil {
			tb.Fatal(err)
		}
	}
	if err := tw.Close(); err != nil {
		tb.Fatal(err)
	}
	if err := gz.Close(); err != nil {
		tb.Fatal(err)
	}
	return buf.Bytes()
}
