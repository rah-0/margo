package errs

// Formats that add detail to a sentinel error, shared across packages.
const (
	// FmtWrapCause wraps a sentinel and the error that caused it.
	FmtWrapCause = "%w: %w"
	// FmtWrapQuoted adds a quoted detail, such as a path, to a sentinel.
	FmtWrapQuoted = "%w: %q"
	// FmtWrapQuotedCause adds a quoted detail and the error that caused it to a sentinel.
	FmtWrapQuotedCause = "%w: %q: %w"
)
