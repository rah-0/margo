// Run with: go run ./examples/generate
package main

import (
	"context"
	"flag"
	"log"

	"github.com/rah-0/margo/examples/app/migrations"
	"github.com/rah-0/margo/examples/app/queries"
	"github.com/rah-0/margo/runner"
	"github.com/rah-0/margo/structs"
)

func main() {
	port := flag.String("port", "3307", "MariaDB port")
	output := flag.String("output", "examples/app/generated", "output directory inside a Go module")
	flag.Parse()
	if err := run(context.Background(), *port, *output); err != nil {
		log.Fatal(err)
	}
}

// run applies the migrations, creating the database if it is missing, and then
// generates the bindings of the migrated schema and the queries.
func run(ctx context.Context, port, output string) error {
	return runner.Run(ctx, runner.Options{
		Connection: &structs.ConnectionOptions{
			User:     "root",
			Password: "margo",
			Host:     "127.0.0.1",
			Port:     port,
			Database: "app",
		},
		OutputPath: output,
		Inputs: runner.Inputs{
			Migrations: migrations.Files,
			Queries:    queries.Files,
		},
	})
}
