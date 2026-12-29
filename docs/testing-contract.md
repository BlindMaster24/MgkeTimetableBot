# Contract and fault-injection tests

The college site is an external contract this bot does not control.
`internal/parser/contract_fault_test.go` pins both halves of it:

- **Contract fixtures** — `internal/parser/testdata/contract/groups.html`
  and `teachers.html` are the HTML shape the parser is written against
  (entry/content wrapper, `Группа - N` / `Преподаватель - …` headings,
  dated `colspan` day headers, discipline/room column pairs). They are
  files, not Go constants: when the site is redesigned, capture the new
  page into the fixture and the test names what stopped parsing.
- **Fault injection** — the same fetcher is driven against a site that
  answers 500, 503 with `Retry-After`, a body truncated mid-stream, a
  dropped connection, JSON instead of HTML, and a slow answer the
  caller cancels. In every case the previously cached timetable must
  survive untouched and the failure must be visible (error or a
  kept-old report), never silently applied.

Run just these:

```sh
go test -count=1 ./internal/parser/ -run 'Contract|FaultInjection|SlowSite'
```

Related layers: the shrink/empty guard (`guard_test.go`), the old
TypeScript parser goldens (`internal/parser/testdata/old_parser/`), and
the parser fuzz targets (`fuzz_test.go`).
