package export

import (
	"bufio"
	"bytes"
	"encoding/json"
	"io"
	"strconv"
	"strings"
)

// Kind is what a column's cells are, as the caller maps the column's declared
// type: how JSON writes them, and whether CSV/TSV formula neutralization
// leaves them alone. The cells are the caller's display text, never
// formatted a second way.
type Kind int

const (
	KindString  Kind = iota // text, and any type the caller doesn't map
	KindNumber              // integers and floats: a bare JSON number
	KindDecimal             // exact numbers (decimal, numeric, money): a JSON string, since most parsers would read them as a float and lose digits
	KindBool                // a JSON true/false
	KindJSON                // a JSON document, written as a value
)

// Numeric reports whether k's cells are numbers only (KindNumber and
// KindDecimal), which formula neutralization leaves alone: -5 is a number,
// not a formula.
func (k Kind) Numeric() bool { return k == KindNumber || k == KindDecimal }

// jsonBool is the JSON literal a KindBool cell's text spells, if any: 1/0
// (SQL Server's bit), true/false and t/f (PostgreSQL's boolean output).
func jsonBool(c string) (string, bool) {
	switch c {
	case "1", "true", "t":
		return "true", true
	case "0", "false", "f":
		return "false", true
	}
	return "", false
}

// maxSafeInt is 2^53-1, the largest integer a double (so most JSON parsers,
// jq 1.6, JavaScript) reads back exactly.
const maxSafeInt = "9007199254740991"

// JSONNumberText reports whether s may be written as a bare JSON number: it
// is IsJSONNumber and, for integer text, within +-(2^53-1). A bigint beyond
// that would be silently rounded by a reader, so it is written as a string,
// as decimal is. Floats keep going through as numbers (already doubles).
func JSONNumberText(s string) bool {
	if !IsJSONNumber(s) {
		return false
	}
	if strings.ContainsAny(s, ".eE") {
		return true
	}
	d := strings.TrimPrefix(s, "-")
	if len(d) != len(maxSafeInt) {
		return len(d) < len(maxSafeInt)
	}
	return d <= maxSafeInt
}

// IsJSONNumber reports whether s is a number in JSON's grammar:
// -?(0|[1-9][0-9]*)(\.[0-9]+)?([eE][+-]?[0-9]+)?. The grid's float text
// ("0.5", "1E+300", "-1.5E-05") always is; the check keeps a stray value
// from making the document invalid.
func IsJSONNumber(s string) bool {
	i := 0
	if i < len(s) && s[i] == '-' {
		i++
	}
	digits := func() int {
		n := 0
		for i < len(s) && s[i] >= '0' && s[i] <= '9' {
			i++
			n++
		}
		return n
	}
	start := i
	if n := digits(); n == 0 || (n > 1 && s[start] == '0') {
		return false
	}
	if i < len(s) && s[i] == '.' {
		i++
		if digits() == 0 {
			return false
		}
	}
	if i < len(s) && (s[i] == 'e' || s[i] == 'E') {
		i++
		if i < len(s) && (s[i] == '+' || s[i] == '-') {
			i++
		}
		if digits() == 0 {
			return false
		}
	}
	return i == len(s)
}

// ColumnKeys is each column's key in a row object (or element name in a row):
// its name, "column<n>" for a nameless one, and name_<n> (n its 1-based
// position, repeated until unique) for a duplicate or a name in reserved. A
// result set's names are neither unique nor non-empty (SELECT 1, 1), and a
// reader keying by name would otherwise drop a column.
func ColumnKeys(names []string, reserved ...string) []string {
	used := make(map[string]bool, len(names)+len(reserved))
	for _, r := range reserved {
		used[r] = true
	}
	keys := make([]string, len(names))
	for i, k := range names {
		if k == "" {
			k = "column" + strconv.Itoa(i+1)
		}
		for used[k] {
			k += "_" + strconv.Itoa(i+1)
		}
		used[k] = true
		keys[i] = k
	}
	return keys
}

// JSONWriter writes one result set as a JSON array of row objects, one object
// per line, keyed by ColumnKeys:
//
//	[
//	{"id":1,"name":"Ann","active":true,"note":null},
//	{"id":2,"name":"Bob","active":false,"note":""}
//	]
//
// A NULL is null, so it never reads as the string 'NULL' or "". Cells are
// valued by their column's Kind: KindNumber as numbers, KindBool as
// true/false, a KindJSON column's valid document as itself, and everything
// else — KindDecimal included — as a string. A cell that is not what its kind
// says (a number column holding "1,5") stays a string, so the document is
// always valid JSON.
//
// Rows are written as they come, nothing retained between them; Close ends
// the array and flushes.
type JSONWriter struct {
	w     *bufio.Writer
	keys  [][]byte // each column's key, JSON-encoded, with its colon
	kinds []Kind
	rows  int
	buf   bytes.Buffer
	enc   *json.Encoder
}

// NewJSONWriter returns a writer of rows with the given columns and their
// kinds (kinds may be nil or shorter: a missing kind is KindString).
func NewJSONWriter(w io.Writer, columns []string, kinds []Kind) *JSONWriter {
	j := &JSONWriter{w: bufio.NewWriter(w)}
	j.enc = json.NewEncoder(&j.buf)
	j.enc.SetEscapeHTML(false)
	for i, k := range ColumnKeys(columns) {
		j.keys = append(j.keys, append(j.encode(k), ':'))
		k := KindString
		if i < len(kinds) {
			k = kinds[i]
		}
		j.kinds = append(j.kinds, k)
	}
	return j
}

// encode is s as a JSON string, without the newline Encoder adds. The bytes are
// a copy: buf is reused.
func (j *JSONWriter) encode(s string) []byte {
	j.buf.Reset()
	_ = j.enc.Encode(s) // a string always encodes
	return bytes.Clone(bytes.TrimSuffix(j.buf.Bytes(), []byte{'\n'}))
}

// WriteRecord writes one row object. isNull may be nil or shorter; cells past
// the columns are dropped, missing ones are null.
func (j *JSONWriter) WriteRecord(cells []string, isNull []bool) error {
	if j.rows == 0 {
		j.w.WriteString("[\n{")
	} else {
		j.w.WriteString(",\n{")
	}
	j.rows++
	for i, key := range j.keys {
		if i > 0 {
			j.w.WriteByte(',')
		}
		j.w.Write(key)
		if i >= len(cells) || (i < len(isNull) && isNull[i]) {
			j.w.WriteString("null")
			continue
		}
		c := cells[i]
		b, isBool := jsonBool(c)
		switch k := j.kinds[i]; {
		case k == KindNumber && JSONNumberText(c):
			j.w.WriteString(c)
		case k == KindBool && isBool:
			j.w.WriteString(b)
		case k == KindJSON && json.Valid([]byte(c)):
			// Compacted: a document's own line breaks would break the
			// one-row-per-line layout.
			j.buf.Reset()
			_ = json.Compact(&j.buf, []byte(c)) // valid, so it compacts
			j.w.Write(j.buf.Bytes())
		default:
			j.w.Write(j.encode(c))
		}
	}
	_, err := j.w.WriteString("}")
	return err
}

// Close ends the array — [] for a set with no rows — and flushes.
func (j *JSONWriter) Close() error {
	if j.rows == 0 {
		j.w.WriteString("[]\n")
	} else {
		j.w.WriteString("\n]\n")
	}
	return j.w.Flush()
}
