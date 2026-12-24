// Package migrations holds the schema of the examples.
package migrations

import "embed"

// Files holds the migrations at its root, as runner.Inputs and migrate.Options
// expect.
//
//go:embed *.sql
var Files embed.FS
