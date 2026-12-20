//go:build unix

package env_test

import (
	"errors"
	"os"
	"path/filepath"
	"syscall"
	"testing"
	"time"

	"github.com/gitua-dev/purrmit/internal/env"
	"github.com/gitua-dev/purrmit/internal/env/envtest"
)

// A settings file that is a pipe, or a link to one or to a terminal, is refused at once: a
// cloned project can carry such a link, and opening a pipe with no writer waits forever.
func TestReadRefusesWhatIsNotAFile(t *testing.T) {
	e := envtest.Home(t, "empty")
	fifo := filepath.Join(e.Home, "pipe.json")
	if err := syscall.Mkfifo(fifo, 0o600); err != nil {
		t.Skip("no named pipes here:", err)
	}
	link := filepath.Join(e.Home, ".mcp.json")
	if err := os.Symlink(fifo, link); err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{fifo, link, e.Home} {
		done := make(chan error, 1)
		go func() { _, err := e.ReadFile(p); done <- err }()
		select {
		case err := <-done:
			if !errors.Is(err, env.ErrNotRegular) {
				t.Errorf("%s: %v", p, err)
			}
		case <-time.After(5 * time.Second):
			t.Fatalf("%s: the read waits", p)
		}
	}
}

// The first part of a file is read the same way: a path swapped for a pipe, or for a link to one,
// after it was listed is refused at once, and a regular file still gives its first bytes.
func TestReadHeadRefusesWhatIsNotAFile(t *testing.T) {
	e := envtest.Home(t, "empty")
	fifo := filepath.Join(e.Home, "big.md")
	if err := syscall.Mkfifo(fifo, 0o600); err != nil {
		t.Skip("no named pipes here:", err)
	}
	link := filepath.Join(e.Home, "big-link.md")
	if err := os.Symlink(fifo, link); err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{fifo, link, e.Home} {
		done := make(chan error, 1)
		go func() { _, err := e.ReadFileHead(p, 16); done <- err }()
		select {
		case err := <-done:
			if !errors.Is(err, env.ErrNotRegular) {
				t.Errorf("%s: %v", p, err)
			}
		case <-time.After(5 * time.Second):
			// Let the waiting open go before failing.
			if w, err := os.OpenFile(fifo, os.O_WRONLY|syscall.O_NONBLOCK, 0); err == nil {
				_ = w.Close()
			}
			t.Fatalf("%s: the read waits", p)
		}
	}
	plain := filepath.Join(e.Home, "plain.md")
	if err := os.WriteFile(plain, []byte("0123456789abcdefXYZ"), 0o600); err != nil {
		t.Fatal(err)
	}
	if head, err := e.ReadFileHead(plain, 16); err != nil || string(head) != "0123456789abcdef" {
		t.Errorf("plain file: %q, %v", head, err)
	}
}
