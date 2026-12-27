package fetch

import (
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"testing"

	"github.com/gitua-dev/purrmit/internal/env/envtest"
)

// The README names every host purrmit talks to, and no other, in both languages: it is a promise.
func TestReadmeNamesEveryHost(t *testing.T) {
	host := regexp.MustCompile("`([a-z0-9-]+(?:\\.[a-z0-9-]+)+)`")
	for file, section := range map[string]*regexp.Regexp{
		"README.md":    regexp.MustCompile(`(?s)Connects only to nine hosts.*?It sends`),
		"README.uk.md": regexp.MustCompile(`(?s)звертається лише до дев'яти адрес.*?Запити мають`),
	} {
		data, err := os.ReadFile(filepath.Join(envtest.RepoRoot(t), file))
		if err != nil {
			t.Fatal(err)
		}
		var got, want []string
		for _, m := range host.FindAllSubmatch(section.Find(data), -1) {
			got = append(got, string(m[1]))
		}
		for h := range allowedHosts {
			want = append(want, h)
		}
		slices.Sort(got)
		slices.Sort(want)
		if len(want) != 9 || !slices.Equal(got, want) {
			t.Errorf("%s names %v, the client allows %v", file, got, want)
		}
	}
}
