package errs

import "errors"

var (
	ErrSelectStarNotAllowed = errors.New("query: SELECT * is not allowed")
	ErrQueryName            = errors.New("query: file name must contain only letters, digits, and underscores")
	ErrQueryNameDuplicate   = errors.New("query: duplicate query name")
	ErrQueryNameConflict    = errors.New("query: query name conflicts with a name in the generated code")
	ErrResultModeInvalid    = errors.New("query: -- ResultMode must be many, one, or exec")
	ErrReturnsRequired      = errors.New("query: -- Returns is required for ResultMode many and one")
	ErrMapAsTable           = errors.New("query: -- MapAs table does not exist")
	ErrReturnsName          = errors.New("query: -- Returns names must form distinct exported Go identifiers")
	ErrReturnsColumn        = errors.New("query: -- Returns name is not a column of the MapAs table")
	ErrReturnsCount         = errors.New("query: -- Returns must name every result column")
	ErrQueryPrepare         = errors.New("query: the database cannot prepare the SQL")
	ErrQueryPlaceholders    = errors.New("query: MarGO and the database count different placeholders")
	ErrRowsRequireExec      = errors.New("query: -- Rows requires -- ResultMode: exec")
	ErrRowsTuple            = errors.New("query: -- Rows requires one VALUES tuple holding every placeholder")
	ErrRowsCount            = errors.New("query: -- Rows must name every tuple placeholder")
	ErrRowsName             = errors.New("query: -- Rows names must form distinct exported Go identifiers")
	ErrRowsColumn           = errors.New("query: -- Rows name is not a column of the MapAs table")
)

// Formats for query errors.
const (
	FmtReadQueriesDirectory   = "read queries directory %q: %w"
	FmtReadQueryFile          = "read query file %q: %w"
	FmtValidateQueryFile      = "validate query file %q: %w"
	FmtDuplicateNameFiles     = "%w: %q in %q and %q"
	FmtSelectStarIndex        = "%w: query at index %d"
	FmtResultMode             = "%w: ResultMode is %q"
	FmtRowsCount              = "%w: %d names for %d placeholders"
	FmtRowsTupleOffsets       = "%w: tuple at %d-%d, metadata says %d-%d"
	FmtRowsUnterminatedQuote  = "%w: unterminated quoted text at offset %d"
	FmtRowsUnbalancedParens   = "%w: unbalanced parentheses at offset %d"
	FmtRowsNoTuple            = "%w: no VALUES tuple holds a placeholder"
	FmtRowsTuples             = "%w: %d VALUES tuples hold placeholders"
	FmtRowsPlaceholderOutside = "%w: placeholder at offset %d is outside the VALUES tuple"
	FmtRowsListExtraRow       = "%w: the VALUES list must hold only the row tuple"

	FmtVerifyAcquireConnection    = "acquire connection: %w"
	FmtVerifyReleaseConnection    = "release connection: %w"
	FmtNamedQueryPlaceholders     = "named query %q: %w: MarGO counts %d, the database %d"
	FmtNamedQueryCause            = "named query %q: %w: %w"
	FmtNamedQueryReturnsCount     = "named query %q: %w: %d names for %d result columns"
	FmtNamedQueryCloseStatement   = "named query %q: close prepared statement: %w"
	FmtNamedQueryBeginReadOnly    = "named query %q: begin read-only transaction: %w"
	FmtNamedQueryRollbackReadOnly = "named query %q: roll back read-only transaction: %w"
)
