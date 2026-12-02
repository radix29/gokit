# gokit

Shared, standard-library-only Go helpers for terminal database tools. No
terminal, database or third-party imports; one build for Linux, macOS and
Windows, no CGO.

| Package | What it does |
|---|---|
| `fileutil` | Crash-safe file writes (`WriteAtomic`, `CreateAtomic`, stale-temp cleanup, permission capping) and `WithLock`, a portable lock file for read-merge-write of a shared file |
| `textenc` | Decode a text file by its byte-order mark (UTF-8, UTF-16, UTF-32) and encode it back the same way; line-ending detection and normalization |
| `textutil` | Terminal-safe single-line text (`OneLine`, `Visible`, `Collapse`), `JSONEscape`, small predicates |
| `export` | Result rows as CSV/TSV (`RecordWriter`, with its exact inverse `RecordReader`), a JSON array or an XML document; formula-injection neutralization |
| `format` | JSON and XML pretty-printers behind a token-equivalence guard, plus the `Options`/`SyntaxError`/`ErrGuard` an application's own (SQL) formatter shares |

The packages know no database's type system: `export` takes a `Kind` per
column, mapped by the caller from its server's declared types; `format` has no
SQL formatter — each application brings its dialect's.

## Origin

Extracted from goSSMS's `internal/fileutil`, `internal/textenc`,
`internal/textutil`, `internal/export` and the JSON/XML half of
`internal/format` at commit `765e0891e2a3adbfb5b830f00436f22790766284`
(2026-12-02), with their tests. Changes from that source:

- `export`: `KindOf` (SQL Server type names) is gone; callers pass `[]Kind`
  (`NewJSONWriter`, `WriteTable`, `RecordWriter.SetColumnKinds` replacing
  `SetColumnTypes`). New `KindDecimal` (numeric to CSV/TSV, a string to JSON)
  replaces the decimal/numeric/money special case. `KindBool` also reads
  `true`/`false` and `t`/`f`.
- `format`: no `Language`/`Style` registry. `JSON`, `XML`, `VerifyJSON`,
  `VerifyXML` replace `Format`/`Verify` for those languages;
  `SyntaxError.Lang` is a display string; `Options.Indent`, `Position` and
  `IndentLines` are exported for an application's own formatter.
- `fileutil`: lock errors say "another process" instead of naming the app.
- Comments no longer name goSSMS packages or SQL Server where the code is
  generic.

## Development

```sh
gofmt -l .  &&  go vet ./...
go test ./...
go test -race -count=1 ./fileutil ./format
staticcheck ./...  &&  deadcode -test ./...
```

## License

MIT — see `LICENSE`.
