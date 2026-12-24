// Package queries holds the custom SQL of the examples.
package queries

import "embed"

// Files holds the queries at its root, as runner.Inputs expects.
//
//go:embed *.sql
var Files embed.FS
