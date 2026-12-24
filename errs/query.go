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
	ErrResultTypeName       = errors.New("query: -- ResultType must be an exported Go identifier")
	ErrResultTypeMode       = errors.New("query: -- ResultType requires -- ResultMode: many or one")
	ErrResultTypeMapAs      = errors.New("query: -- ResultType cannot be combined with -- MapAs")
	ErrResultTypeColumn     = errors.New("query: -- Returns name is not a column of the -- ResultType table")
	ErrResultTypeReturns    = errors.New("query: queries that share a -- ResultType must have the same -- Returns")
	ErrResultTypeConflict   = errors.New("query: -- ResultType conflicts with a name in the generated code")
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
	FmtReadQueriesDirectory = "read queries directory %q: %w"
	FmtReadQueryFile        = "read query file %q: %w"
	FmtValidateQueryFile    = "validate query file %q: %w"
	FmtDuplicateNameFiles   = "%w: %q in %q and %q"
	FmtSelectStarIndex      = "%w: query at index %d"
	FmtResultMode           = "%w: ResultMode is %q"
	FmtResultTypeKeyword    = "%w: %q is a Go keyword"
	FmtResultTypeEntity     = "%w: %s, the type of every table's rows"
	// FmtResultTypeNearTable names a ResultType, the table whose Go name it
	// resembles, and that Go name.
	FmtResultTypeNearTable = "%w: %s resembles table %q, whose Go name is %s"
	// FmtResultTypeColumn names a Returns name and the table that lacks it.
	FmtResultTypeColumn = "%w: %q is not in table %q"
	// FmtResultTypeReturns names a ResultType, the Returns of a query, and the
	// Returns and name of an earlier query with that ResultType.
	FmtResultTypeReturns = "%w: %s has %q here and %q in named query %q"

	FmtRowsCount              = "%w: %d names for %d placeholders"
	FmtRowsTupleOffsets       = "%w: tuple at %d-%d, metadata says %d-%d"
	FmtRowsUnterminatedQuote  = "%w: unterminated quoted text at offset %d"
	FmtRowsUnbalancedParens   = "%w: unbalanced parentheses at offset %d"
	FmtRowsNoTuple            = "%w: no VALUES tuple holds a placeholder"
	FmtRowsTuples             = "%w: %d VALUES tuples hold placeholders"
	FmtRowsPlaceholderOutside = "%w: placeholder at offset %d is outside the VALUES tuple"
	FmtRowsListExtraRow       = "%w: the VALUES list must hold only the row tuple"

	// FmtNamedQuery names the query that an error is about.
	FmtNamedQuery                 = "named query %q: %w"
	FmtVerifyAcquireConnection    = "acquire connection: %w"
	FmtVerifyReleaseConnection    = "release connection: %w"
	FmtNamedQueryPlaceholders     = "named query %q: %w: MarGO counts %d, the database %d"
	FmtNamedQueryCause            = "named query %q: %w: %w"
	FmtNamedQueryReturnsCount     = "named query %q: %w: %d names for %d result columns"
	FmtNamedQueryCloseStatement   = "named query %q: close prepared statement: %w"
	FmtNamedQueryBeginReadOnly    = "named query %q: begin read-only transaction: %w"
	FmtNamedQueryRollbackReadOnly = "named query %q: roll back read-only transaction: %w"
)
