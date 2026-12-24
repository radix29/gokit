package format

import (
	"errors"
	"strings"
	"testing"
)

// Indentation grows with the square of the depth, so a document nested past
// maxXMLDepth is refused before it is laid out; one at the limit formats.
func TestXMLNestingIsLimited(t *testing.T) {
	nested := func(n int) string { return strings.Repeat("<a>", n) + strings.Repeat("</a>", n) }

	_, err := XML(t.Context(), nested(maxXMLDepth+1), Options{IndentWidth: 1})
	se, ok := errors.AsType[*SyntaxError](err)
	if !ok || se.Col != 3*maxXMLDepth+1 || !strings.Contains(se.Msg, "nested") {
		t.Errorf("%d levels: %v; want a refusal at the first element too deep", maxXMLDepth+1, err)
	}
	out, err := XML(t.Context(), nested(maxXMLDepth), Options{IndentWidth: 1})
	if err != nil || strings.Count(out, "\n") != 2*maxXMLDepth-2 {
		t.Errorf("%d levels: %d lines, %v", maxXMLDepth, strings.Count(out, "\n")+1, err)
	}
}
