// Package export writes query result rows as delimited text — CSV, and TSV
// with the same rules — for every consumer that saves a result (a TUI's
// results-to-file, a command line's csv/tsv output). One writer, so they all
// produce the same bytes for the same rows.
//
// JSONWriter and XMLWriter write one result set as a JSON array or an XML
// document; WriteTable writes a set in any of the four formats. Kind,
// JSONNumberText, IsJSONNumber and ColumnKeys are the JSON value and key
// rules, for a caller writing its own JSON shapes (JSON lines).
//
// The package knows no database's type system: the caller maps each
// column's declared type to a Kind.
//
// RecordReader reads the format back, for import: the writer's exact inverse,
// which encoding/csv is not (it cannot tell an empty field from "").
//
// The NULL convention: a SQL NULL is an empty field, an empty string is "",
// the string 'NULL' is NULL.
//
// Standard library only.
package export
