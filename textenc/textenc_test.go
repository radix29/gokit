package textenc

import (
	"io"
	"strings"
	"testing"
	"unicode/utf16"
	"unicode/utf8"
)

// TestDecode covers every encoding Decode detects and both ways a decode can
// be lossy. lossy is the contract both callers act on — an editor warns, a
// command line refuses — so every case states it.
func TestDecode(t *testing.T) {
	for _, tt := range []struct {
		name  string
		in    []byte
		want  string
		enc   Encoding
		lossy bool
	}{
		{"plain utf-8", []byte("SELECT 1"), "SELECT 1", UTF8, false},
		{"utf-8 bom stripped", []byte(BOMUTF8 + "SELECT 1"), "SELECT 1", UTF8BOM, false},
		{"utf-16le surrogate pair", []byte{0xFF, 0xFE, 'A', 0, 0x3D, 0xD8, 0x00, 0xDE}, "A😀", UTF16LE, false},
		{"utf-16be", []byte{0xFE, 0xFF, 0, 'A', 0, 'B'}, "AB", UTF16BE, false},
		{"utf-32le", []byte{0xFF, 0xFE, 0, 0, 'a', 0, 0, 0, 'b', 0, 0, 0}, "ab", UTF32LE, false},
		{"utf-32be", []byte{0, 0, 0xFE, 0xFF, 0, 0, 0, 'a'}, "a", UTF32BE, false},
		{"utf-32 odd length", []byte{0xFF, 0xFE, 0, 0, 'a', 0, 0, 0, 1}, "a", UTF32LE, true},
		{"utf-32 surrogate", []byte{0xFF, 0xFE, 0, 0, 0x00, 0xD8, 0, 0}, "�", UTF32LE, true},
		{"utf-32 above max", []byte{0, 0, 0xFE, 0xFF, 0, 0x11, 0, 0}, "�", UTF32BE, true},
		{"utf-16le real char after mark", []byte{0xFF, 0xFE, 'a', 0, 'b', 0}, "ab", UTF16LE, false},
		{"empty", nil, "", UTF8, false},
		// A file in a single-byte encoding has no mark, so it is read as
		// UTF-8; the bytes come back untouched and the caller is told.
		{"latin-1 read as utf-8", []byte("caf\xe9"), "caf\xe9", UTF8, true},
		{"invalid utf-8 after bom", []byte(BOMUTF8 + "\xc3\x28"), "\xc3\x28", UTF8BOM, true},
		// The dangling byte is dropped rather than decoded as half a unit.
		{"utf-16 odd length", append(Encode("AB", UTF16LE), 0x41), "AB", UTF16LE, true},
		// Even byte length, so nothing but the surrogate scan catches these;
		// utf16.Decode alone would hand back U+FFFD unflagged.
		{"lone high surrogate", []byte{0xFF, 0xFE, 0x00, 0xD8}, "�", UTF16LE, true},
		{"lone low surrogate", []byte{0xFF, 0xFE, 0x00, 0xDC}, "�", UTF16LE, true},
		{"high surrogate then plain", []byte{0xFF, 0xFE, 0x00, 0xD8, 0x41, 0x00}, "�A", UTF16LE, true},
		{"big-endian lone high", []byte{0xFE, 0xFF, 0xD8, 0x00}, "�", UTF16BE, true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			text, enc, lossy := Decode(tt.in)
			if text != tt.want || enc != tt.enc || lossy != tt.lossy {
				t.Errorf("Decode(% x) = %q/%v/%v, want %q/%v/%v", tt.in, text, enc, lossy, tt.want, tt.enc, tt.lossy)
			}
		})
	}
}

// TestEncodeRoundTrips pins that what Decode reads, Encode writes back byte
// for byte — File > Save of an untouched file must not change it.
func TestEncodeRoundTrips(t *testing.T) {
	for _, enc := range []Encoding{UTF8, UTF8BOM, UTF16LE, UTF16BE, UTF32LE, UTF32BE} {
		for _, text := range []string{"", "SELECT N'café';\r\n", "PRINT N'🚀';"} {
			data := Encode(text, enc)
			got, gotEnc, lossy := Decode(data)
			if got != text || gotEnc != enc || lossy {
				t.Errorf("enc %v, %q: decoded %q/%v/%v", enc, text, got, gotEnc, lossy)
			}
		}
	}
}

// TestEncodeDecodeAtoms round-trips every sequence of up to three atoms — the
// characters that collide with a byte-order mark (U+FEFF, U+0000) and the
// line breaks an editor rewrites — through every encoding. The two documented
// exceptions are asserted, not skipped.
func TestEncodeDecodeAtoms(t *testing.T) {
	atoms := []string{"\uFEFF", "\x00", "\r", "\n", "\r\n", "\u2028", "🚀", "a"}
	texts, level := []string{""}, []string{""}
	for range 3 {
		var next []string
		for _, s := range level {
			for _, a := range atoms {
				next = append(next, s+a)
			}
		}
		texts, level = append(texts, next...), next
	}
	for _, enc := range []Encoding{UTF8, UTF8BOM, UTF16LE, UTF16BE, UTF32LE, UTF32BE} {
		for _, text := range texts {
			got, gotEnc, lossy := Decode(Encode(text, enc))
			wantEnc := enc
			switch {
			case enc == UTF8 && strings.HasPrefix(text, "\uFEFF"):
				wantEnc = UTF8BOM // written with a mark so the character survives
			case enc == UTF16LE && ambiguousUTF16LE(text):
				// Also valid UTF-32LE, which Decode prefers: the residual case.
				if gotEnc != UTF32LE || lossy {
					t.Errorf("UTF16LE %q: decoded %q/%v/%v, want clean UTF32LE", text, got, gotEnc, lossy)
				}
				continue
			}
			if got != text || gotEnc != wantEnc || lossy {
				t.Errorf("enc %v, %q: decoded %q/%v/%v, want %v", enc, text, got, gotEnc, lossy, wantEnc)
			}
		}
	}
}

// ambiguousUTF16LE reports whether text, written as UTF-16LE, is also clean
// UTF-32LE: it starts with U+0000 (so the bytes start FF FE 00 00) and the
// remaining code units pair up into valid scalars outside the unassigned
// planes 4–13.
func ambiguousUTF16LE(text string) bool {
	u := utf16.Encode([]rune(text))
	if len(u) == 0 || u[0] != 0 || (len(u)-1)%2 != 0 {
		return false
	}
	for i := 1; i < len(u); i += 2 {
		r := uint32(u[i+1])<<16 | uint32(u[i])
		if r > utf8.MaxRune || (r >= surrHighMin && r <= surrMax) || (r >= 0x40000 && r <= 0xDFFFF) {
			return false
		}
	}
	return true
}

// TestDecodeUTF32LEMarkAmbiguity pins how Decode reads FF FE 00 00, the mark
// UTF-16LE text starting with U+0000 shares with UTF-32LE.
func TestDecodeUTF32LEMarkAmbiguity(t *testing.T) {
	for _, tt := range []struct {
		name  string
		in    []byte
		want  string
		enc   Encoding
		lossy bool
	}{
		// Not valid UTF-32 (odd payload, scalar above U+10FFFF): UTF-16LE.
		{"nul lf", Encode("\x00\n", UTF16LE), "\x00\n", UTF16LE, false},
		{"nul then text", Encode("\x00SELECT", UTF16LE), "\x00SELECT", UTF16LE, false},
		// Valid UTF-32, but U+A0000 / U+D0061 are in unassigned planes:
		// UTF-16LE. The first was read as U+A0000, unflagged.
		{"nul nul lf", Encode("\x00\x00\n", UTF16LE), "\x00\x00\n", UTF16LE, false},
		{"nul a cr", Encode("\x00a\r", UTF16LE), "\x00a\r", UTF16LE, false},
		// A real UTF-32LE file in assigned planes stays UTF-32LE.
		{"utf-32 plane 0 and 1", Encode("a\n🚀", UTF32LE), "a\n🚀", UTF32LE, false},
		// Neither reading is clean: UTF-32LE, lossy, as before.
		{"bad both ways", []byte{0xFF, 0xFE, 0, 0, 'a', 0, 0, 0, 1}, "a", UTF32LE, true},
		// UTF-32 has an unassigned-plane scalar, UTF-16 a lone surrogate: UTF-32LE,
		// as decoded (not lossy — the scalar is valid).
		{"unassigned plane, lone surrogate", []byte{0xFF, 0xFE, 0, 0, 0x00, 0xD8, 5, 0}, "\U0005D800", UTF32LE, false},
		// The residual case: valid both ways, read as UTF-32LE.
		{"lone nul", Encode("\x00", UTF16LE), "", UTF32LE, false},
		{"three nuls", Encode("\x00\x00\x00", UTF16LE), "\x00", UTF32LE, false},
		{"nul a nul", Encode("\x00a\x00", UTF16LE), "a", UTF32LE, false},
	} {
		text, enc, lossy := Decode(tt.in)
		if text != tt.want || enc != tt.enc || lossy != tt.lossy {
			t.Errorf("%s: Decode(% x) = %q/%v/%v, want %q/%v/%v", tt.name, tt.in, text, enc, lossy, tt.want, tt.enc, tt.lossy)
		}
	}
}

// TestSkipUTF8BOM: the mark is dropped from the stream, and a stream without
// one — including one shorter than a mark — is read whole.
func TestSkipUTF8BOM(t *testing.T) {
	for in, want := range map[string]string{
		BOMUTF8 + `"Order Date",x`: `"Order Date",x`,
		"a,b":                      "a,b",
		"a":                        "a",
		"":                         "",
		BOMUTF8:                    "",
		BOMUTF16LE + "a":           BOMUTF16LE + "a",
	} {
		b, err := io.ReadAll(SkipUTF8BOM(strings.NewReader(in)))
		if err != nil || string(b) != want {
			t.Errorf("SkipUTF8BOM(%q) = %q, %v; want %q", in, b, err, want)
		}
	}
}

// TestDetectEOL: the majority decides, so one stray ending does not rewrite
// the file on Save; ties go CRLF, then LF, then CR.
func TestDetectEOL(t *testing.T) {
	for in, want := range map[string]EOL{
		"":               LF,
		"SELECT 1":       LF,
		"a\nb\n":         LF,
		"a\r\nb\r\n":     CRLF,
		"a\rb\r":         CR,
		"a\nb\r\nc\nd\n": LF,
		"a\r\nb\nc\r\n":  CRLF,
		"a\r\nb\n":       CRLF, // tie
		"a\r\nb\r":       CRLF, // tie
		"a\nb\r":         LF,   // tie
		"a\rb\rc\nd\r\n": CR,
		"a\r\rb\r\nc":    CR, // 2 lone CR, 1 CRLF
	} {
		if got := DetectEOL(in); got != want {
			t.Errorf("DetectEOL(%q) = %v, want %v", in, got, want)
		}
	}
}

// TestNormalizeEOLRoundTrips: every ending becomes LF, and WithEOL writes a
// pure file back byte for byte.
func TestNormalizeEOLRoundTrips(t *testing.T) {
	if got := NormalizeEOL("a\r\nb\rc\nd\r\r\n"); got != "a\nb\nc\nd\n\n" {
		t.Errorf("NormalizeEOL = %q", got)
	}
	for _, in := range []string{"a\nb\n", "a\r\nb\r\n", "a\rb\r", "a"} {
		if got := WithEOL(NormalizeEOL(in), DetectEOL(in)); got != in {
			t.Errorf("round trip of %q = %q", in, got)
		}
	}
}
