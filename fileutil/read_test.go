package fileutil

import (
	"bufio"
	"errors"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"
	"time"
)

// holdExclusively opens path in another process with no sharing at all, as a
// scanner may, and returns the function that closes it. Windows only.
// ReadWrite, because Windows lets other readers past a read-only holder.
func holdExclusively(t *testing.T, path string) (release func()) {
	t.Helper()
	cmd := exec.Command("powershell", "-NoProfile", "-NonInteractive", "-Command",
		`$f = [IO.File]::Open($env:HOLD_PATH, 'Open', 'ReadWrite', 'None'); 'held'; [void][Console]::In.ReadLine(); $f.Close()`)
	cmd.Env = append(os.Environ(), "HOLD_PATH="+path)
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
	if line, err := bufio.NewReader(out).ReadString('\n'); err != nil {
		in.Close()
		_ = cmd.Wait()
		t.Fatalf("the holder said %q: %v", line, err)
	}
	return func() {
		in.Close()
		_ = cmd.Wait()
	}
}

func TestReadFileRetriesAWindowsSharingViolation(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("sharing violations are Windows-only")
	}
	old := readRetry
	readRetry = 10 * time.Second
	t.Cleanup(func() { readRetry = old })

	path := filepath.Join(t.TempDir(), "config.json")
	if err := os.WriteFile(path, []byte("settings"), 0o600); err != nil {
		t.Fatal(err)
	}
	release := holdExclusively(t, path)
	if _, err := os.ReadFile(path); !sharingViolation(err) {
		release()
		t.Fatalf("os.ReadFile of a held file = %v, want a sharing violation (precondition)", err)
	}
	done := make(chan struct{})
	go func() {
		defer close(done)
		time.Sleep(50 * time.Millisecond)
		release()
	}()
	defer func() { <-done }()
	if got, err := ReadFile(path); err != nil || string(got) != "settings" {
		t.Fatalf("ReadFile = %q, %v, want the contents once the holder closes", got, err)
	}
}

// A hold that never ends is reported as itself, after readRetry.
func TestReadFileReturnsALastingSharingViolation(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("sharing violations are Windows-only")
	}
	path := filepath.Join(t.TempDir(), "config.json")
	if err := os.WriteFile(path, []byte("settings"), 0o600); err != nil {
		t.Fatal(err)
	}
	defer holdExclusively(t, path)()
	start := time.Now()
	if _, err := ReadFile(path); !sharingViolation(err) {
		t.Fatalf("ReadFile = %v, want the sharing violation", err)
	}
	if took := time.Since(start); took < readRetry {
		t.Errorf("ReadFile gave up after %v, want at least %v", took, readRetry)
	}
}

// Errors a retry can't clear return at once: a missing file is every first
// start, and a POSIX denial is never transient.
func TestReadFileReturnsLastingErrorsAtOnce(t *testing.T) {
	old := readRetry
	readRetry = 10 * time.Second
	t.Cleanup(func() { readRetry = old })

	path := filepath.Join(t.TempDir(), "f")
	start := time.Now()
	if _, err := ReadFile(path); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("ReadFile of a missing file = %v, want fs.ErrNotExist", err)
	}
	if runtime.GOOS != "windows" && os.Geteuid() != 0 {
		if err := os.WriteFile(path, nil, 0); err != nil {
			t.Fatal(err)
		}
		if _, err := ReadFile(path); !errors.Is(err, fs.ErrPermission) {
			t.Fatalf("ReadFile of a 0000 file = %v, want fs.ErrPermission", err)
		}
	}
	if took := time.Since(start); took > 5*time.Second {
		t.Errorf("ReadFile took %v, want no retry", took)
	}
}
