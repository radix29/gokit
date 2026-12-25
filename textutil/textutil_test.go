package textutil

import (
	"encoding/json"
	"math"
	"testing"
)

// TestOneLine pins OneLine's contract: one space per break or tab, including
// the ones outside ASCII (NEL, LS, PS), and nothing else touched.
func TestOneLine(t *testing.T) {
	cases := []struct{ in, want string }{
		{"", ""},
		{"plain  text", "plain  text"},
		{"a\r\nb", "a  b"},
		{"a\tb\vc\fd", "a b c d"},
		{"a\u0085b c d", "a b c d"},
		{"trailing\n", "trailing "},
		{"nbsp kept", "nbsp kept"},
	}
	for _, c := range cases {
		if got := OneLine(c.in); got != c.want {
			t.Errorf("OneLine(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}

// TestCollapse pins Collapse's contract: every whitespace run, breaks and NEL
// included, becomes one space, and the ends are trimmed.
func TestCollapse(t *testing.T) {
	cases := []struct{ in, want string }{
		{"", ""},
		{"  SELECT\r\n\t  1\n", "SELECT 1"},
		{"a\u0085b c", "a b c"},
		{"a  b", "a b"},
		{"\n\t ", ""},
	}
	for _, c := range cases {
		if got := Collapse(c.in); got != c.want {
			t.Errorf("Collapse(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}

func TestAllDigits(t *testing.T) {
	for _, c := range []struct {
		in   string
		want bool
	}{{"", false}, {"0", true}, {"0123456789", true}, {"12a", false}, {"-1", false}, {"١", false}} {
		if got := AllDigits(c.in); got != c.want {
			t.Errorf("AllDigits(%q) = %v, want %v", c.in, got, c.want)
		}
		if got := AllDigits([]byte(c.in)); got != c.want {
			t.Errorf("AllDigits([]byte(%q)) = %v, want %v", c.in, got, c.want)
		}
	}
}

func TestNullable(t *testing.T) {
	if Nullable("") != nil {
		t.Error(`Nullable("") is not nil`)
	}
	if p := Nullable("x"); p == nil || *p != "x" {
		t.Errorf(`Nullable("x") = %v`, p)
	}
}

func TestVisible(t *testing.T) {
	for _, c := range []struct{ in, want string }{
		{"plain é 日本", "plain é 日本"},
		{"a\x1b]52;c;ZQ==\ab", `a\u001b]52;c;ZQ==\u0007b`},
		{"x\x7fy\u009bz", `x\u007fy\u009bz`},
		{"p\u202eq\u2066", `p\u202eq\u2066`},
		{"keep\n\r\t\v\f\u0085", "keep\n\r\t\v\f\u0085"},
	} {
		if got := Visible(c.in); got != c.want {
			t.Errorf("Visible(%q) = %q, want %q", c.in, got, c.want)
		}
	}
	if got := OneLine("a\nb\x1b"); got != `a b\u001b` {
		t.Errorf("OneLine = %q", got)
	}
}

// JSONEscape spells out what encoding/json leaves raw and a terminal would
// act on, and the result still decodes to the original value.
func TestJSONEscape(t *testing.T) {
	plain := []byte(`{"a":"x\u001b y é"}`)
	if got := JSONEscape(plain); &got[0] != &plain[0] {
		t.Errorf("JSONEscape copied input with nothing to escape: %q", got)
	}
	in := "a\u007fb\u0085c\u009bd\u202ee\u2066f"
	enc, err := json.Marshal(in)
	if err != nil {
		t.Fatal(err)
	}
	got := JSONEscape(enc)
	want := `"a\u007fb\u0085c\u009bd\u202ee\u2066f"`
	if string(got) != want {
		t.Errorf("JSONEscape(%q) = %s, want %s", enc, got, want)
	}
	var back string
	if err := json.Unmarshal(got, &back); err != nil || back != in {
		t.Errorf("decodes to %q, %v; want %q", back, err, in)
	}
}

func TestThousands(t *testing.T) {
	for n, want := range map[int64]string{0: "0", 999: "999", 1000: "1,000", 18432: "18,432", 1234567: "1,234,567",
		-1: "-1", -999: "-999", -1234: "-1,234", -123456: "-123,456", math.MinInt64: "-9,223,372,036,854,775,808"} {
		if got := Thousands(n); got != want {
			t.Errorf("Thousands(%d) = %q, want %q", n, got, want)
		}
	}
}
