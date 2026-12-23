// Package secret seals short strings (saved passwords) at rest: AES-256-GCM
// under a random key kept in its own owner-only file, with additional
// authenticated data binding each sealed value to what it belongs to.
//
// The key lives beside the file holding the sealed values, so a leak of that
// file alone doesn't expose them. It does not protect against full read
// access to the user's home directory, where both files are readable; an OS
// secret store (Credential Manager, Keychain, Secret Service) would close
// that gap.
//
// The AAD defends against *write* access becoming exfiltration. A caller
// binds each value to the fields deciding where the secret is sent (server,
// port, user, auth method, transport settings): otherwise someone able to edit
// the config could copy a production password onto an entry pointing at their
// own host and have the application dial out with it, never decrypting
// anything. GCM verifies the AAD on Open, so a moved or retargeted value fails
// to open. Which fields to bind, and any versioning of that choice, is the
// caller's: Seal and Open take the AAD as bytes.
package secret

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/radix29/gokit/fileutil"
)

// KeySize is the length of a key in bytes: AES-256.
const KeySize = 32

// KeySizeError is a key file that exists but is not KeySize bytes. Its
// message tells the user what to do, so a caller can show it as is.
type KeySizeError struct {
	Path string
	Size int
}

func (e *KeySizeError) Error() string {
	return fmt.Sprintf("key file %s is %d bytes, expected %d — "+
		"restore it from a backup or delete it to start over (everything sealed with it will be lost)",
		e.Path, e.Size, KeySize)
}

// LoadOrCreateKey reads the key at path, generating and persisting a new
// random one (0600, its directory created 0700) when the file does not exist.
//
// A key file that exists but isn't KeySize bytes is a *KeySizeError, not a reason to generate a fresh one: overwriting it would
// destroy the only thing that can open what was sealed under it. Failing
// leaves the file in place to be restored or removed by hand.
func LoadOrCreateKey(path string) ([]byte, error) {
	if key, err := ReadKey(path); !errors.Is(err, fs.ErrNotExist) {
		return key, err
	}

	key := make([]byte, KeySize)
	if _, err := io.ReadFull(rand.Reader, key); err != nil {
		return nil, err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return nil, err
	}
	// Atomic and flushed (see fileutil.WriteAtomic), with more at stake than
	// for the config itself: a caller creates the key before the ciphertext
	// that depends on it, so a crash leaving the config durable and the key
	// absent or short hits ReadKey's size refusal next run, and every sealed
	// value is lost for good.
	//
	// Create-if-absent, not replace: two instances starting on a fresh profile
	// both get here. A replacing write would leave the later key on disk while
	// the earlier instance keeps sealing with its own, making everything it
	// saves unopenable. The loser adopts the winner's key.
	created, err := fileutil.CreateAtomic(path, key, 0o600)
	if err != nil {
		return nil, err
	}
	if !created {
		return ReadKey(path)
	}
	return key, nil
}

// ReadKey reads an existing key file, never creating one: an error wrapping
// fs.ErrNotExist when there is none, a *KeySizeError when it isn't KeySize
// bytes (see LoadOrCreateKey).
func ReadKey(path string) ([]byte, error) {
	key, err := fileutil.ReadFile(path)
	switch {
	case err != nil:
		return nil, err
	case len(key) != KeySize:
		return nil, &KeySizeError{Path: path, Size: len(key)}
	}
	return key, nil
}

// Seal AES-256-GCM-encrypts plaintext under key, authenticating aad with it,
// and returns base64(nonce || ciphertext) with a random nonce. An empty
// plaintext seals to "", so an unset secret stays visibly unset on disk.
//
// A caller versioning its AAD prepends its own marker ("v2:") to the result
// and strips it before Open; the encoding never produces a colon.
func Seal(key []byte, plaintext string, aad []byte) (string, error) {
	if plaintext == "" {
		return "", nil
	}
	gcm, err := newGCM(key)
	if err != nil {
		return "", err
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return "", err
	}
	return base64.StdEncoding.EncodeToString(gcm.Seal(nonce, nonce, []byte(plaintext), aad)), nil
}

// Open reverses Seal. Anything that doesn't decode and authenticate under key
// and aad (a hand edit, a replaced key file, a value moved from another
// entry) returns ("", false). A value sealed empty, "", is ("", true):
// nothing failed.
//
// The bool exists to prevent data loss: with "" alone, a caller re-sealing on
// save writes an empty secret over the ciphertext that failed to open,
// destroying a copy a restored key file or undone hand edit could still
// recover. On false, keep the original sealed text and write it back as is.
func Open(key []byte, sealed string, aad []byte) (string, bool) {
	if sealed == "" {
		return "", true
	}
	raw, err := base64.StdEncoding.DecodeString(sealed)
	if err != nil {
		return "", false
	}
	gcm, err := newGCM(key)
	if err != nil {
		return "", false
	}
	if len(raw) < gcm.NonceSize() {
		return "", false
	}
	nonce, ciphertext := raw[:gcm.NonceSize()], raw[gcm.NonceSize():]
	plaintext, err := gcm.Open(nil, nonce, ciphertext, aad)
	if err != nil {
		return "", false
	}
	return string(plaintext), true
}

func newGCM(key []byte) (cipher.AEAD, error) {
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	return cipher.NewGCM(block)
}
