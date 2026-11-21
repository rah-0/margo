# Benchmarks

MarGO includes an opt-in benchmark suite comparing generated entity operations
with raw `database/sql`, Bun, Ent, and GORM against the same disposable MariaDB
database.

## Running

Docker must be available. The first run may also download the pinned comparison
dependencies used by the temporary benchmark module. Run these commands from
the repository root. `go -C tests` selects the nested tests module, whose local
replace uses the parent MarGO checkout without requiring `go.work`.

```bash
GOWORK=off go -C tests test -tags=benchmark -run '^TestGeneratedBenchmarks$' -count=1 -v ./benchmark
```

Set `MARGO_BENCHTIME` to control the duration of each sample,
`MARGO_BENCH_COUNT` to collect repeated samples, and `MARGO_BENCH` to a
benchmark name pattern to run only matching benchmarks, such as
`MARGO_BENCH='^BenchmarkEntityDBSelect'`. To reproduce the published
sampling configuration:

```bash
GOWORK=off MARGO_BENCHTIME=3s MARGO_BENCH_COUNT=5 \
  go -C tests test -tags=benchmark -run '^TestGeneratedBenchmarks$' -count=1 \
    -timeout=15m -v ./benchmark
```

Repeated database samples take several minutes, so this command raises the
outer test timeout. The outer test also owns cancellation and cleanup for the
nested benchmark process.

For a quick compilation and single-iteration smoke run:

```bash
GOWORK=off MARGO_BENCHTIME=1x go -C tests test -tags=benchmark -run '^TestGeneratedBenchmarks$' -count=1 -v ./benchmark
```

The harness starts MariaDB, applies the integration schema, generates the
current MarGO packages, generates the Ent comparator from its schema, runs the
benchmarks with allocation reporting, and removes the temporary module and
container.

## MarGO v0.7.0 results

Lower is better. Each value is the median of five samples with a minimum
benchtime of three seconds per sample. `vs raw` divides the implementation's
median time by the raw SQL median for the same operation; small differences
should not be treated as statistically significant.

**Run:** 2026-11-21 · Go 1.27.4 · linux/amd64 · AMD Ryzen 9 5900HX (16 logical
CPUs) · MariaDB 12.3.3 · Docker 29.7.1

**Comparators:** MySQL driver 1.10.2 · Bun 1.3.0 · Ent 0.14.6 · GORM 1.31.2

The one-transaction table and Ent's Select row come from a second run with the
same host and setup on the same day; Ent's `vs raw` uses that run's Raw SQL
median (111.6 µs).

### Insert

| Implementation | Time/op | vs raw | B/op | allocs/op |
| --- | ---: | ---: | ---: | ---: |
| Raw SQL | 2.063 ms | 1.00× | 648 | 18 |
| **MarGO** | 2.078 ms | 1.01× | 1,528 | 25 |
| Bun | 2.073 ms | 1.01× | 5,088 | 14 |
| Ent | 2.190 ms | 1.06× | 3,353 | 73 |
| GORM | 2.201 ms | 1.07× | 5,643 | 58 |

### Insert 100 rows, one statement

One 100-row `INSERT` per operation, autocommit.

| Implementation | Time/op | vs raw | B/op | allocs/op |
| --- | ---: | ---: | ---: | ---: |
| Raw SQL | 3.094 ms | 1.00× | 50,456 | 810 |
| **MarGO** | 3.504 ms | 1.13× | 108,684 | 817 |
| Bun | 3.466 ms | 1.12× | 71,631 | 219 |
| Ent | 3.749 ms | 1.21× | 307,495 | 3,464 |
| GORM | 3.555 ms | 1.15× | 123,035 | 948 |

### Insert 100 rows, one transaction

`BEGIN`, 100 single-row `INSERT`s, and `COMMIT` per operation.

| Implementation | Time/op | vs raw | B/op | allocs/op |
| --- | ---: | ---: | ---: | ---: |
| Raw SQL | 14.230 ms | 1.00× | 61,553 | 1,518 |
| **MarGO** | 14.780 ms | 1.04× | 175,457 | 2,522 |
| Bun | 15.669 ms | 1.10× | 511,683 | 1,314 |
| Ent | 26.366 ms | 1.85× | 333,717 | 7,120 |
| GORM | 28.366 ms | 1.99× | 467,425 | 5,032 |

### Delete

| Implementation | Time/op | vs raw | B/op | allocs/op |
| --- | ---: | ---: | ---: | ---: |
| Raw SQL | 2.076 ms | 1.00× | 216 | 10 |
| **MarGO** | 2.015 ms | 0.97× | 392 | 13 |
| Bun | 2.039 ms | 0.98× | 5,024 | 15 |
| Ent | 2.153 ms | 1.04× | 1,904 | 43 |
| GORM | 2.186 ms | 1.05× | 4,161 | 45 |

### Select

| Implementation | Time/op | vs raw | B/op | allocs/op |
| --- | ---: | ---: | ---: | ---: |
| Raw SQL | 113.0 µs | 1.00× | 1,307 | 37 |
| **MarGO** | 117.1 µs | 1.04× | 2,583 | 57 |
| Bun | 132.4 µs | 1.17× | 6,490 | 45 |
| Ent | 237.8 µs | 2.13× | 5,211 | 128 |
| GORM | 248.4 µs | 2.20× | 6,068 | 95 |

These results are a host-specific snapshot, not a universal ranking.

## Cases

Every operation runs for Raw SQL, MarGO, Bun, Ent, and GORM. Per operation:

| Operation | Statements |
| --- | --- |
| Insert | One single-row `INSERT`, autocommit. |
| Insert 100 rows, one statement | One 100-row `INSERT`, autocommit; MarGO uses a `-- Rows` query. |
| Insert 100 rows, one transaction | `BEGIN`, 100 single-row `INSERT`s, `COMMIT`; MarGO uses `DBInsert`. |
| Delete | One single-row `DELETE` by primary key, autocommit. |
| Select | One `SELECT` of every column by primary key. |

## Methodology

- Every implementation uses the same MariaDB container and `alpha` table.
- Before timing, the harness writes the InnoDB redo log through once and empties
  `alpha`. A new data directory reserves its redo log without writing it, and
  commits are slower until the log file has been written once; an established
  server is past that point. Results published before v0.7.0 were measured
  without this step, which made their insert timings about 20% higher.
- Schema inspection, code generation, and database initialization happen before
  timed operations.
- Timed benchmarks run without race or coverage instrumentation.
- Insert timings include UUID and model construction for every implementation.
- Delete and select fixtures are seeded outside the measured interval.
- Select benchmarks materialize the complete row rather than checking only for
  existence.
- Each library sends statements its default way (the DSN does not set
  `interpolateParams`): Raw SQL prepares its statements before timing and MarGO
  reuses its generated statement cache, except the `-- Rows` function, which
  prepares one per call because its statement depends on the row count; Ent and
  GORM prepare and close a statement per call; Bun sends values inline.
- Ent's Select uses `Only`, which reads up to two rows to detect duplicates.
- The server's statement counters confirm that every implementation sends the
  same `INSERT`, `BEGIN`, and `COMMIT` counts in the 100-row cases.
- Benchmarks run serially to avoid cross-implementation database contention.
- Bun, Ent, GORM, and their dependencies are confined to the temporary module;
  they are not runtime dependencies of MarGO.

Database benchmark values vary with the host, container runtime, MariaDB
version, and current system load. Compare implementations from the same run
rather than comparing numbers produced on different machines.
