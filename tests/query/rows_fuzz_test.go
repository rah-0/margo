package query_test

import (
	"testing"

	"github.com/rah-0/margo/query"
)

func FuzzCheckRows(f *testing.F) {
	for _, tc := range extractRowsCases() {
		f.Add(tc.content)
	}
	for _, tc := range checkRowsCases() {
		f.Add(tc.content)
	}

	f.Fuzz(func(t *testing.T, content string) {
		nq := query.ExtractNamedQuery(content, "Fuzz")
		if err := query.CheckRows(nq); err != nil || len(nq.Rows) == 0 {
			return
		}
		if nq.RowStart >= nq.RowEnd || nq.RowEnd > len(nq.Query) || nq.Query[nq.RowStart] != '(' || nq.Query[nq.RowEnd-1] != ')' {
			t.Fatalf("valid Rows metadata does not locate a tuple: RowStart=%d RowEnd=%d Query=%q", nq.RowStart, nq.RowEnd, nq.Query)
		}
	})
}
