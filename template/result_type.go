package template

import (
	"slices"

	"github.com/rah-0/margo/query"
	"github.com/rah-0/margo/structs"
)

// sharedType is a struct of queries.go that every general query with its name
// as ResultType returns.
type sharedType struct {
	name  string // the ResultType
	query string // the first query that names it, which declares it
}

// sharedTypes returns the types that general queries nqs share, in the order
// that the queries first name them. A ResultType that is the Go name of one of
// tns, all tables, is that table's Entity and not a shared type.
func sharedTypes(tns []string, nqs []structs.NamedQuery) []sharedType {
	var types []sharedType
	for _, nq := range nqs {
		if nq.ResultType == "" || query.ResultTypeTable(nq.ResultType, tns) != "" {
			continue
		}
		if slices.ContainsFunc(types, func(st sharedType) bool { return st.name == nq.ResultType }) {
			continue
		}
		types = append(types, sharedType{name: nq.ResultType, query: nq.Name})
	}
	return types
}
