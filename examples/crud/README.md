# CRUD operations

[main.go](main.go) inserts, updates, selects, and deletes a user in one
transaction, and calls the table-mapped query
[`GetUserById.sql`](../app/queries/GetUserById.sql). With the
[examples](../README.md) database running:

```sh
go run ./examples/crud
```

Every operation takes its values from the entity. `NewQueryParams()` with the
`Field…` constants chooses columns; `WithWhere` compares the listed fields with
the entity's values, joined with `AND`:

```go
selected := (&users.Entity{Name: "Ada"}).DBSelectCtxTx(ctx, tx, users.NewQueryParams().
    WithSelect(users.FieldId, users.FieldEmail).
    WithWhere(users.FieldName))
if selected.Error != nil {
    return selected.Error
}
for _, user := range selected.Entities {
    fmt.Fprintf(output, "Selected: id=%s email=%s\n", user.Id, user.Email)
}
```

| Operation | Behavior |
| --- | --- |
| `entity.DBInsert(params)` | Inserts columns from `WithInsert`, all by default; omit columns that should receive database defaults. |
| `entity.DBUpdate(params)` | Requires both `WithUpdate` and `WithWhere`. |
| `entity.DBDelete(params)` | Deletes rows matching `WithWhere`; defaults to matching all columns. |
| `entity.DBSelect(params)` | Uses `WithSelect` and `WithWhere`; defaults to all columns and no filter. |
| `entity.DBExists(params)` | Requires non-nil params. Selects and filters on all columns unless specified; on a match, replaces the receiver with the selected values and sets `Exists`. |
| `users.DBSelectAll()` | Reads every row and column. |
| `users.DBTruncate()` | Truncates the table. |

Each operation also has `Ctx`, `Tx`, and `CtxTx` variants, such as
`DBInsertCtxTx(ctx, tx, params)`.
