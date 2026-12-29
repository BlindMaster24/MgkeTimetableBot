# Mutation testing

Green tests do not prove the tests catch bugs. Mutation testing flips one
operator, boundary or constant at a time (a *mutant*) and re-runs the package
tests: if they still pass, the mutant *survived* and a test is missing; if
they fail, the mutant was *killed*.

## Approach in this repository

No extra dependency: mutants are applied by hand (or a throwaway script) to
the pure, boundary-heavy packages first — `internal/utils` (week index,
academic year), `internal/reminder` (lesson picking, jitter), `internal/rooms`
(room keys, free rooms) — one mutant at a time, restoring the file after each
run:

```sh
# flip one boundary, e.g. index >= len -> index > len, then:
go test -count=1 ./internal/reminder/
git checkout -- internal/reminder/reminder.go
```

Rules:

- A surviving mutant gets a test that pins the exact boundary (not a far-out
  value: `index == len(lessons)`, not `index == 9`), with a
  `Mutation survivor` comment naming what it guards.
- Equivalent mutants (no observable behaviour change) are noted, not chased.
- Run mutants sequentially with `GOFLAGS=-p=1`; parallel mutation runs starve
  the gate on small machines.

## First run (2026-12-29, base `810d0fc`)

16 mutants over `utils`, `reminder`, `rooms`: 12 killed, 4 survived, all four
now covered by regression tests:

| Mutant | Survivor because | Killing test |
| --- | --- | --- |
| `academicYearStartDate`: Sunday 1 Sep `+1` day → `+0` | no year with 1 Sep on Sunday was tested | `TestAcademicYearStartingOnSundayStartsNextMonday` (2024) |
| `WeekIndex.Next`: `value + 1` → `value` | `Next` had no direct test | `TestNextAdvancesExactlyOneWeek` |
| `IsFutureWeek`: `>` → `>=` | current week never asserted non-future | `TestIsFutureWeekExcludesCurrentWeek` |
| `LessonSpan`: `index >= len` → `index > len` | only index 9 (far out) was tested | `TestLessonSpanRejectsIndexEqualToLength` |

Next candidates: `internal/schedulediff`, `internal/search`,
`internal/timetable` converters, parser date handling.
