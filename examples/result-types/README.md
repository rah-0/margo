# Result types

`-- ResultType` names the row type that a `many` or `one` query returns. Without
it, each query gets its own struct, even when several return the same fields.

| The query returns | Tag | Row type |
| --- | --- | --- |
| Columns of one table | `-- ResultType: Files`, the table's Go name | The table's `Files.Entity` |
| Computed or joined columns that other queries return too | `-- ResultType: CheckedFile`, a name of your choice | One generated `CheckedFile` struct |
| A result that no other query returns | None | The query's own struct |

Use `-- MapAs: files` instead when the function should live in the table's
package; the two tags cannot be combined.

Only the type of `Entities` or `Entity` changes. The functions stay in the
database package, with the same names, variants, result struct, and error
handling.

[main.go](main.go) calls the queries below. With the [examples](../README.md)
database running:

```sh
go run ./examples/result-types
```

The queries read the tables of
[0003_files.sql](../app/migrations/0003_files.sql). Generated functions are shown
without their bodies.

## Every column of a table

[`FilesByNameAsc.sql`](../app/queries/FilesByNameAsc.sql):

```sql
-- Returns: id name size added_at
-- ResultMode: many
-- ResultType: Files
SELECT id, name, size, added_at
FROM files
ORDER BY name ASC
```

[`App/queries.go`](../app/generated/App/queries.go) returns the `Entity` of
[`App/Files`](../app/generated/App/Files/entity.go):

```go
type QueryFilesByNameAscResult struct {
    Entities []*Files.Entity
    Error    error
    Result   sql.Result
}

func QueryFilesByNameAsc() *QueryFilesByNameAscResult
func QueryFilesByNameAscCtx(ctx context.Context) *QueryFilesByNameAscResult
func QueryFilesByNameAscTx(tx *sql.Tx) *QueryFilesByNameAscResult
func QueryFilesByNameAscCtxTx(ctx context.Context, tx *sql.Tx) *QueryFilesByNameAscResult
```

## Some columns of a table

`Returns` may list only some of the table's columns, in any order, but each name
must be the exact column name.
[`LargestFiles.sql`](../app/queries/LargestFiles.sql):

```sql
-- Returns: id name
-- ResultMode: many
-- ResultType: Files
SELECT id, name
FROM files
ORDER BY size DESC
LIMIT 10
```

```go
type QueryLargestFilesResult struct {
    Entities []*Files.Entity
    Error    error
    Result   sql.Result
}

func QueryLargestFiles() *QueryLargestFilesResult
func QueryLargestFilesCtx(ctx context.Context) *QueryLargestFilesResult
func QueryLargestFilesTx(tx *sql.Tx) *QueryLargestFilesResult
func QueryLargestFilesCtxTx(ctx context.Context, tx *sql.Tx) *QueryLargestFilesResult
```

Each entity has `Id` and `Name` set. `Size` and `AddedAt`, which the query does
not return, stay `""`, just like a returned column that is NULL or empty.

## A struct shared by queries

These three queries differ only in `ORDER BY`. They return the computed column
`checked`, so no table's `Entity` fits, and they share the name `CheckedFile`.
All queries that name a shared type must have the same `Returns` names in the
same order.

[`CheckedFilesByNameAsc.sql`](../app/queries/CheckedFilesByNameAsc.sql):

```sql
-- Params: id_playlist
-- Returns: id name size checked
-- ResultMode: many
-- ResultType: CheckedFile
SELECT f.id, f.name, f.size, pf.id_file IS NOT NULL AS checked
FROM files AS f
LEFT JOIN playlist_files AS pf ON pf.id_file = f.id AND pf.id_playlist = ?
ORDER BY f.name ASC
```

[`CheckedFilesByNameDesc.sql`](../app/queries/CheckedFilesByNameDesc.sql):

```sql
-- Params: id_playlist
-- Returns: id name size checked
-- ResultMode: many
-- ResultType: CheckedFile
SELECT f.id, f.name, f.size, pf.id_file IS NOT NULL AS checked
FROM files AS f
LEFT JOIN playlist_files AS pf ON pf.id_file = f.id AND pf.id_playlist = ?
ORDER BY f.name DESC
```

[`CheckedFilesBySizeDesc.sql`](../app/queries/CheckedFilesBySizeDesc.sql):

```sql
-- Params: id_playlist
-- Returns: id name size checked
-- ResultMode: many
-- ResultType: CheckedFile
SELECT f.id, f.name, f.size, pf.id_file IS NOT NULL AS checked
FROM files AS f
LEFT JOIN playlist_files AS pf ON pf.id_file = f.id AND pf.id_playlist = ?
ORDER BY f.size DESC
```

`App/queries.go` declares the struct once, with a `Name…` constant per field:

```go
type CheckedFile struct {
    Id      string
    Name    string
    Size    string
    Checked string
}

const (
    NameId      = "Id"
    NameName    = "Name"
    NameSize    = "Size"
    NameChecked = "Checked"
)

type QueryCheckedFilesByNameAscResult struct {
    Entities []*CheckedFile
    Error    error
    Result   sql.Result
}

func QueryCheckedFilesByNameAsc(params *QueryParams) *QueryCheckedFilesByNameAscResult
func QueryCheckedFilesByNameAscCtx(ctx context.Context, params *QueryParams) *QueryCheckedFilesByNameAscResult
func QueryCheckedFilesByNameAscTx(tx *sql.Tx, params *QueryParams) *QueryCheckedFilesByNameAscResult
func QueryCheckedFilesByNameAscCtxTx(ctx context.Context, tx *sql.Tx, params *QueryParams) *QueryCheckedFilesByNameAscResult

type QueryCheckedFilesByNameDescResult struct {
    Entities []*CheckedFile
    Error    error
    Result   sql.Result
}

func QueryCheckedFilesByNameDesc(params *QueryParams) *QueryCheckedFilesByNameDescResult
func QueryCheckedFilesByNameDescCtx(ctx context.Context, params *QueryParams) *QueryCheckedFilesByNameDescResult
func QueryCheckedFilesByNameDescTx(tx *sql.Tx, params *QueryParams) *QueryCheckedFilesByNameDescResult
func QueryCheckedFilesByNameDescCtxTx(ctx context.Context, tx *sql.Tx, params *QueryParams) *QueryCheckedFilesByNameDescResult

type QueryCheckedFilesBySizeDescResult struct {
    Entities []*CheckedFile
    Error    error
    Result   sql.Result
}

func QueryCheckedFilesBySizeDesc(params *QueryParams) *QueryCheckedFilesBySizeDescResult
func QueryCheckedFilesBySizeDescCtx(ctx context.Context, params *QueryParams) *QueryCheckedFilesBySizeDescResult
func QueryCheckedFilesBySizeDescTx(tx *sql.Tx, params *QueryParams) *QueryCheckedFilesBySizeDescResult
func QueryCheckedFilesBySizeDescCtxTx(ctx context.Context, tx *sql.Tx, params *QueryParams) *QueryCheckedFilesBySizeDescResult
```

Shared types that have a field in common also have its constant in common:
`appdb.NameId` is declared once and serves every shared type with an `Id`.

## A single row of a shared struct

`many` and `one` queries can share a type. [`CheckedFileById.sql`](../app/queries/CheckedFileById.sql):

```sql
-- Params: id_playlist id
-- Returns: id name size checked
-- ResultMode: one
-- ResultType: CheckedFile
SELECT f.id, f.name, f.size, pf.id_file IS NOT NULL AS checked
FROM files AS f
LEFT JOIN playlist_files AS pf ON pf.id_file = f.id AND pf.id_playlist = ?
WHERE f.id = ?
```

```go
type QueryCheckedFileByIdResult struct {
    Entity *CheckedFile
    Error  error
    Result sql.Result
    Exists bool
}

func QueryCheckedFileById(params *QueryParams) *QueryCheckedFileByIdResult
func QueryCheckedFileByIdCtx(ctx context.Context, params *QueryParams) *QueryCheckedFileByIdResult
func QueryCheckedFileByIdTx(tx *sql.Tx, params *QueryParams) *QueryCheckedFileByIdResult
func QueryCheckedFileByIdCtxTx(ctx context.Context, tx *sql.Tx, params *QueryParams) *QueryCheckedFileByIdResult
```

## Reading a shared type

Without `ResultType`, a function that reads the rows of all three queries has to
be generic over their structs and convert each row to one of them:

```go
type checkedRow interface {
    appdb.QueryCheckedFilesByNameAscResultInner |
        appdb.QueryCheckedFilesByNameDescResultInner |
        appdb.QueryCheckedFilesBySizeDescResultInner
}

func checkedNames[Row checkedRow](rows []*Row) []string {
    var names []string
    for _, row := range rows {
        file := appdb.QueryCheckedFilesByNameAscResultInner(*row)
        if file.Checked == "1" {
            names = append(names, file.Name)
        }
    }
    return names
}
```

With `-- ResultType: CheckedFile`, a plain function is enough, and it takes the
`Entities` of any of the three results:

```go
func checkedNames(rows []*appdb.CheckedFile) []string {
    var names []string
    for _, file := range rows {
        if file.Checked == "1" {
            names = append(names, file.Name)
        }
    }
    return names
}
```

## Result type errors

Generation fails before it writes `queries.go` when a `ResultType` is invalid.
Each message below is the full text of the error that `runner.Run` returns; the
CLI logs it with escaped quotes.

A table's query returns a name that is not exactly one of its columns, such as a
computed one. Correct the name, remove the column, or use a shared type:

```sql
-- CheckedFilesByNameAsc.sql
-- Returns: id name size checked
-- ResultType: Files
```

```text
verify queries: named query "CheckedFilesByNameAsc": query: -- Returns name is not a column of the -- ResultType table: "checked" is not in table "files"
```

Queries that share a type have different `Returns`, including the same names in
another order:

```sql
-- CheckedFilesByNameAsc.sql
-- Returns: id name size checked
-- ResultType: CheckedFile

-- CheckedFilesByNameDesc.sql
-- Returns: id name checked
-- ResultType: CheckedFile
```

```text
verify queries: named query "CheckedFilesByNameDesc": query: queries that share a -- ResultType must have the same -- Returns: CheckedFile has "id name checked" here and "id name size checked" in named query "CheckedFilesByNameAsc"
```

A shared type's name clashes with another name. Each of these is the
`ResultType` of `CheckedFilesByNameAsc.sql`:

| `ResultType` | Clashes with | Error |
| --- | --- | --- |
| `Playlist_Files` | A table, whose Go name it matches except for case or separators | `verify queries: named query "CheckedFilesByNameAsc": query: -- ResultType conflicts with a name in the generated code: Playlist_Files resembles table "playlist_files", whose Go name is PlaylistFiles` |
| `Entity` | The type of a table's rows | `verify queries: named query "CheckedFilesByNameAsc": query: -- ResultType conflicts with a name in the generated code: Entity, the type of every table's rows` |
| `QueryLargestFilesResult` | A type or function generated for a query | `create queries file: named query "CheckedFilesByNameAsc": query: -- ResultType conflicts with a name in the generated code: QueryLargestFilesResult, which named query "LargestFiles" also generates` |
| `QueryParams` | Another name in `queries.go` | `create queries file: named query "CheckedFilesByNameAsc": query: -- ResultType conflicts with a name in the generated code: QueryParams, which the generated queries.go already declares` |
| `type` | A Go keyword | `load queries: validate query file "CheckedFilesByNameAsc.sql": query: -- ResultType must be an exported Go identifier: "type" is a Go keyword` |

A `Name…` constant can clash too, such as `NameId` with the package of a table
named `name_id`.

The tag also fails with a name that is not an exported Go identifier, such as
`files`; with `ResultMode: exec`, which returns no rows; and with `MapAs`:

```text
load queries: validate query file "LargestFiles.sql": query: -- ResultType must be an exported Go identifier: "files"
load queries: validate query file "DeleteFile.sql": query: -- ResultType requires -- ResultMode: many or one: ResultMode is "exec"
load queries: validate query file "LargestFiles.sql": query: -- ResultType cannot be combined with -- MapAs: "files"
```
