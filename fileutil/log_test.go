package fileutil

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

const testLogLimit = 64

func readString(t *testing.T, p string) string {
	t.Helper()
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func appendLog(t *testing.T, path, content string) {
	t.Helper()
	f, err := OpenLog(path, testLogLimit)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.WriteString(content); err != nil {
		t.Fatal(err)
	}
	f.Close()
}

// A log past the limit moves to .1 and a fresh one starts; one under it is
// appended to. Only one generation is kept.
func TestOpenLogRotatesOnlyPastTheLimit(t *testing.T) {
	path := filepath.Join(t.TempDir(), "app.log")

	appendLog(t, path, "small\n")
	appendLog(t, path, "more\n")
	if got := readString(t, path); got != "small\nmore\n" {
		t.Fatalf("a log under the limit was not appended to: %q", got)
	}
	if _, err := os.Stat(path + ".1"); !os.IsNotExist(err) {
		t.Fatalf("a log under the limit was rotated (stat .1: %v)", err)
	}

	exact := strings.Repeat("e", testLogLimit)
	if err := os.WriteFile(path, []byte(exact), 0o600); err != nil {
		t.Fatal(err)
	}
	appendLog(t, path, "!")
	if got := readString(t, path); got != exact+"!" {
		t.Fatalf("a log exactly at the limit was rotated: %q", got)
	}

	big := strings.Repeat("x", testLogLimit+1)
	if err := os.WriteFile(path, []byte(big), 0o600); err != nil {
		t.Fatal(err)
	}
	appendLog(t, path, "fresh\n")
	if got := readString(t, path); got != "fresh\n" {
		t.Errorf("after rotation the log holds %q, want only the new line", got)
	}
	if got := readString(t, path+".1"); got != big {
		t.Errorf(".1 holds %d bytes, want the %d-byte old log", len(got), len(big))
	}

	if err := os.WriteFile(path, []byte(big+"second"), 0o600); err != nil {
		t.Fatal(err)
	}
	appendLog(t, path, "third\n")
	if got := readString(t, path+".1"); got != big+"second" {
		t.Errorf("the second rotation did not replace .1 (%d bytes)", len(got))
	}
	fi, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS != "windows" && fi.Mode().Perm() != 0o600 {
		t.Errorf("fresh log mode = %v, want 0600", fi.Mode().Perm())
	}
}

// A log (and its .1) created 0644 by an older build comes back owner-only:
// OpenFile's 0600 applies only when it creates the file. The result is capped
// at 0600, never widened to it.
func TestOpenLogNarrowsAnOlderWorldReadableLog(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows has no group/other permission bits")
	}
	path := filepath.Join(t.TempDir(), "app.log")
	for _, p := range []string{path, path + ".1"} {
		if err := os.WriteFile(p, []byte("old\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.Chmod(p, 0o644); err != nil { // past the umask
			t.Fatal(err)
		}
	}
	appendLog(t, path, "")
	for _, p := range []string{path, path + ".1"} {
		fi, err := os.Stat(p)
		if err != nil {
			t.Fatal(err)
		}
		if fi.Mode().Perm() != 0o600 {
			t.Errorf("%s mode = %v, want 0600", filepath.Base(p), fi.Mode().Perm())
		}
	}

	if err := os.Chmod(path, 0o204); err != nil {
		t.Fatal(err)
	}
	appendLog(t, path, "")
	if fi, _ := os.Stat(path); fi.Mode().Perm() != 0o200 {
		t.Errorf("a 0204 log became %v, want 0200 (capped, not widened)", fi.Mode().Perm())
	}
}

// A rotation that fails (here: .1 is a non-empty directory, which no rename
// replaces) still opens the log for appending, but records why in the log
// itself rather than growing past the limit silently. The directory is left
// alone, not narrowed to 0600.
func TestOpenLogRecordsAFailedRotation(t *testing.T) {
	path := filepath.Join(t.TempDir(), "app.log")
	if err := os.MkdirAll(filepath.Join(path+".1", "keep"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(path+".1", 0o755); err != nil { // past the umask
		t.Fatal(err)
	}
	big := strings.Repeat("x", testLogLimit+1)
	if err := os.WriteFile(path, []byte(big), 0o600); err != nil {
		t.Fatal(err)
	}
	appendLog(t, path, "")
	got := readString(t, path)
	if !strings.HasPrefix(got, big) {
		t.Fatalf("the unrotated log lost its contents (%d bytes)", len(got))
	}
	if tail := got[len(big):]; !strings.Contains(tail, "log: rotating a") {
		t.Errorf("no warning recorded for the failed rotation; appended %q", tail)
	}
	if runtime.GOOS != "windows" {
		if fi, err := os.Stat(path + ".1"); err != nil || fi.Mode().Perm() != 0o755 {
			t.Errorf("the .1 directory was touched: %v, %v", fi.Mode(), err)
		}
	}
}
