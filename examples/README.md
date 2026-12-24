# Examples

Each program uses one part of MarGO on a sample database.

| Example | Shows |
| --- | --- |
| [generate](generate/main.go) | Applying migrations and generating code from Go, with embedded SQL files. |
| [crud](crud/README.md) | Table operations and a table-mapped query in a transaction. |
| [result-types](result-types/README.md) | Queries that return a table's `Entity` or share one struct. |
| [multi-row-writes](multi-row-writes/README.md) | Inserting and updating a slice of rows with one statement. |

They share the [migrations](app/migrations), the [queries](app/queries), and the
[generated code](app/generated) of the sample database.

Start MariaDB and, once it accepts connections, run the examples from the
repository root. Run `generate` first; it creates the database:

```sh
docker run -d --rm --name margo-examples -e MARIADB_ROOT_PASSWORD=margo \
  -p 127.0.0.1:3307:3306 mariadb:12.3.3

go run ./examples/generate
go run ./examples/crud
go run ./examples/result-types
go run ./examples/multi-row-writes

docker rm -f margo-examples
```

The programs undo their changes to the rows, so they can run again. Use `-port`
for a different port.
