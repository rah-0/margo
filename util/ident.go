package util

import (
	"go/token"
	"unicode/utf8"
)

// IsIdentifier reports whether s is a Go identifier and not a keyword.
func IsIdentifier(s string) bool {
	return token.IsIdentifier(s)
}

// IsASCIIIdentifier reports whether s is a Go identifier made only of ASCII
// letters, digits, and underscores, so that it can also be an element of an
// import path.
func IsASCIIIdentifier(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] >= utf8.RuneSelf {
			return false
		}
	}
	return token.IsIdentifier(s)
}

// IsExportedIdentifier reports whether s is an exported Go identifier.
func IsExportedIdentifier(s string) bool {
	return token.IsIdentifier(s) && token.IsExported(s)
}

// IsIdentifierSuffix reports whether s is non-empty and can follow a letter in a
// Go identifier, as a query name follows the Query or Exec prefix.
func IsIdentifierSuffix(s string) bool {
	return s != "" && token.IsIdentifier("X"+s)
}
