package errs

import "errors"

var (
	ErrDatabaseRequired        = errors.New("migrate: opts.DB is required")
	ErrMultiStatementsRequired = errors.New("migrate: database connection must support multiple statements")
	ErrInvalidSessionState     = errors.New("migrate: invalid database session state")
	ErrInvalidFilename         = errors.New("migrate: filename must match {positive_version}_{name}.sql with a uint64 version")
	ErrDuplicateVersion        = errors.New("migrate: duplicate migration version")
	ErrVersionGap              = errors.New("migrate: missing migration version")
	ErrLockTimeout             = errors.New("migrate: could not acquire advisory lock within timeout")
	ErrLockFailed              = errors.New("migrate: could not acquire advisory lock")
	ErrLockReleaseFailed       = errors.New("migrate: advisory lock release not confirmed")
	ErrVersionUpdateFailed     = errors.New("migrate: version update expected to affect one row")
	ErrMigrationFailed         = errors.New("migrate: migration execution failed")
)

// Formats for migrate errors.
const (
	FmtReadSQLDirectory           = "read SQL directory %q: %w"
	FmtFilenameVersionNotPositive = "%w: %q: version must be positive"
	FmtDuplicateVersionFiles      = "%w: %d in %q and %q"
	FmtVersionGapBefore           = "%w: expected %d before %q (version %d)"
	FmtAcquireConnection          = "migrate: acquire connection: %w"
	FmtGetLockReturned            = "%w: GET_LOCK returned %d"
	FmtReleaseAdvisoryLock        = "migrate: release advisory lock: %w"
	FmtReadSessionState           = "migrate: read session state: %w"
	FmtSessionDatabase            = "%w: expected database %q, got %q"
	FmtSessionAutocommit          = "%w: require autocommit enabled and no open transaction (autocommit=%t, in_transaction=%t)"
	FmtCreateVersionTable         = "migrate: create version table: %w"
	FmtInitializeVersion          = "migrate: initialize version: %w"
	FmtReadVersion                = "migrate: read version: %w"
	FmtVersionUpdateCount         = "%w, got %d"
	FmtMigrationRead              = "%w: read %q (version %d): %w"
	FmtMigrationExecute           = "%w: execute %q (version %d): %w"
	FmtMigrationValidateSession   = "%w: validate session after %q (version %d): %w"
	FmtMigrationSaveVersion       = "%w: save version after %q (version %d): %w"
)
