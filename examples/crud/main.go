// Run with: go run ./examples/crud
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	"os"

	"github.com/rah-0/margo/examples/app"
	appdb "github.com/rah-0/margo/examples/app/generated/App"
	users "github.com/rah-0/margo/examples/app/generated/App/Users"
)

func main() {
	port := flag.String("port", app.DefaultPort, "MariaDB port")
	flag.Parse()
	if err := run(context.Background(), *port, os.Stdout); err != nil {
		log.Fatal(err)
	}
}

func run(ctx context.Context, port string, output io.Writer) (err error) {
	database, err := app.Open(ctx, port)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, database.Close()) }()

	// The rollback leaves the database unchanged. Commit instead to keep changes.
	tx, err := appdb.NewCtxTx(ctx)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, tx.Rollback()) }()

	// WithInsert leaves email to its database default.
	ada := &users.Entity{Id: "1", Name: "Ada"}
	inserted := ada.DBInsertCtxTx(ctx, tx, users.NewQueryParams().WithInsert(users.FieldId, users.FieldName))
	if inserted.Error != nil {
		return inserted.Error
	}

	ada.Email = "ada@example.com"
	updated := ada.DBUpdateCtxTx(ctx, tx, users.NewQueryParams().WithUpdate(users.FieldEmail).WithWhere(users.FieldId))
	if updated.Error != nil {
		return updated.Error
	}

	selected := (&users.Entity{Name: "Ada"}).DBSelectCtxTx(ctx, tx, users.NewQueryParams().
		WithSelect(users.FieldId, users.FieldEmail).
		WithWhere(users.FieldName))
	if selected.Error != nil {
		return selected.Error
	}
	for _, user := range selected.Entities {
		fmt.Fprintf(output, "Selected: id=%s email=%s\n", user.Id, user.Email)
	}

	// GetUserById.sql is mapped to the users table, so it returns its Entity.
	found := users.QueryGetUserByIdCtxTx(ctx, tx, users.NewQueryParams().WithParams("1"))
	if found.Error != nil {
		return found.Error
	}
	if found.Exists {
		fmt.Fprintf(output, "Found: %s\n", found.Entity.Name)
	}

	deleted := ada.DBDeleteCtxTx(ctx, tx, users.NewQueryParams().WithWhere(users.FieldId))
	if deleted.Error != nil {
		return deleted.Error
	}
	count, err := deleted.Result.RowsAffected()
	if err != nil {
		return err
	}
	fmt.Fprintf(output, "Deleted: %d\n", count)
	return nil
}
