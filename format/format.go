package format

import (
	"context"
	"errors"
	"fmt"
	"strings"
)

// Options are the settings every formatter honours.
type Options struct {
	// IndentWidth is spaces per nesting level — the editor's own indent
	// width, so formatted text indents like typed text. Zero or less means
	// DefaultIndentWidth. Output never contains tabs.
	IndentWidth int

	// LineIndent prefixes every line the formatter lays out, so a formatted
	// selection keeps the place it sat at in the surrounding text. It goes
	// in before the guard runs: a line inside a value (XML text) that a
	// prefix would change is the guard's to catch.
	LineIndent string
}

// DefaultIndentWidth is the indent a zero Options gets.
const DefaultIndentWidth = 4

// Indent is one nesting level's indentation: IndentWidth spaces, or
// DefaultIndentWidth when that is zero or less.
func (o Options) Indent() string {
	n := o.IndentWidth
	if n <= 0 {
		n = DefaultIndentWidth
	}
	return strings.Repeat(" ", n)
}

// ErrGuard reports that a formatter's output failed the token-equivalence
// check: a formatter bug, caught before it reached the editor.
var ErrGuard = errors.New("formatter output failed the safety check; text left unchanged")

// SyntaxError is a parse failure in the source, positioned for the status
// bar: "JSON line 12 col 4: invalid character …". Lang is the language's
// display name ("JSON", "XML", or an application's own, such as "SQL"). Line
// and Col are 1-based; Col counts characters (runes), not bytes.
type SyntaxError struct {
	Lang      string
	Line, Col int
	Msg       string
}

func (e *SyntaxError) Error() string {
	return fmt.Sprintf("%s line %d col %d: %s", e.Lang, e.Line, e.Col, e.Msg)
}

// JSON re-indents src (see formatJSON for the layout). It returns the
// formatted text or an error and never partial output: a *SyntaxError when
// src doesn't parse, ErrGuard when the result would differ from src in more
// than whitespace, or ctx's error when ctx ends first. encoding/json takes no
// context, so ctx is checked between phases only; it runs at hundreds of
// MB/s.
func JSON(ctx context.Context, src string, o Options) (string, error) {
	return run(ctx, formatJSON, verifyJSON, src, o)
}

// XML re-indents src one element per line (see formatXML for what is left
// alone). Its errors are JSON's. ctx is checked between phases and, inside
// the long ones (lexing, layout, the guard), every checkEvery tokens, so a
// superseded format of a multi-MB document stops within milliseconds.
func XML(ctx context.Context, src string, o Options) (string, error) {
	return run(ctx, formatXML, verifyXML, src, o)
}

// VerifyJSON is the guard JSON runs, for a caller that formatted part of a
// document and must check the result in the whole one: a selection that
// starts inside a string above it passes the guard on its own yet rewrites
// that value in place. It returns nil or an error wrapping ErrGuard, or ctx's
// error when ctx ends first.
func VerifyJSON(ctx context.Context, before, after string) error {
	return guarded(ctx, verifyJSON, before, after)
}

// VerifyXML is VerifyJSON for XML: a selection may start inside a comment or
// CDATA section above it.
func VerifyXML(ctx context.Context, before, after string) error {
	return guarded(ctx, verifyXML, before, after)
}

// checkEvery is how many tokens a loop runs between two ctx checks. A check
// is one atomic load, but the loops it sits in do little more per token.
const checkEvery = 512

type (
	layoutFunc func(ctx context.Context, src string, o Options) (string, error)
	verifyFunc func(ctx context.Context, in, out string) error
)

// run lays src out, indents it by LineIndent and runs the guard; tests hand
// it a broken layout and watch the guard refuse its output.
func run(ctx context.Context, layout layoutFunc, check verifyFunc, src string, o Options) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	out, err := layout(ctx, src, o)
	if err != nil {
		return "", err
	}
	if o.LineIndent != "" {
		out = IndentLines(out, o.LineIndent)
	}
	if err := guarded(ctx, check, src, out); err != nil {
		return "", err
	}
	return out, nil
}

// guarded runs check. A tokenizing that stopped because ctx ended reads as
// text that "no longer tokenizes", so ctx's error is checked before any
// ErrGuard is reported: a cancelled format is not a formatter bug.
func guarded(ctx context.Context, check verifyFunc, in, out string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	err := check(ctx, in, out)
	if err != nil {
		if cerr := ctx.Err(); cerr != nil {
			return cerr
		}
	}
	return err
}

// Position converts byte offset off in src to a 1-based line and rune column,
// as SyntaxError reports them. An offset past the end is clamped to it (the
// position after the last character).
func Position(src string, off int) (line, col int) {
	off = min(max(off, 0), len(src))
	before := src[:off]
	line = strings.Count(before, "\n") + 1
	col = len([]rune(before[strings.LastIndexByte(before, '\n')+1:])) + 1
	return line, col
}

// IndentLines prefixes every non-empty line of s with indent.
func IndentLines(s, indent string) string {
	lines := strings.Split(s, "\n")
	for i, ln := range lines {
		if ln != "" {
			lines[i] = indent + ln
		}
	}
	return strings.Join(lines, "\n")
}
