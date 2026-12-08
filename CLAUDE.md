# CLAUDE.md

Context for Claude Code sessions on **gokit**. It routes to the other docs
rather than repeating them.

## What this is

gokit is a set of standard-library-only Go helpers for terminal database
tools: crash-safe file writes and lock files, BOM-aware text decoding,
terminal-safe text, result export (CSV/TSV/JSON/XML) and JSON/XML
pretty-printing. Module `github.com/radix29/gokit`, Go 1.27, MIT license, no
CGO, no build tags, one build for Linux/macOS/Windows.

`README.md` holds the package map and § Origin: what was extracted from
goSSMS, from which commit, and how the API changed on the way. Read it before
changing any package.

## Consumers

Sibling checkouts that build against this tree through
`replace github.com/radix29/gokit => ../gokit`:

- `~/go/pgms` — uses `fileutil` and `secret`.
- `~/go/tuikit` — uses `textenc` (`NormalizeEOL`, the editor's line-ending
  fold); its `core/imports_test.go` allow-lists exactly that package.
- `~/go/gossms` — uses every package. Its SQL Server rules stay on its side:
  `internal/sqltext`'s `ExportKind` maps declared types to `export.Kind`, and
  `internal/format` keeps the SQL formatter and the Language/Style registry,
  delegating JSON and XML here and re-exporting `Options`, `SyntaxError` and
  `ErrGuard`.

gokit is tagged before any consumer that releases against it (tuikit before
gossms, as tuikit imports it).

## API stability

gokit is **untagged and pre-1.0: breaking changes are allowed** when they make
the API better. A breaking change must, in the same piece of work:

- update every consumer above that calls the changed API, and build and test
  it (`go build ./... && go test ./...` in that checkout);
- be recorded in README § Origin while gokit is untagged (it is the
  migration guide from goSSMS's copies). Once gokit is tagged, add
  `CHANGELOG.md` with a *Migrating* section instead.

Don't remove exported surface only because no consumer calls it today.

## Rules that shape the code

- **Standard library only.** No terminal, database or third-party import,
  and nothing of any application. Check with
  `go list -f '{{join .Imports "\n"}}' ./... | grep '\.'` — only
  `github.com/radix29/gokit/...` may appear.
- **Within gokit the only internal imports are `fileutil` → `textutil` and
  `secret` → `fileutil`** (the key file's atomic create-if-absent). Keep the
  graph one-way; any other new package imports `textutil` at most.
- **No database's type system, no SQL dialect.** `export` takes a `Kind` per
  column, mapped by the caller; `format` has no SQL formatter — an
  application brings its own and shares `Options`, `SyntaxError`, `ErrGuard`,
  `Position` and `IndentLines`. A rule that is one server's (SQL Server's
  type names, PostgreSQL's `t`/`f`) goes in a comment as an example, never in
  a switch that knows the server.
- **No `runtime.GOOS` branch in non-test code and no GOOS-suffixed file**
  unless a behavior truly cannot be portable (tests may skip by OS); `fileutil`'s lock is O_CREATE|O_EXCL precisely to
  avoid one.
- **Comments name no application** where the code is generic. The surviving
  "goSSMS issue #56" references in `fileutil` cite the bug that shaped the
  code; keep those.
- **The long "why" comments name shipped bugs** a plausible simplification
  would bring back (`fileutil/atomic.go`, `fileutil/lock.go`,
  `format/xml.go`) — not a cleanup target.
- **`format`'s guard is not optional.** Every formatter's output goes through
  its `Verify*` token-equivalence check before being returned; a formatter
  without one doesn't ship.
- **Golden files:** `format/testdata/<lang>/*.in` → `*.out`, rewritten with
  `go test ./format -update`. Review the diff of every `.out` it changes. The
  `.gitignore` deliberately doesn't ignore `*.out`.
- One-form rule, as in gosmo: context first, no `Foo`/`FooContext` pairs.
- Go 1.27 idioms: `new(T{...})`, `slices`, `errors.AsType`.

## Build & verify

```sh
gofmt -l .  &&  go vet ./...
go test ./...
go test -race -count=1 ./fileutil ./format   # a change crossing goroutines
staticcheck ./...  &&  deadcode -test ./...  # must stay clean
```

Then build and test every consumer (§ Consumers). `fileutil` lock and rename
behavior differs on Windows: run its tests there too
(`~/go/gossms/scripts/wintest.sh` shows the win11cli setup).

## Repo hygiene

- **Never commit, amend, rebase, push or tag** — the user does that. Say when
  work is ready.
- Check a path exists before writing to it.
- Never `git checkout`/`git restore` a file to undo your own edit; reverse it
  with the tool that made it.
