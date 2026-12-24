# Breaking changes

This file lists incompatible APIs, behavior, and requirements, newest version
first. Each entry compares a version with its previous release and gives the
migration. When skipping releases, apply every intervening entry, oldest to
newest.

## v0.9.0 — compared with v0.8.0

| Affected | Change | Migration |
| --- | --- | --- |
| Code that uses the `Name…` constants of shared [result types](README.md#result-types), such as `appdb.NameChecked` | The regenerated database package no longer declares them. Table packages keep theirs. | Use the constant of a table with that field, such as `files.NameSize`, or the field name itself. |

## v0.8.0 — compared with v0.7.1

| Affected | Change | Migration |
| --- | --- | --- |
| Comment lines that start with `-- ResultType:` | They are read as [result type](README.md#result-types) metadata. v0.7.1 treated them as plain comments. | Reword or remove such comments. |
| `template.GetDBFunctionsQueries` | Takes the names of all tables as its first argument. | Pass the same table names as to `GetFileContentQueries`, or `nil` when no query uses `-- ResultType`. |

## v0.7.0 — compared with v0.6.1

### Requirements

| Affected | Change | Migration |
| --- | --- | --- |
| Modules that import MarGO | `go.mod` requires Go 1.27.4 and `github.com/go-sql-driver/mysql` v1.10.2 (v0.6.1: Go 1.27.1, driver v1.10.1). | Build with Go 1.27.4 or newer. |
| Database users that run generation with custom queries | MarGO prepares every query and runs `many` and `one` queries without reading rows in a read-only transaction, so the user needs the privileges those queries use. v0.6.1 only read the schema. | Run generation as a user with the privileges these queries need, for example against a development database. |

### Named query validation

| Affected | Change | Migration |
| --- | --- | --- |
| Queries in `many` or `one` mode, including the default, without `-- Returns` | Loading fails with `errs.ErrReturnsRequired`. v0.6.1 generated it anyway: standalone functions returned `ErrMissingReturns` on every call, and `MapAs` functions failed to scan whenever a row matched. | Add `-- Returns` with the result columns, or use `-- ResultMode: exec` for statements that return no rows. |
| Code that uses `ErrMissingReturns` from the generated `errs` package | The regenerated `errs` package no longer declares it, so references to it fail to compile. | Remove the references; the error can no longer occur. |
| Queries with an unknown `-- ResultMode` value | Loading fails with `errs.ErrResultModeInvalid`. v0.6.1 treated it as `many`. | Use `many`, `one`, or `exec`. |
| Queries whose `-- MapAs` table is not in the schema | Generation fails with `errs.ErrMapAsTable`. v0.6.1 silently generated no function. | Name an existing table exactly, create it first (for example with a migration), or remove the query. |
| Queries the database cannot prepare, such as SQL with a syntax error or an unknown column | Generation fails with `errs.ErrQueryPrepare`. v0.6.1 generated a function that failed on every call. | Fix the SQL, or remove the query. |
| Queries on tables or other objects that do not exist when MarGO generates, such as temporary tables or tables the application creates at runtime | Generation fails with `errs.ErrQueryPrepare`, because MarGO prepares every query on the database. v0.6.1 never sent the queries to the database. | Create those objects in migrations before generation, or keep such queries out of the queries directory. |
| `many` and `one` queries whose `-- Returns` name count differs from the number of result columns | Generation fails with `errs.ErrReturnsCount`. v0.6.1 generated a function that failed to scan on every call. | List one name per result column, in order. |
| `MapAs` queries whose `-- Returns` names are not exact column names but become the same Go name as a column, such as `UUID`, `userId`, or `user-id` for column `user_id` | Generation fails with `errs.ErrReturnsColumn`. v0.6.1 accepted them. | Write each name exactly as the column is named. |
| Queries without `MapAs` whose `-- Returns` names do not become exported Go identifiers, such as `名前` | Generation fails with `errs.ErrReturnsName`. v0.6.1 generated unexported result fields that callers outside the package could not read. | Alias the column to a name that starts with an ASCII letter, for example `AS name`. |
| Comment lines that start with `-- Rows:` | They are read as [multi-row write](README.md#multi-row-writes) metadata. v0.6.1 treated them as plain comments. | Reword or remove such comments. |

### Exported functions

| Affected | Change | Migration |
| --- | --- | --- |
| `db.NormalizeString` | Moved to `util.NormalizeString`; behavior unchanged. | Call `util.NormalizeString`. |
| `template.Renderer.CreateGoFileQueries`, `CreateGoFileEntity`, and `GetFileContentEntity` | Return `errs.ErrReturnsRequired` for a `many` or `one` query without `-- Returns` or `-- Rows`. v0.6.1 rendered code that failed when called. | Validate queries with `query.CheckNamedQuery` first, as `query.Load` does. |
| `util.ParseResultMode` | Returns an unknown value in lower case instead of `"many"`. An empty value still returns `"many"`. | Check the result against `many`, `one`, and `exec`, or validate the whole query with `query.CheckNamedQuery`. |
| `query.ExtractNamedQuery` | `Mode` keeps an unknown `-- ResultMode` value in lower case instead of `"many"`. | Call `query.CheckNamedQuery` on the result, as `query.Load` does. |

### Error messages

| Affected | Change | Migration |
| --- | --- | --- |
| Code that matches the text of the `SELECT *` error from `query.CheckNoSelectStar` or `query.Load` | The detail reads `query: SELECT * is not allowed: query at index N` instead of `query: SELECT * is not allowed (index N)`. | Match the sentinel with `errors.Is(err, errs.ErrSelectStarNotAllowed)`. |

### SQL comments and placeholders

| Affected | Change | Migration |
| --- | --- | --- |
| Queries with `--` directly followed by a character other than whitespace, such as `--note` or `a--1` | As in MariaDB, such `--` no longer starts a comment; the text stays in the SQL, and a query that relied on it fails generation with `errs.ErrQueryPrepare`. v0.6.1 removed the rest of the line. | Put a space after `--` in comments. |
| Queries with an unterminated `/*` comment | Generation fails with `errs.ErrQueryPrepare`, as MariaDB rejects the SQL. v0.6.1 dropped the rest of the query, which could leave a shorter statement that still ran. | Close the comment with `*/`. |
| Queries with executable comments (`/*! */`, `/*M! */`) or optimizer hints (`/*+ */`) | The generated query text keeps them, so MariaDB applies them. v0.6.1 removed them. | Remove the ones the query should not use. |
| Queries with `#` or `/* */` comments | The generated query text no longer contains `#` comments, and each removed block comment becomes a space, so the tokens around it stay apart. | No change is needed. |
| Queries with `--` or `/*` inside quoted text after a backslash-escaped quote, or inside a backtick-quoted identifier | The generated query text keeps that text. v0.6.1 removed it as a comment, which changed the SQL. | No change is needed. |
| Queries whose only `?` is inside quoted text or a comment | The generated functions take no `QueryParams` argument. v0.6.1 functions did. | Remove the argument from the calls. |
| Queries whose `?` placeholders the database counts differently from MarGO, such as quoted text with backslashes on a server using the `NO_BACKSLASH_ESCAPES` SQL mode | Generation fails with `errs.ErrQueryPlaceholders`. MarGO reads quoted text as MariaDB's default SQL mode does. | Avoid backslashes before quotes in quoted text, or pass the value as a placeholder. |
| `query.StripSQLComments` | Moved to `util.StripSQLComments`, with the comment rules above. | Call `util.StripSQLComments`. |
