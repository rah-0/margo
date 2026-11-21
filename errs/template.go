package errs

// Formats for template errors.
const (
	FmtResolveOutputModule    = "resolve output module %q: %w"
	FmtCreateSharedErrorsFile = "create shared errors file: %w"
	FmtCreateTableDirectory   = "create output directory for table %q: %w"
	FmtGenerateTableEntity    = "generate entity for table %q: %w"
	FmtNamedQueryDetail       = "named query %q: %w: %q"
	FmtNamedQueryBothBecome   = "named query %q: %w: %q and %q both become %s"
	FmtNamedQueryResultMode   = "named query %q: %w: ResultMode is %q"
	// FmtNamedQueryDeclared names a query, a Go name it generates, and the
	// generated file that already declares that name.
	FmtNamedQueryDeclared = "named query %q: %w: %s, which the generated %s already declares"
	// FmtNamedQueryAlsoGenerates names a query, a Go name it generates, and
	// an earlier query that generates the same name.
	FmtNamedQueryAlsoGenerates = "named query %q: %w: %s, which named query %q also generates"
	// FmtNamedQueryAlsoBecomes names a query, a Go name it generates, and the
	// kind and name of a table or column that becomes the same name.
	FmtNamedQueryAlsoBecomes = "named query %q: %w: %s, which %s %q also becomes"
)
