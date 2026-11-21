package util

import (
	"path"
	"strings"
	"unicode/utf8"
)

// QuotedEnd returns the offset just past the SQL quoted text that starts at
// s[i] with ', ", or `, or -1 when it is unterminated. A doubled quote stands
// for one quote, and in '…' and "…" a backslash escapes the next byte, as in
// MariaDB's default SQL mode.
func QuotedEnd(s string, i int) int {
	quote := s[i]
	for j := i + 1; j < len(s); j++ {
		switch s[j] {
		case quote:
			if j+1 < len(s) && s[j+1] == quote {
				j++
				continue
			}
			return j + 1
		case '\\':
			if quote != '`' {
				j++
			}
		}
	}
	return -1
}

// LineEnd returns the offset of the first newline at or after s[i], or len(s)
// when there is none. It ends a -- or # comment that starts at s[i].
func LineEnd(s string, i int) int {
	if j := strings.IndexByte(s[i:], '\n'); j >= 0 {
		return i + j
	}
	return len(s)
}

// SQLTokenStart returns the offset of the first byte at or after s[i] that is
// neither SQL whitespace nor inside a # comment, or len(s) when there is none.
func SQLTokenStart(s string, i int) int {
	for i < len(s) {
		switch {
		case IsSQLSpace(s[i]):
			i++
		case s[i] == '#':
			i = LineEnd(s, i)
		default:
			return i
		}
	}
	return len(s)
}

// IsSQLSpace reports whether c is SQL whitespace.
func IsSQLSpace(c byte) bool {
	return c == ' ' || c == '\t' || c == '\n' || c == '\r' || c == '\f' || c == '\v'
}

// IsSQLWordByte reports whether c can belong to an unquoted SQL word.
func IsSQLWordByte(c byte) bool {
	return c == '_' || c == '$' || c >= 0x80 ||
		'0' <= c && c <= '9' || 'a' <= c && c <= 'z' || 'A' <= c && c <= 'Z'
}

// QuoteIdent quotes a MariaDB identifier with backticks, doubling any backtick
// inside it.
func QuoteIdent(name string) string {
	return "`" + strings.ReplaceAll(name, "`", "``") + "`"
}

// StripSQLComments removes the comments MariaDB ignores from s: # and --
// line comments, keeping the newline that ends them, and /* */ block comments,
// each replaced by a space so that the tokens around it stay apart.
// A -- comment needs whitespace, a control character, or the end of s after
// it, so a--1 stays. Executable comments (/*! */ and /*M! */) and optimizer
// hints (/*+ */) stay, since MariaDB reads them. Quoted text is kept as
// QuotedEnd describes; unterminated quoted text runs to the end of s. An
// unterminated /* comment is kept with the rest of s, so that MariaDB rejects
// the query as it would the original.
func StripSQLComments(s string) string {
	return stripSQL(s, true)
}

// SQLSyntax returns s without the comments StripSQLComments removes and with
// the content of each quoted text dropped, so that 'a?b' keeps only its two
// quotes. The content of unterminated quoted text or of an unterminated /*
// comment runs to the end of s and is dropped too. Searching the result finds
// only SQL syntax, such as placeholders.
func SQLSyntax(s string) string {
	return stripSQL(s, false)
}

// CountPlaceholders returns the number of ? placeholders in query, outside
// quoted text and comments.
func CountPlaceholders(query string) int {
	return strings.Count(SQLSyntax(query), "?")
}

// HasPlaceholder reports whether query holds a ? placeholder outside quoted
// text and comments.
func HasPlaceholder(query string) bool {
	return strings.Contains(SQLSyntax(query), "?")
}

// TrimSQLStatementEnd returns query without trailing SQL whitespace and
// semicolons, so that another statement can enclose it.
func TrimSQLStatementEnd(query string) string {
	return strings.TrimRightFunc(query, func(r rune) bool {
		return r == ';' || r < utf8.RuneSelf && IsSQLSpace(byte(r))
	})
}

// stripSQL implements StripSQLComments and, without keepQuoted, SQLSyntax.
func stripSQL(s string, keepQuoted bool) string {
	var out strings.Builder
	for i := 0; i < len(s); i++ {
		switch c := s[i]; {
		case c == '\'' || c == '"' || c == '`':
			end := QuotedEnd(s, i)
			if end < 0 {
				end = len(s)
			}
			if keepQuoted {
				out.WriteString(s[i:end])
			} else {
				out.WriteByte(c)
				out.WriteByte(c)
			}
			i = end - 1
		case c == '#' || isLineComment(s, i):
			i = LineEnd(s, i) - 1 // the next iteration writes the newline
		case strings.HasPrefix(s[i:], "/*") && !isKeptComment(s[i+2:]):
			end := strings.Index(s[i+2:], "*/")
			if end < 0 {
				// MariaDB rejects an unterminated comment, so keep it.
				if keepQuoted {
					out.WriteString(s[i:])
				} else {
					out.WriteString("/*")
				}
				return out.String()
			}
			out.WriteByte(' ') // a comment separates the tokens around it
			i += 2 + end + 1
		default:
			out.WriteByte(c)
		}
	}
	return out.String()
}

// IsSQLLineComment reports whether line, without leading whitespace, starts
// with a # or -- comment as StripSQLComments defines them.
func IsSQLLineComment(line string) bool {
	return strings.HasPrefix(line, "#") || isLineComment(line, 0)
}

// isLineComment reports whether a -- comment starts at s[i].
func isLineComment(s string, i int) bool {
	return strings.HasPrefix(s[i:], "--") && (i+2 == len(s) || s[i+2] <= ' ' || s[i+2] == 0x7f)
}

// isKeptComment reports whether the text after a /* opens a comment that
// MariaDB reads: an executable comment or an optimizer hint.
func isKeptComment(rest string) bool {
	return strings.HasPrefix(rest, "!") || strings.HasPrefix(rest, "M!") || strings.HasPrefix(rest, "+")
}

// IsSQLFile reports whether name has the .sql extension in any ASCII case.
func IsSQLFile(name string) bool {
	return strings.ToLower(path.Ext(name)) == ".sql"
}
