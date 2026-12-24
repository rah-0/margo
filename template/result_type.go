package template

import (
	"slices"

	"github.com/rah-0/margo/query"
	"github.com/rah-0/margo/structs"
	"github.com/rah-0/margo/util"
)

// sharedType is a struct of queries.go that every general query with its name
// as ResultType returns.
type sharedType struct {
	name    string   // the ResultType
	query   string   // the first query that names it, which conflict errors name
	returns []string // the Returns of each query that names it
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
		types = append(types, sharedType{name: nq.ResultType, query: nq.Name, returns: nq.Returns})
	}
	return types
}

// getSharedTypes renders the struct of each of types, followed by one const
// block with the Name constant of each field. Types that have a field in
// common also have its constant in common, as both hold the field's name.
func getSharedTypes(types []sharedType) string {
	if len(types) == 0 {
		return ""
	}
	t := ""
	var columns []string // one per field name
	for _, st := range types {
		t += stringStruct(st.name, st.returns)
		for _, name := range st.returns {
			if !slices.ContainsFunc(columns, func(column string) bool { return util.NormalizeString(column) == util.NormalizeString(name) }) {
				columns = append(columns, name)
			}
		}
	}
	return t + nameConsts(columns)
}
