package env

import (
	"bufio"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// Two opens of one lock file conflict also inside one process, and the lock is free again once
// its holder lets it go. The file stays.
func TestFileLockExcludesAnotherOpen(t *testing.T) {
	dir := t.TempDir()
	e := New(Options{Home: dir, WriteJail: dir})
	path := filepath.Join(dir, ".history.json.lock")
	first, err := e.TryLockFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := e.TryLockFile(path); !errors.Is(err, ErrLockBusy) {
		t.Fatalf("a second open: %v, want ErrLockBusy", err)
	}
	if err := first.Unlock(); err != nil {
		t.Fatal(err)
	}
	if err := first.Unlock(); err != nil {
		t.Fatalf("a second Unlock: %v", err)
	}
	second, err := e.TryLockFile(path)
	if err != nil {
		t.Fatalf("after the holder let go: %v", err)
	}
	defer func() { _ = second.Unlock() }()
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("the lock file: %v", err)
	}
}

// The lock is not taken outside the write jail, nor through a link at its place or on the way.
func TestFileLockStaysInItsPlace(t *testing.T) {
	jail, outside := t.TempDir(), t.TempDir()
	e := New(Options{Home: jail, WriteJail: jail})
	if _, err := e.TryLockFile(filepath.Join(outside, "x.lock")); !errors.Is(err, ErrOutsideJail) {
		t.Fatalf("outside the jail: %v", err)
	}
	if err := os.Symlink(outside, filepath.Join(jail, "away")); err != nil {
		t.Skipf("no links here: %v", err)
	}
	if _, err := e.TryLockFile(filepath.Join(jail, "away", "x.lock")); !errors.Is(err, ErrOutsideJail) {
		t.Fatalf("through a linked folder: %v", err)
	}
	if err := os.Symlink(filepath.Join(jail, "target"), filepath.Join(jail, "x.lock")); err != nil {
		t.Fatal(err)
	}
	if _, err := e.TryLockFile(filepath.Join(jail, "x.lock")); !errors.Is(err, errLockFileType) {
		t.Fatalf("a link at the lock's place: %v", err)
	}
	if _, err := os.Lstat(filepath.Join(jail, "target")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("the lock created the link's target: %v", err)
	}
	if err := os.Mkdir(filepath.Join(jail, "d.lock"), 0o700); err != nil {
		t.Fatal(err)
	}
	if _, err := e.TryLockFile(filepath.Join(jail, "d.lock")); !errors.Is(err, errLockFileType) {
		t.Fatalf("a folder at the lock's place: %v", err)
	}
}

// lockHelperVar names the lock file a helper process holds until its input closes.
const lockHelperVar = "PURRMIT_TEST_LOCK_HELPER"

// TestFileLockHelperProcess is not a test of its own: started by TestFileLockExcludesAnotherProcess,
// it holds the lock of the file it is given, says so, and lets it go when its input closes.
func TestFileLockHelperProcess(t *testing.T) {
	path := os.Getenv(lockHelperVar)
	if path == "" {
		t.Skip("helper process only")
	}
	dir := filepath.Dir(path)
	l, err := New(Options{Home: dir, WriteJail: dir}).TryLockFile(path)
	if err != nil {
		_, _ = os.Stdout.WriteString("error " + err.Error() + "\n")
		os.Exit(1)
	}
	_, _ = os.Stdout.WriteString("held\n")
	_, _ = bufio.NewReader(os.Stdin).ReadString('\n')
	_ = l.Unlock()
	os.Exit(0)
}

// Another process holding the lock keeps it from this one; once that process ends, without
// letting go itself, the system frees the lock.
func TestFileLockExcludesAnotherProcess(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, ".history.json.lock")
	self, err := os.Executable()
	if err != nil {
		t.Skip(err)
	}
	cmd := exec.Command(self, "-test.run=^TestFileLockHelperProcess$")
	cmd.Env = append(os.Environ(), lockHelperVar+"="+path)
	in, err := cmd.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	out, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = cmd.Process.Kill(); _ = cmd.Wait() }()
	line, err := bufio.NewReader(out).ReadString('\n')
	if err != nil || line != "held\n" {
		t.Fatalf("helper: %q, %v", line, err)
	}
	e := New(Options{Home: dir, WriteJail: dir})
	if _, err := e.TryLockFile(path); !errors.Is(err, ErrLockBusy) {
		t.Fatalf("under another process's lock: %v, want ErrLockBusy", err)
	}
	// The helper is killed, not asked: a process that dies holding the lock leaves none.
	if err := cmd.Process.Kill(); err != nil {
		t.Fatal(err)
	}
	_ = cmd.Wait()
	_ = in.Close()
	l, err := e.TryLockFile(path)
	if err != nil {
		t.Fatalf("after the holder died: %v", err)
	}
	_ = l.Unlock()
}
