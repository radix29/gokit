# gokit

Shared, standard-library-only Go helpers for terminal database tools. No
terminal, database or third-party imports; one build for Linux, macOS and
Windows, no CGO.

| Package | What it does |
|---|---|
| `fileutil` | Crash-safe file writes (`WriteAtomic`, `CreateAtomic`, stale-temp cleanup, permission capping), `ReadFile`, which rides out Windows sharing violations while a file is replaced, `WithLock`, a portable lock file for read-merge-write of a shared file, and `OpenLog`, an owner-only append log rotated at startup |
| `secret` | Seal short strings at rest: a random AES-256 key in its own owner-only file (`LoadOrCreateKey`, created once even under concurrent first runs) and AES-GCM `Seal`/`Open` with caller-chosen additional authenticated data |
| `textenc` | Decode a text file by its byte-order mark (UTF-8, UTF-16, UTF-32) and encode it back the same way; Windows-1252 when the caller says so; line-ending detection and normalization |
| `textutil` | Terminal-safe single-line text (`OneLine`, `Visible`, `Collapse`), `JSONEscape`, comma-grouped counts (`Thousands`), small predicates |
| `slicex` | `Map` and `IndexOr`: the slice helpers the standard library's `slices` leaves out |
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

Added after the extraction, from code goSSMS and pgms each carried a copy of
in `internal/config`:

- `secret`: `secret.go`'s key file and AES-GCM sealing. The key file's path
  is the caller's; a wrong-sized one is a `*KeySizeError`. The AAD and any
  version prefix in front of the sealed text stay with the application.
- `fileutil.OpenLog`: `OpenLogFile`/`rotateLog`, with the path and size
  limit passed in.
- `textutil.Thousands`: pgms's three copies of the digit grouping, for the
  packages that do not import tuikit (`core.FormatThousands`).
- `slicex`: goSSMS's `internal/slicex` (`271bb9b`), unchanged.

## Development

```sh
gofmt -l .  &&  go vet ./...
go test ./...
go test -race -count=1 ./fileutil ./format
staticcheck ./...  &&  deadcode -test ./...
```

## License

MIT — see `LICENSE`.
