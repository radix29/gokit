package secret

import (
	"bytes"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
)

func testKey(t *testing.T) []byte {
	t.Helper()
	key, err := LoadOrCreateKey(filepath.Join(t.TempDir(), "app.key"))
	if err != nil {
		t.Fatal(err)
	}
	return key
}

func TestSealOpenRoundTrip(t *testing.T) {
	key := testKey(t)
	aad := []byte("srv\x00sa")
	for _, plaintext := range []string{"s3cr3t!", "pässwörd", strings.Repeat("x", 1000), "a:b"} {
		sealed, err := Seal(key, plaintext, aad)
		if err != nil {
			t.Fatalf("Seal(%q): %v", plaintext, err)
		}
		if sealed == plaintext || strings.Contains(sealed, ":") {
			t.Errorf("Seal(%q) = %q: plaintext unchanged or a colon a caller's prefix could collide with", plaintext, sealed)
		}
		if got, ok := Open(key, sealed, aad); !ok || got != plaintext {
			t.Errorf("Open(Seal(%q)) = (%q, %v)", plaintext, got, ok)
		}
	}
}

// Two seals of the same value differ: the nonce is random.
func TestSealIsNonDeterministic(t *testing.T) {
	key := testKey(t)
	a, _ := Seal(key, "same", nil)
	b, _ := Seal(key, "same", nil)
	if a == b {
		t.Error("two seals of the same plaintext are equal; the nonce is not random")
	}
}

func TestEmptySealsToEmptyAndOpensOK(t *testing.T) {
	key := testKey(t)
	if sealed, err := Seal(key, "", []byte("aad")); err != nil || sealed != "" {
		t.Errorf(`Seal("") = (%q, %v), want ("", nil)`, sealed, err)
	}
	if got, ok := Open(key, "", []byte("aad")); !ok || got != "" {
		t.Errorf(`Open("") = (%q, %v), want ("", true)`, got, ok)
	}
}

// Anything that fails to decode or authenticate is ("", false), never a
// partial plaintext or a panic.
func TestOpenFailsClosed(t *testing.T) {
	key := testKey(t)
	sealed, err := Seal(key, "s3cr3t!", []byte("bound"))
	if err != nil {
		t.Fatal(err)
	}
	cases := map[string]struct {
		key    []byte
		sealed string
		aad    []byte
	}{
		"not base64":    {key, "%%%not-base64%%%", []byte("bound")},
		"too short":     {key, "AAAA", []byte("bound")},
		"truncated":     {key, sealed[:len(sealed)-8], []byte("bound")},
		"other AAD":     {key, sealed, []byte("moved")},
		"no AAD":        {key, sealed, nil},
		"wrong key":     {testKey(t), sealed, []byte("bound")},
		"short key":     {key[:7], sealed, []byte("bound")},
		"plain garbage": {key, "c2VjcmV0", []byte("bound")},
	}
	for name, c := range cases {
		if got, ok := Open(c.key, c.sealed, c.aad); ok || got != "" {
			t.Errorf("%s: Open = (%q, %v), want (\"\", false)", name, got, ok)
		}
	}
}

func TestLoadOrCreateKeyGeneratesAndPersists(t *testing.T) {
	path := filepath.Join(t.TempDir(), "sub", "app.key")
	key1, err := LoadOrCreateKey(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(key1) != KeySize {
		t.Fatalf("len(key) = %d, want %d", len(key1), KeySize)
	}
	key2, err := LoadOrCreateKey(path)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(key1, key2) {
		t.Error("the second call returned a different key; it should reuse the persisted one")
	}
	if other := testKey(t); bytes.Equal(key1, other) {
		t.Error("two independently generated keys collided")
	}

	entries, err := os.ReadDir(filepath.Dir(path))
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 || entries[0].Name() != "app.key" {
		t.Fatalf("directory holds %v, want just app.key — a temp file was left behind", entries)
	}
	if runtime.GOOS != "windows" {
		info, _ := entries[0].Info()
		if info.Mode().Perm() != 0o600 {
			t.Errorf("key file mode = %v, want 0600", info.Mode().Perm())
		}
		if dir, _ := os.Stat(filepath.Dir(path)); dir.Mode().Perm() != 0o700 {
			t.Errorf("created directory mode = %v, want 0700", dir.Mode().Perm())
		}
	}
}

// A malformed existing key file is an error, not a reason to generate a new
// one — overwriting it would destroy the only way to open what it sealed.
func TestLoadOrCreateKeyRejectsWrongSizedKeyFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "app.key")
	truncated := []byte("only-sixteen-byt")
	if err := os.WriteFile(path, truncated, 0o600); err != nil {
		t.Fatal(err)
	}
	_, err := LoadOrCreateKey(path)
	if e, ok := errors.AsType[*KeySizeError](err); !ok || e.Size != 16 || !strings.Contains(err.Error(), "expected 32") {
		t.Fatalf("LoadOrCreateKey = %v, want a *KeySizeError for 16 bytes naming the expected size", err)
	}
	if after, _ := os.ReadFile(path); !bytes.Equal(after, truncated) {
		t.Errorf("key file was rewritten (%d bytes), want it left untouched for manual recovery", len(after))
	}
}

func TestReadKeyNeverCreates(t *testing.T) {
	path := filepath.Join(t.TempDir(), "app.key")
	if _, err := ReadKey(path); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("ReadKey of a missing file = %v, want fs.ErrNotExist", err)
	}
	if _, err := os.Stat(path); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("ReadKey created the key file (stat: %v)", err)
	}
}

// First run with several instances: all find no key and generate one.
// Exactly one key may end up in use, or a loser seals with a key that is no
// longer on disk.
func TestConcurrentFirstRunsAgreeOnOneKey(t *testing.T) {
	for range 20 {
		path := filepath.Join(t.TempDir(), "app.key")
		const n = 8
		keys := make([][]byte, n)
		errs := make([]error, n)
		var wg sync.WaitGroup
		for i := range n {
			wg.Go(func() { keys[i], errs[i] = LoadOrCreateKey(path) })
		}
		wg.Wait()
		onDisk, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		for i := range n {
			if errs[i] != nil {
				t.Fatalf("LoadOrCreateKey #%d: %v", i, errs[i])
			}
			if !bytes.Equal(keys[i], onDisk) {
				t.Fatalf("caller #%d got a key that is not the one on disk", i)
			}
		}
	}
}
