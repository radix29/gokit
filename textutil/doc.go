// Package textutil holds small string helpers that more than one package of
// an application needs and none owns: making a value safe and single-line for
// a terminal, and a few predicates. Standard library only, so any package —
// a command line, a query runner, a TUI — can use it without pulling in a
// terminal library or each other.
//
// Two "one line" helpers, deliberately different:
//
//   - OneLine keeps every character but the line breaks and tabs (Breaks),
//     each of which becomes one space, and spells out the other control
//     characters (Visible). For output that is data — a command line's
//     text renderer — where a run of spaces inside a value is part of it.
//   - Collapse folds every whitespace run to one space and trims the ends. For
//     a display line — a plan's statement text, a log grid cell — where a
//     SQL statement's indentation is noise.
package textutil
