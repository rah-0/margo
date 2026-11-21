// Package errs defines MarGO's sentinel errors for use with errors.Is, and the
// formats MarGO passes to fmt.Errorf to add detail to them.
package errs

import "errors"

var (
	ErrConnectionRequired = errors.New("margo: DB or Connection is required")
	ErrConnectionConflict = errors.New("margo: DB and Connection cannot both be supplied")
	ErrInvalidConnection  = errors.New("margo: invalid connection options")
)

// Formats for runner and connection option errors.
const (
	FmtValidateOptions               = "validate options: %w"
	FmtVerifyQueries                 = "verify queries: %w"
	FmtReadFilesystemRoot            = "read %s filesystem root: %w"
	FmtConnectionMissing             = "%w: missing %s"
	FmtConnectionPortEmpty           = "%w: -dbPort: must not be empty"
	FmtConnectDatabase               = "connect to database: %w"
	FmtReadSelectedDatabase          = "read selected database: %w"
	FmtMigrateDatabase               = "migrate database: %w"
	FmtLoadQueries                   = "load queries: %w"
	FmtCreateOutputDirectory         = "create output directory: %w"
	FmtResolveOutputDirectory        = "resolve output directory: %w"
	FmtCreateDatabaseOutputDirectory = "create database output directory: %w"
	FmtCreateTableOutputDirectories  = "create table output directories: %w"
	FmtCreateQueriesFile             = "create queries file: %w"
	FmtCreateEntityFile              = "create entity file for table %q: %w"
)
