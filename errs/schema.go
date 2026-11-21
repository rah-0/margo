package errs

import "errors"

var (
	ErrDatabaseName         = errors.New("schema: database name must form an ASCII Go identifier valid in an import path")
	ErrTableName            = errors.New("schema: table name must form an ASCII Go identifier valid in an import path")
	ErrTableNameDuplicate   = errors.New("schema: table names must form Go identifiers that differ in more than case")
	ErrColumnName           = errors.New("schema: column name must form a Go identifier")
	ErrColumnNameDuplicate  = errors.New("schema: column names must form distinct Go identifiers")
	ErrDatabaseNameConflict = errors.New("schema: database name conflicts with a name in the generated code")
	ErrTableNameConflict    = errors.New("schema: table name conflicts with a name in the generated code")
	ErrColumnNameConflict   = errors.New("schema: column name conflicts with a name in the generated code")
)

// Formats for schema errors.
const (
	// FmtBecomes names a database, table, or column and the Go name it becomes.
	FmtBecomes = "%w: %q becomes %q"
	// FmtBothBecome names two tables or columns and the Go name they share.
	FmtBothBecome = "%w: %q and %q both become %s"
	// FmtBecomeCaseOnly names two tables and the Go names they become, which
	// differ only in case, as import paths of one build must not.
	FmtBecomeCaseOnly = "%w: %q and %q become %s and %s, which differ only in case"
	// FmtBecomesReserved names a database or table and the Go name it
	// becomes, a device name that Windows reserves and that the go command
	// therefore rejects as an element of an import path on every OS.
	FmtBecomesReserved = "%w: %q becomes %s, which Windows reserves as a device name"
	// FmtBecomesCaseOfPackage names a database, the Go name it becomes, and the
	// generated package beside it whose name differs from it only in case.
	FmtBecomesCaseOfPackage = "%w: %q becomes %s, which differs only in case from the generated package %s"
	// FmtBecomesDeclared names a table or column, the Go name it becomes, and
	// the generated file that already declares that name.
	FmtBecomesDeclared = "%w: %q becomes %s, which the generated %s already declares"
	// FmtBecomesMethod names a column, the struct field it becomes, and the
	// generated type that already has a method of that name.
	FmtBecomesMethod = "%w: %q becomes field %s, which the generated %s type already declares as a method"
)
