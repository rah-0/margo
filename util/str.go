package util

import (
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/rah-0/margo/conf"
)

const (
	runeClassOther = iota
	runeClassLower
	runeClassUpper
	runeClassDigit
)

// Capitalize returns the string with only the first rune uppercased, rest lowercased.
func Capitalize(s string) string {
	if s == "" {
		return ""
	}
	r := []rune(s)
	r[0] = unicode.ToUpper(r[0])
	for i := 1; i < len(r); i++ {
		r[i] = unicode.ToLower(r[i])
	}
	return string(r)
}

// TrimPrefixCase trims the given prefix (case-sensitive) if present,
// returning the remainder and true. If not present, it returns the original string and false.
func TrimPrefixCase(s, prefix string) (string, bool) {
	s = strings.TrimSpace(s)
	if rest, ok := strings.CutPrefix(s, prefix); ok {
		return strings.TrimSpace(rest), true
	}
	return s, false
}

var separators = []rune{'_', '-', '.'}

// NormalizeString turns a database identifier into the name used in generated
// Go code by capitalizing its words, upper case first and lower case after,
// and joining them. A name that holds _, -, ., or a space splits only there,
// as in user_firstName → UserFirstname. Any other name splits where lower
// case, upper case, digits, and other characters meet, except that a capital
// starts a word with the lower case after it, as in HTTPServer → HttpServer
// and address2line → Address2Line. Invalid UTF-8 without those separators is
// one word.
func NormalizeString(input string) string {
	// Replace all separators with " "
	for _, sep := range separators {
		input = strings.ReplaceAll(input, string(sep), " ")
	}

	// snake_case path
	if strings.Contains(input, " ") {
		var out strings.Builder
		for part := range strings.SplitSeq(input, " ") {
			out.WriteString(Capitalize(part))
		}
		return out.String()
	}

	// Capitalize invalid UTF-8 as one word.
	if !utf8.ValidString(input) {
		return Capitalize(input)
	}

	runes := []rune(input)
	previousClass := runeClassOther
	for i, r := range runes {
		class := runeClassOther
		switch {
		case unicode.IsLower(r):
			class = runeClassLower
		case unicode.IsUpper(r):
			class = runeClassUpper
		case unicode.IsDigit(r):
			class = runeClassDigit
		}

		startsWord := i == 0 || class != previousClass
		// Keep a capital with its lowercase suffix: Server is one word.
		if previousClass == runeClassUpper && class == runeClassLower {
			startsWord = false
		}
		// The final capital in an acronym starts the next word: HTTPServer.
		if class == runeClassUpper && i+1 < len(runes) && unicode.IsLower(runes[i+1]) {
			startsWord = true
		}
		if startsWord {
			runes[i] = unicode.ToUpper(r)
		} else {
			runes[i] = unicode.ToLower(r)
		}
		previousClass = class
	}
	return string(runes)
}

// FieldsOrNil splits s around whitespace like strings.Fields, but returns nil
// when s holds no field.
func FieldsOrNil(s string) []string {
	if strings.TrimSpace(s) == "" {
		return nil
	}
	return strings.Fields(s)
}

// JoinMap applies f to each item and joins the results with sep.
func JoinMap(items []string, sep string, f func(string) string) string {
	var out strings.Builder
	for i, item := range items {
		if i > 0 {
			out.WriteString(sep)
		}
		out.WriteString(f(item))
	}
	return out.String()
}

// NormalizeResultMode lowercases a ResultMode value and maps an empty one to
// "many", the default.
func NormalizeResultMode(mode string) string {
	if mode == "" {
		return conf.ResultModeMany
	}
	return strings.ToLower(mode)
}

// ParseResultMode normalizes the value of a -- ResultMode: tag to lower case.
// An empty value defaults to "many". If the tag has multiple values (e.g.
// "one, many"), only the first is used. A value other than "one", "many" or
// "exec" is kept so that query validation can report it.
func ParseResultMode(v string) string {
	if i := strings.IndexByte(v, ','); i >= 0 {
		v = v[:i]
	}
	return NormalizeResultMode(strings.TrimSpace(v))
}
