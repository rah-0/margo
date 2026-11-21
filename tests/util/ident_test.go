package util_test

import (
	"testing"

	"github.com/rah-0/margo/util"
)

func TestIsASCIIIdentifier(t *testing.T) {
	t.Parallel()
	for _, tc := range []stringPredicateCase{
		{"Alpha", true},
		{"alpha_2", true},
		{"_x", true},
		{"", false},
		{"1st", false},
		{"Über", false},
		{"数据", false},
		{"a-b", false},
		{"func", false},
	} {
		if got := util.IsASCIIIdentifier(tc.input); got != tc.want {
			t.Errorf("IsASCIIIdentifier(%q) = %t, want %t", tc.input, got, tc.want)
		}
	}
}

func TestIsExportedIdentifier(t *testing.T) {
	t.Parallel()
	for _, tc := range []stringPredicateCase{
		{"Alpha", true},
		{"A", true},
		{"A1_b", true},
		{"ÄrgerID", true},
		{"Παράδειγμα", true},
		{"alpha", false},
		{"_Alpha", false},
		{"1Alpha", false},
		{"東京", false},
		{"", false},
		{"A-b", false},
		{"A.b", false},
		{"A b", false},
		{"A\xff", false},
	} {
		if got := util.IsExportedIdentifier(tc.input); got != tc.want {
			t.Errorf("IsExportedIdentifier(%q) = %v; want %v", tc.input, got, tc.want)
		}
	}
}

func TestIsIdentifierSuffix(t *testing.T) {
	t.Parallel()
	for _, tc := range []stringPredicateCase{
		{"GetUsers", true},
		{"getUsers", true},
		{"get_users", true},
		{"1x", true},
		{"1", true},
		{"_", true},
		{"func", true}, // a keyword can follow the prefix
		{"Ärger", true},
		{"ärger", true},
		{"東京", true},
		{"x١", true}, // a Unicode decimal digit
		{"", false},
		{"a-b", false},
		{"a.b", false},
		{"a b", false},
		{"a²", false}, // a superscript is not a decimal digit
		{"a\xff", false},
	} {
		if got := util.IsIdentifierSuffix(tc.input); got != tc.want {
			t.Errorf("IsIdentifierSuffix(%q) = %v; want %v", tc.input, got, tc.want)
		}
	}
}
