# Multi-row writes

`-- Rows` on an `exec` query writes a slice of rows in one call. Write the SQL
for one row; MarGO sends all rows in one statement.

[main.go](main.go) calls the queries below. With the [examples](../README.md)
database running:

```sh
go run ./examples/multi-row-writes
```

## Rows of a table

[`UpsertUsers.sql`](../app/queries/UpsertUsers.sql):

```sql
-- ResultMode: exec
-- MapAs: users
-- Rows: id name email
INSERT INTO users (id, name, email)
VALUES (?, ?, ?)
ON DUPLICATE KEY UPDATE name = VALUES(name), email = VALUES(email)
```

With `MapAs`, the function takes the table's entities instead of `QueryParams`:

```go
result := users.ExecUpsertUsersCtxTx(ctx, tx, []*users.Entity{
    {Id: "1", Name: "Ada", Email: "ada@example.com"},
    {Id: "2", Name: "Grace"},
})
```

## Rows of a generated type

[`InsertPlaylistFiles.sql`](../app/queries/InsertPlaylistFiles.sql):

```sql
-- ResultMode: exec
-- Rows: id_playlist id_file
INSERT INTO playlist_files (id_playlist, id_file)
VALUES (?, ?)
```

Without `MapAs`, the function takes `[]*Query<Name>Row`, a generated type with one
string field per name:

```go
result := appdb.ExecInsertPlaylistFilesCtxTx(ctx, tx, []*appdb.QueryInsertPlaylistFilesRow{
    {IdPlaylist: "1", IdFile: "10"},
    {IdPlaylist: "1", IdFile: "11"},
})
```

## Rules

- `-- Rows` lists one name per `?`, in order; a name may repeat. The statement
  must have exactly one `VALUES` tuple, holding every `?`.
- In `ON DUPLICATE KEY UPDATE`, use `VALUES(col)`; MariaDB does not support the
  `AS new` row alias.
- `""` binds as an empty string, not NULL. Write `NULLIF(?, '')` to store NULL.
- The statement must fit MariaDB's limits of 65,535 placeholders and
  `max_allowed_packet`. Split larger inputs across calls, in one transaction
  when they must succeed together.
- An empty slice does nothing; a nil element panics.
