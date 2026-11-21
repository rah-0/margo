package errs

import "errors"

var (
	ErrDatabaseNotSelected = errors.New("database: must be selected")
)

// Formats for database errors, shared by the db and runner packages.
const (
	FmtCloseDatabase      = "close database: %w"
	FmtReadDatabaseTables = "read database tables: %w"
	FmtReadTableFields    = "read fields for table %q: %w"
)

// Formats for errors from the db package.
const (
	FmtConnectDatabaseServer       = "connect to database server: %w"
	FmtCreateDatabase              = "create database %q: %w"
	FmtCloseDatabaseServer         = "close database server connection: %w"
	FmtConfigureDatabaseConnection = "configure database connection: %w"
	FmtPingDatabase                = "ping database: %w"
	FmtQueryDatabaseTables         = "query database tables: %w"
	FmtScanDatabaseTableName       = "scan database table name: %w"
	FmtQueryTableFields            = "query fields for table %q: %w"
	FmtScanTableFields             = "scan fields for table %q: %w"
)
