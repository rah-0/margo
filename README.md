<p align="center">
  <img src="margo.png" alt="MarGO logo with the Go gopher holding a database" width="280">
</p>

# MarGO

Generate Go structs, CRUD methods, and custom-query functions from MariaDB
schemas. Use the CLI or call MarGO from Go, with optional SQL migrations before
generation. Generated code supports contexts and transactions and has no MarGO
runtime dependency.

**All generated column fields are strings.** SQL `NULL` becomes `""` on read,
so generated values do not distinguish NULL from an empty string.

Requires **Go 1.27.4 or newer**. Tested with **MariaDB 12.3.3**; MySQL compatibility
has not been verified. For versioned migration notes, see
[Breaking changes](BREAKING.md).

[Quick start](#quick-start) · [Go package](#go-package) · [Migrations](#migrations) ·
[Generated code](#using-generated-code) · [Custom SQL](#custom-sql) ·
[CLI reference](#cli-reference) · [Examples](examples/README.md) · [Testing](tests/README.md) ·
[Benchmarks](BENCHMARKS.md)

## Quick start

Install the CLI:

```bash
go install github.com/rah-0/margo/cmd/margo@latest
```

Generate code for an existing `app` database, with its user's password in
`DB_PASSWORD`:

```bash
margo \
  -dbUser=app \
  -dbPassword="$DB_PASSWORD" \
  -dbName=app \
  -dbIp=127.0.0.1 \
  -outputPath=./generated
```

The output directory must be inside a Go module (`go mod init example.com/app`
creates one); MarGO creates the directory if needed. Optional flags:

- `-migrationsPath=./migrations` creates the database if missing and applies
  [migrations](#migrations) first. Without `-outputPath`, MarGO only migrates
  and needs no Go module.
- `-queriesPath=./queries` adds your [custom SQL](#custom-sql).

With none of these paths, MarGO does nothing and exits successfully. For an
`app` database with a `users` table, the output is:

```text
generated/
├── errs/
│   └── errors.go
└── App/
    ├── queries.go
    └── Users/
        └── entity.go
```

Each table gets its own package, and database, table, and column names become Go
identifiers: `app` → `App`, `user_profiles` → `UserProfiles`, column
`last_update` → field `LastUpdate`. Each column also gets two constants:
`FieldLastUpdate = "last_update"` holds the column name and
`NameLastUpdate = "LastUpdate"` the Go field name.

Generation fails when names cannot become distinct Go identifiers or collide
with names the generated code declares. Database and table names must also be
ASCII, distinct when case is ignored, and not Windows device names such as
`aux`.

Regeneration overwrites generated files, so keep application code separate; it
does not remove obsolete files. A failed generation may leave partial output,
and concurrent runs need separate output directories.

## Go package

`runner.Run` does the same from Go; no MarGO executable or Go toolchain is
needed at runtime:

```go
err := runner.Run(ctx, runner.Options{
    Connection: &structs.ConnectionOptions{User: "app", Password: password, Host: "127.0.0.1", Database: "app"},
    OutputPath: "./generated", // Omit to only migrate.
    Inputs: runner.Inputs{
        Migrations: migrations.Files,      // Optional; here an embed.FS.
        Queries:    os.DirFS("./queries"), // Optional; requires OutputPath.
    },
})
```

See the [generate example](examples/generate/main.go) for a complete program.

- **Connection:** MarGO opens and closes connections from `Connection` (`Port`
  defaults to 3306) and creates a missing database when migrations run.
  Alternatively, pass your own `*sql.DB` as `DB` (never both): it stays open,
  every connection must select the same existing database, and migrations need
  `multiStatements=true`, autocommit, and no open transaction.
- **Inputs:** each is an `fs.FS` whose root is the SQL directory itself: an
  `embed.FS` declared beside the files, `os.DirFS(path)`, or
  `fs.Sub(files, "dir")` when the files are embedded under a directory.
  Subdirectories are ignored, so a wrong root reads no files and reports no
  error.

`migrate.Run(ctx, migrate.Options{DB: database, FS: files})` runs migrations
alone on your pool, with the same pool requirements, and leaves it open.
`query.Load`, the `query.Check…` functions, and `query.Verify` parse a query
directory and run the [query checks](#query-checks) without generating code.
Validation, migration, and query errors wrap sentinels from
`github.com/rah-0/margo/errs`; match them with `errors.Is`.

## Migrations

Put one SQL file per version directly in the migrations directory. Keep
migrations and queries in separate directories; each input reads every `.sql`
file at its root. See the [example migrations](examples/app/migrations).

- Name files `<version>_<name>.sql`: a positive version, then a name of ASCII
  letters, digits, `_`, or `-` that starts with a letter or digit.
- Versions start at 1 and continue without gaps, or the run fails; padding such
  as `0001` is optional. Pending versions run in order, once each. MarGO records
  the applied version in the `margo_schema_version` table, which generation
  skips. Keep the full sequence to provision new databases.
- Migrations only move forward: editing an applied file does not rerun it, and
  `CREATE TABLE IF NOT EXISTS` does not change an existing table, so change the
  schema in a new file.
- The database user needs permission to run the SQL and, if necessary, create
  the database.
- Concurrent runs on one database take turns; a run that waits more than 30
  seconds fails with `errs.ErrLockTimeout`.

**Write SQL that is safe to retry, including data changes.** MariaDB DDL can
commit implicitly, so a failed migration may leave earlier changes applied, and
a migration whose SQL succeeded runs again if recording it failed. Inspect the
database, make the migration safe to retry if necessary, and rerun.

Each migration must finish with the target database selected, autocommit
enabled, and no open transaction; complete `START TRANSACTION` … `COMMIT` blocks
are allowed. Migrations run before generation, so generated code and `MapAs`
queries use the migrated schema. After a failed migration, generation does not
start and the output is left untouched.

## Using generated code

Open a `database/sql` pool with a registered MySQL driver and pass it once to
the generated database package's `SetDB` before calling any generated function;
every table package uses that pool, and `GetDB()` returns it (`nil` if unset).

Each table package has insert, select, update, delete, exists, select-all, and
truncate operations. They take values from the entity, and `NewQueryParams()`
with the `Field…` constants chooses columns:

```go
result := (&users.Entity{Name: "Ada"}).DBSelectCtx(ctx, users.NewQueryParams().
    WithSelect(users.FieldId, users.FieldName).
    WithWhere(users.FieldName))
```

Check a result's `Error` first; reads fill `Entities` and writes fill `Result`
(`sql.Result`). See the [CRUD example](examples/crud/README.md) for every
operation and its defaults.

The `Name…` constants hold the entity's field names, which are also its JSON
names, for example to report which field of a request is invalid. Query
parameters accept only the `Field…` constants.

### Contexts and transactions

CRUD operations and custom queries have `Ctx`, `Tx`, and `CtxTx` variants, such
as `user.DBInsertCtxTx(ctx, tx, params)`. Begin transactions with the database
package's `NewTx()`, `NewCtxTx(ctx)`, `NewTxOpts(opts)`, or
`NewCtxTxOpts(ctx, opts)`, where `opts` is a `*sql.TxOptions`, and commit or roll
them back yourself.

## Custom SQL

Put one query in each `.sql` file directly in the queries directory
(`-queriesPath` or `Inputs.Queries`). The filename becomes the function name
after a `Query` or `Exec` prefix, so use unique UpperCamelCase names of letters,
digits, and underscores. List columns explicitly; `SELECT *` is rejected. For
example, `queries/GetUserById.sql`:

```sql
-- Returns: id name email
-- ResultMode: one
-- MapAs: users
SELECT id, name, email
FROM users
WHERE id = ?;
```

`MapAs: users` places the function in the `Users` package and reuses its
`Entity`. Generated code contains the SQL, so no `.sql` files are needed at
runtime:

```go
result := users.QueryGetUserByIdCtx(ctx, users.NewQueryParams().WithParams("1"))
if result.Error != nil {
    return result.Error
}
if result.Exists {
    fmt.Println(result.Entity.Name)
}
```

### SQL tags

Write each tag on its own line exactly as shown (case-sensitive, `-- Tag:`), and
separate names with whitespace, **not commas**. Other comments follow MariaDB's
rules and are removed from the generated SQL, except executable comments
(`/*! */`, `/*M! */`) and optimizer hints (`/*+ */`).

| Tag | Meaning |
| --- | --- |
| `-- Returns: id name` | Required for `many` and `one`. Lists fields in the exact order of the SQL result columns. |
| `-- ResultMode: many` | `many` (default), `one`, or `exec`. |
| `-- ResultType: Users` | `many` and `one` only. Names the type of the returned rows; see [Result types](#result-types). |
| `-- MapAs: users` | Uses an existing table's package and `Entity`. The table name must match exactly, and `Returns` and `Rows` names must be exact column names. |
| `-- Params: id` | Documentation only; it does not control generated parameters. |
| `-- Rows: id name` | `exec` only. The function takes a slice of rows; see [Multi-row writes](#multi-row-writes). |

| Mode | Function | Result fields |
| --- | --- | --- |
| `many` | `Query<Name>` | `Entities`, `Error` |
| `one` | `Query<Name>` | `Entity`, `Exists`, `Error`; no rows means `Entity=nil`, `Exists=false`. |
| `exec` | `Exec<Name>` | `Result` (`sql.Result`), `Error`; no `Returns` tag needed. |

Design `one` queries to return at most one row: mapped queries reject multiple
rows, while standalone queries read the first.

Without `MapAs`, the function lives in the database package (`App/queries.go`)
with its own result types, whose string fields are named after the `Returns`
names; those must become distinct exported Go identifiers. Queries can also
[share a result type](#result-types).

A query with `?` placeholders takes a non-nil `*QueryParams` from its package's
`NewQueryParams().WithParams(...)`, with values in placeholder order; queries
without `?` take none.

See the [example queries](examples/app/queries) and the code
[generated from them](examples/app/generated/App/queries.go).

### Query checks

Generation checks each query against the database: it prepares the SQL,
confirms that the database counts the same `?` placeholders as MarGO, and, for
`many` and `one`, runs it read-only without reading rows to confirm that
`Returns` has one name per result column. Names are not matched to result
columns, so list them in result-column order. Statements that cannot run that
way, such as `CALL` or `SELECT ... FOR UPDATE`, skip the column check. Every
table a query uses must exist when MarGO generates, and the database user needs
the privileges the queries use. Each `-- ResultType` is checked against the
tables and the other queries. Invalid queries fail with a
`github.com/rah-0/margo/errs` sentinel.

### Result types

Several queries often return the same fields, for example when they differ only
in `ORDER BY`. By default each still gets its own row struct. `-- ResultType`
names the row type instead, so that one function can read the rows of all of
them:

| The query returns | Tag | Row type |
| --- | --- | --- |
| Columns of one table | `-- ResultType: Files`, the table's Go name | The table's `Files.Entity` |
| Computed or joined columns that other queries return too | `-- ResultType: CheckedFile`, a name of your choice | One generated `CheckedFile` struct |
| A result that no other query returns | None | The query's own struct |

All queries that name a shared type must have the same `Returns` names in the
same order. A table's query may return only some of its columns, written as
their exact names; the other `Entity` fields stay `""`. The functions stay in the
database package; use `MapAs` instead to place them in the table's package.

See [Result types](examples/result-types/README.md) for the SQL and generated Go
of each case and the errors for invalid names.

### Multi-row writes

`-- Rows: id name email` on an `exec` query makes its function take a slice of
rows and write them in one statement: `[]*Entity` with `MapAs`, otherwise a
generated `[]*Query<Name>Row`. The SQL is written for one row, with every `?` in
its only `VALUES` tuple.

`""` binds as an empty string, not NULL, and one statement must fit MariaDB's
limits of 65,535 placeholders and `max_allowed_packet`. See
[Multi-row writes](examples/multi-row-writes/README.md) for examples and all
rules.

## CLI reference

| Flag | Required | Default | Purpose |
| --- | --- | --- | --- |
| `-dbUser` | Yes | — | Database username. |
| `-dbPassword` | Yes | — | Non-empty database password. |
| `-dbName` | Yes | — | Database to inspect and migrate. |
| `-dbIp` | Yes | — | Database hostname or IP address. |
| `-dbPort` | No | `3306` | Database port. |
| `-outputPath` | No | — | Generate code into this directory inside a Go module. |
| `-queriesPath` | No | — | Directory of custom SQL queries; requires `-outputPath`. |
| `-migrationsPath` | No | — | Directory of numbered SQL migrations. |

The required flags apply whenever `-outputPath` or `-migrationsPath` is set.
Run `margo -help` to show usage. From a source checkout, run or build the CLI
with `go run ./cmd/margo` or `go build ./cmd/margo`.

---

# ☕ Support

Less boilerplate, more time to build. If MarGO made your work easier, buy me a coffee and help fuel what comes next ☕

[![Buy Me A Coffee](https://cdn.buymeacoffee.com/buttons/default-orange.png)](https://www.buymeacoffee.com/rah.0)

The MarGO logo adapts Renee French’s [Go gopher](https://go.dev/blog/gopher)
([CC BY 4.0](https://creativecommons.org/licenses/by/4.0/)).
