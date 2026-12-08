package format

import (
	"context"
	"fmt"
	"strings"
)

// verifyJSON and verifyXML are the runtime half of "formatting never changes
// meaning": they compare in and out as token streams with whitespace ignored,
// and any difference refuses the edit (ErrGuard) instead of handing the user a
// formatter bug. Tests can't cover every document a user formats; this runs
// on each one.
func verifyJSON(_ context.Context, in, out string) error {
	a, b := jsonSignificant(in), jsonSignificant(out)
	if a == b {
		return nil
	}
	i := 0
	for i < len(a) && i < len(b) && a[i] == b[i] {
		i++
	}
	return fmt.Errorf("%w (JSON differs after %d significant bytes)", ErrGuard, i)
}

func verifyXML(ctx context.Context, in, out string) error {
	if strings.HasPrefix(in, bom) != strings.HasPrefix(out, bom) {
		return fmt.Errorf("%w (XML byte-order mark changed)", ErrGuard)
	}
	a, errA := xmlSignificant(ctx, in)
	b, errB := xmlSignificant(ctx, out)
	if errA != nil || errB != nil {
		return fmt.Errorf("%w (XML no longer tokenizes)", ErrGuard)
	}
	i := 0
	for i < len(a) && i < len(b) && a[i].kind == b[i].kind && in[a[i].start:a[i].end] == out[b[i].start:b[i].end] {
		i++
	}
	if i == len(a) && i == len(b) {
		return nil
	}
	return fmt.Errorf("%w (XML differs at token %d)", ErrGuard, i+1)
}

// jsonSignificant is s with the whitespace between JSON tokens removed;
// string contents (escapes included) are kept verbatim. Two texts that agree
// here are the same JSON token stream. It doesn't validate: the formatter has
// already parsed the input.
func jsonSignificant(s string) string {
	b := make([]byte, 0, len(s))
	inStr, esc := false, false
	for i := range len(s) {
		c := s[i]
		switch {
		case inStr:
			switch {
			case esc:
				esc = false
			case c == '\\':
				esc = true
			case c == '"':
				inStr = false
			}
		case c == '"':
			inStr = true
		case c == ' ', c == '\t', c == '\n', c == '\r':
			continue
		}
		b = append(b, c)
	}
	return string(b)
}

// xmlSignificant is s's XML tokens — compared by kind and exact spelling —
// with the whitespace-only text between markup left out — except where it can be
// part of a value: inside an element (or at top level) that also holds other
// text or CDATA, as an element's sole content (<a> </a>), and anywhere in an
// xml:space="preserve" scope (set by an element's own attribute or inherited,
// cleared by xml:space="default"). It re-derives that from the token stream
// itself rather than reusing the formatter's tree. Without the preserve rule a
// formatter that missed the attribute reflowed the element and passed.
func xmlSignificant(ctx context.Context, s string) ([]xmlTok, error) {
	toks, err := xmlTokens(ctx, s)
	if err != nil {
		return nil, err
	}
	type frame struct {
		ws       []int // whitespace-only text tokens directly inside
		textual  bool  // other text or CDATA directly inside
		n        int   // tokens directly inside
		preserve bool  // in an xml:space="preserve" scope
	}
	keep := make([]bool, len(toks))
	stack := []frame{{}}
	settle := func(f frame) {
		if f.textual || f.n == 1 && len(f.ws) == 1 {
			for _, i := range f.ws {
				keep[i] = true
			}
		}
	}
	for i, t := range toks {
		top := &stack[len(stack)-1]
		keep[i] = true
		switch t.kind {
		case xmlStart:
			top.n++
			preserve := top.preserve
			if v, ok := xmlSpaceAttr(s[t.start:t.end]); ok {
				switch v {
				case "preserve":
					preserve = true
				case "default":
					preserve = false
				}
			}
			stack = append(stack, frame{preserve: preserve})
			continue
		case xmlEnd:
			if len(stack) > 1 {
				settle(stack[len(stack)-1])
				stack = stack[:len(stack)-1]
			}
			continue
		case xmlText:
			if strings.Trim(s[t.start:t.end], xmlSpace) == "" && !top.preserve {
				top.ws = append(top.ws, i)
				keep[i] = false
			} else {
				top.textual = true
			}
		case xmlCDATA:
			top.textual = true
		}
		top.n++
	}
	for _, f := range stack {
		settle(f)
	}
	sig := toks[:0]
	for i, t := range toks {
		if keep[i] {
			sig = append(sig, t)
		}
	}
	return sig, nil
}
