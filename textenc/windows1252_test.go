package textenc

import "testing"

// Every byte must survive a decode and an encode, the undefined ones included:
// an editor saves the whole file back.
func TestWindows1252RoundTripsEveryByte(t *testing.T) {
	data := make([]byte, 256)
	for i := range data {
		data[i] = byte(i)
	}
	text := DecodeWindows1252(data)
	if !CanEncode(text, Windows1252) {
		t.Error("CanEncode refused text that was decoded from Windows-1252")
	}
	if got := Encode(text, Windows1252); string(got) != string(data) {
		t.Errorf("round trip = % x", got)
	}
}

func TestWindows1252Characters(t *testing.T) {
	const bytes, text = "caf\xe9 \x80 \x93x\x94 \x9f", "café € “x” Ÿ"
	if got := DecodeWindows1252([]byte(bytes)); got != text {
		t.Errorf("decoded %q, want %q", got, text)
	}
	if got := string(Encode(text, Windows1252)); got != bytes {
		t.Errorf("encoded %q, want %q", got, bytes)
	}
}

func TestCanEncode(t *testing.T) {
	for _, r := range []string{"日", "\u0080", "\uFFFD", "Ā"} {
		if CanEncode(r, Windows1252) {
			t.Errorf("CanEncode(%q, Windows1252) = true", r)
		}
		if !CanEncode(r, UTF8) || !CanEncode(r, UTF16LE) {
			t.Errorf("CanEncode(%q) = false for a Unicode encoding", r)
		}
		if got := string(Encode(r, Windows1252)); got != "?" {
			t.Errorf("Encode(%q) = %q, want ?", r, got)
		}
	}
}
