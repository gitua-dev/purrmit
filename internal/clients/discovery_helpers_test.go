package clients

import (
	"encoding/json"
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gitua-dev/purrmit/internal/env"
	"github.com/gitua-dev/purrmit/internal/env/envtest"
	"github.com/gitua-dev/purrmit/internal/model"
)

// discoverApp runs the discovery of one registered app.
func discoverApp(t *testing.T, e *env.Env, id model.ClientID) AppResult {
	t.Helper()
	for _, c := range Registry {
		if c.Spec.ID == id {
			return DiscoverOne(e, c)
		}
	}
	t.Fatalf("app %q is not registered", id)
	return AppResult{}
}

// describe renders a record on one line so tables can assert whole records. A literal value is
// shown as "lit" (its text must never be printed), a reference as "ref:<what the file holds>".
func describe(ext model.Extension) string {
	var b strings.Builder
	fmt.Fprintf(&b, "%s %s %s %s", ext.Kind.Code(), ext.Name, ext.State.Code(), ext.Scope.Code())
	if l := ext.Launch; l != nil {
		fmt.Fprintf(&b, " | %s", strings.TrimSpace(l.Command+" "+strings.Join(l.Args, " ")))
		b.WriteString(describeVars(l.Env))
	}
	if r := ext.Remote; r != nil {
		fmt.Fprintf(&b, " | %s %s", r.Transport, r.Host())
		b.WriteString(describeVars(r.Headers))
	}
	return b.String()
}

func describeVars(vars []model.EnvVar) string {
	var b strings.Builder
	for _, v := range vars {
		if v.Reference {
			fmt.Fprintf(&b, " %s=ref:%s", v.Name, v.Value.Reveal())
		} else {
			fmt.Fprintf(&b, " %s=lit", v.Name)
		}
	}
	return b.String()
}

func describeAll(exts []model.Extension) []string {
	out := make([]string, 0, len(exts))
	for _, ext := range exts {
		out = append(out, describe(ext))
	}
	return out
}

// asText prints a record every way the program could (JSON and the fmt verbs) so a test can look
// for leaked secrets in the result.
func asText(t *testing.T, ext model.Extension) string {
	t.Helper()
	raw, err := json.Marshal(ext)
	if err != nil {
		t.Fatal(err)
	}
	return string(raw) + fmt.Sprintf(" %v %+v %v %+v", ext, ext, ext.Launch, ext.Remote)
}

// lookedAt returns what discovery found at a path, and whether it looked there at all.
func lookedAt(res AppResult, path string) (LookStatus, bool) {
	for _, l := range res.Looked {
		if l.Path == path {
			return l.Status, true
		}
	}
	return 0, false
}

// move relocates a file of the fixture home (paths relative to the home) to where another
// system keeps it, so the layouts of macOS and Windows are tested with the same real samples.
func move(t *testing.T, e *env.Env, from, to string) {
	t.Helper()
	src := filepath.Join(e.Home, filepath.FromSlash(from))
	dst := filepath.Join(e.Home, filepath.FromSlash(to))
	if err := e.MkdirAll(filepath.Dir(dst), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := e.Rename(src, dst); err != nil {
		t.Fatal(err)
	}
}

// write puts a file into the home at test time (content that depends on the temporary paths).
func write(t *testing.T, e *env.Env, path string, data string) {
	t.Helper()
	if err := e.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := e.WriteFileAtomic(path, []byte(data), 0o600); err != nil {
		t.Fatal(err)
	}
}

// startIn makes the environment start in a folder of the home (relative path).
func startIn(rel string) envtest.Option {
	return func(o *env.Options) { o.Cwd = filepath.Join(o.Home, filepath.FromSlash(rel)) }
}

// at returns a path inside the home of the environment.
func at(e *env.Env, rel string) string { return filepath.Join(e.Home, filepath.FromSlash(rel)) }
