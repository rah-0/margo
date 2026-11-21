package util_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/rah-0/margo/util"
)

type capitalizeCase struct {
	input  string
	output string
}

type parseResultModeCase struct {
	input  string
	output string
}

type fieldsOrNilCase struct {
	input string
	want  []string
}

type joinMapCase struct {
	name  string
	items []string
	sep   string
	f     func(string) string
	want  string
}

func TestCapitalize(t *testing.T) {
	tests := []capitalizeCase{
		{"", ""},
		{"a", "A"},
		{"A", "A"},
		{"abc", "Abc"},
		{"Abc", "Abc"},
		{"ABC", "Abc"},
		{"äbc", "Äbc"},
		{"ÄBC", "Äbc"},
		{"1test", "1test"},
		{"тест", "Тест"}, // Cyrillic
	}

	for _, tt := range tests {
		got := util.Capitalize(tt.input)
		if got != tt.output {
			t.Errorf("Capitalize(%q) = %q; want %q", tt.input, got, tt.output)
		}
	}
}

func TestParseResultMode(t *testing.T) {
	tests := []parseResultModeCase{
		{"", "many"},
		{"   ", "many"},
		{"many", "many"},
		{"one", "one"},
		{"exec", "exec"},
		{" ONE ", "one"},
		{"Exec", "exec"},
		{"one, many", "one"},
		{"exec,one", "exec"},
		{"Single", "single"},
		{"rows, exec", "rows"},
		{" , one", "many"},
	}

	for _, tt := range tests {
		if got := util.ParseResultMode(tt.input); got != tt.output {
			t.Errorf("ParseResultMode(%q) = %q; want %q", tt.input, got, tt.output)
		}
	}
}

func TestNormalizeResultMode(t *testing.T) {
	t.Parallel()
	for _, tc := range []stringMapCase{
		{"", "many"},
		{"many", "many"},
		{"one", "one"},
		{"exec", "exec"},
		{"MANY", "many"},
		{"One", "one"},
		{"EXEC", "exec"},
		{"Single", "single"},
		// Unlike ParseResultMode, it neither trims nor cuts at a comma.
		{" one ", " one "},
		{"   ", "   "},
		{"One, many", "one, many"},
	} {
		if got := util.NormalizeResultMode(tc.input); got != tc.want {
			t.Errorf("NormalizeResultMode(%q) = %q; want %q", tc.input, got, tc.want)
		}
	}
}

func TestFieldsOrNil(t *testing.T) {
	t.Parallel()
	for _, tc := range []fieldsOrNilCase{
		{"", nil},
		{"   ", nil},
		{" \t\r\n", nil},
		{"id", []string{"id"}},
		{" id  name\tage\n", []string{"id", "name", "age"}},
		{"\u00a0id\u2003name", []string{"id", "name"}},
	} {
		got := util.FieldsOrNil(tc.input)
		if (got == nil) != (tc.want == nil) || !slices.Equal(got, tc.want) {
			t.Errorf("FieldsOrNil(%q) = %#v; want %#v", tc.input, got, tc.want)
		}
	}
}

func TestJoinMap(t *testing.T) {
	t.Parallel()
	for _, tc := range []joinMapCase{
		{name: "nil", sep: ", ", f: strings.ToUpper, want: ""},
		{name: "empty", items: []string{}, sep: ", ", f: strings.ToUpper, want: ""},
		{name: "one", items: []string{"a"}, sep: ", ", f: strings.ToUpper, want: "A"},
		{name: "several", items: []string{"a", "b", "c"}, sep: ", ", f: util.QuoteIdent, want: "`a`, `b`, `c`"},
		{name: "empty separator", items: []string{"a", "b"}, sep: "", f: strings.ToUpper, want: "AB"},
		{name: "empty results", items: []string{"a", "b", "c"}, sep: "|", f: func(string) string { return "" }, want: "||"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			if got := util.JoinMap(tc.items, tc.sep, tc.f); got != tc.want {
				t.Fatalf("JoinMap(%q, %q) = %q; want %q", tc.items, tc.sep, got, tc.want)
			}
		})
	}

	var calls []string
	util.JoinMap([]string{"x", "y", "x"}, ",", func(item string) string {
		calls = append(calls, item)
		return item
	})
	if want := []string{"x", "y", "x"}; !slices.Equal(calls, want) {
		t.Fatalf("JoinMap called f with %q; want each item once, in order: %q", calls, want)
	}
}
