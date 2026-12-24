// Run with: go run ./examples/multi-row-writes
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

	// With MapAs, the rows are the table's entities. The second call updates
	// Grace and inserts Alan.
	for _, rows := range [][]*users.Entity{
		{{Id: "1", Name: "Ada", Email: "ada@example.com"}, {Id: "2", Name: "Grace"}},
		{{Id: "2", Name: "Grace", Email: "grace@example.com"}, {Id: "3", Name: "Alan"}},
	} {
		if result := users.ExecUpsertUsersCtxTx(ctx, tx, rows); result.Error != nil {
			return result.Error
		}
	}
	stored := users.DBSelectAllCtxTx(ctx, tx)
	if stored.Error != nil {
		return stored.Error
	}
	for _, user := range stored.Entities {
		fmt.Fprintf(output, "User: id=%s name=%s email=%q\n", user.Id, user.Name, user.Email)
	}

	// Without MapAs, the rows are a type generated for the query.
	linked := appdb.ExecInsertPlaylistFilesCtxTx(ctx, tx, []*appdb.QueryInsertPlaylistFilesRow{
		{IdPlaylist: "1", IdFile: "10"},
		{IdPlaylist: "1", IdFile: "11"},
	})
	if linked.Error != nil {
		return linked.Error
	}
	count, err := linked.Result.RowsAffected()
	if err != nil {
		return err
	}
	fmt.Fprintf(output, "Linked files: %d\n", count)
	return nil
}
