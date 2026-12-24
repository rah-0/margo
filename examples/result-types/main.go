// Run with: go run ./examples/result-types
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	"os"
	"strings"

	"github.com/rah-0/margo/examples/app"
	appdb "github.com/rah-0/margo/examples/app/generated/App"
	files "github.com/rah-0/margo/examples/app/generated/App/Files"
)

func main() {
	port := flag.String("port", app.DefaultPort, "MariaDB port")
	flag.Parse()
	if err := run(context.Background(), *port, os.Stdout); err != nil {
		log.Fatal(err)
	}
}

// checkedNames reads the rows of every query whose ResultType is CheckedFile.
func checkedNames(rows []*appdb.CheckedFile) []string {
	var names []string
	for _, file := range rows {
		if file.Checked == "1" {
			names = append(names, file.Name)
		}
	}
	return names
}

// fileNames reads the rows of every query whose ResultType is Files, and those
// of the table's own functions.
func fileNames(rows []*files.Entity) []string {
	var names []string
	for _, file := range rows {
		names = append(names, file.Name)
	}
	return names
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

	for _, file := range []*files.Entity{
		{Id: "1", Name: "a.flac", Size: "300", AddedAt: "2026-01-01 00:00:00"},
		{Id: "2", Name: "b.flac", Size: "100", AddedAt: "2026-01-02 00:00:00"},
		{Id: "3", Name: "c.flac", Size: "200", AddedAt: "2026-01-03 00:00:00"},
	} {
		if result := file.DBInsertCtxTx(ctx, tx, nil); result.Error != nil {
			return result.Error
		}
	}
	linked := appdb.ExecInsertPlaylistFilesCtxTx(ctx, tx, []*appdb.QueryInsertPlaylistFilesRow{
		{IdPlaylist: "7", IdFile: "1"},
		{IdPlaylist: "7", IdFile: "3"},
	})
	if linked.Error != nil {
		return linked.Error
	}

	// Both queries return the Entity of the files table.
	byName := appdb.QueryFilesByNameAscCtxTx(ctx, tx)
	if byName.Error != nil {
		return byName.Error
	}
	fmt.Fprintf(output, "By name: %s\n", strings.Join(fileNames(byName.Entities), " "))
	largest := appdb.QueryLargestFilesCtxTx(ctx, tx)
	if largest.Error != nil {
		return largest.Error
	}
	fmt.Fprintf(output, "Largest: %s\n", strings.Join(fileNames(largest.Entities), " "))
	// LargestFiles.sql returns only id and name.
	fmt.Fprintf(output, "Largest has size: %q\n", largest.Entities[0].Size)

	// These queries share the CheckedFile struct.
	playlist := appdb.NewQueryParams().WithParams("7")
	ascending := appdb.QueryCheckedFilesByNameAscCtxTx(ctx, tx, playlist)
	if ascending.Error != nil {
		return ascending.Error
	}
	fmt.Fprintf(output, "Checked by name: %s\n", strings.Join(checkedNames(ascending.Entities), " "))
	descending := appdb.QueryCheckedFilesByNameDescCtxTx(ctx, tx, playlist)
	if descending.Error != nil {
		return descending.Error
	}
	fmt.Fprintf(output, "Checked by name, descending: %s\n", strings.Join(checkedNames(descending.Entities), " "))

	one := appdb.QueryCheckedFileByIdCtxTx(ctx, tx, appdb.NewQueryParams().WithParams("7", "2"))
	if one.Error != nil {
		return one.Error
	}
	if one.Exists {
		fmt.Fprintf(output, "%s of %s: %s\n", appdb.NameChecked, one.Entity.Name, one.Entity.Checked)
	}
	return nil
}
