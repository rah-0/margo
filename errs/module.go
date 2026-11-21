package errs

import "errors"

var (
	ErrGoModuleNotFound        = errors.New("go.mod: not found in any parent")
	ErrModuleDirectiveNotFound = errors.New("go.mod: module directive not found")
)

// Formats for go.mod errors.
const (
	FmtReadFile                  = "read %q: %w"
	FmtResolveOutputPathRelative = "resolve output path %q relative to %q: %w"
	FmtGoModuleNotFound          = "%w of %q"
)
