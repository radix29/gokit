// Package format pretty-prints JSON and XML documents for an editor's Format
// Document: text in, text out, whitespace between tokens moved and nothing
// else.
//
// JSON and XML lay a document out, then run the guard (VerifyJSON,
// VerifyXML), which compares input and output as token streams and refuses
// any difference beyond whitespace with ErrGuard: a formatter bug never
// reaches the user's text. A document that does not parse is a
// *SyntaxError, positioned for a status bar.
//
// Options, SyntaxError, ErrGuard, Position and IndentLines are shared with an
// application's own formatters (a SQL dialect's), so every language reports
// and indents the same way.
//
// Standard library only.
package format
