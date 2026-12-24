package template

import (
	"github.com/rah-0/margo/conf"
	"github.com/rah-0/margo/query"
	"github.com/rah-0/margo/structs"
	"github.com/rah-0/margo/util"
)

// wrapperName returns the exported function of a named query: Exec<Name> in
// exec mode and Query<Name> otherwise.
func wrapperName(name, mode string) string {
	if mode == conf.ResultModeExec {
		return execName(name)
	}
	return "Query" + name
}

// execName returns the exported function of an exec named query, which a
// rows query always is.
func execName(name string) string {
	return "Exec" + name
}

// appendRowName returns the function that appends the arguments of one row
// of a rows query.
func appendRowName(name string) string {
	return "append" + name + "Row"
}

// execRowsName returns the core function of a MapAs rows query.
func execRowsName(name string) string {
	return "exec" + name + "Rows"
}

// queryCoreName returns the function that the wrappers of a general named
// query call.
func queryCoreName(name string) string {
	return "query" + name
}

// queryResultName returns the result struct of a general named query.
func queryResultName(name string) string {
	return "Query" + name + "Result"
}

// queryResultInnerName returns the struct of one row that a general named
// query returns.
func queryResultInnerName(name string) string {
	return "Query" + name + "ResultInner"
}

// resultInnerType returns the struct of one row that a general named query
// returns in mode with Returns names returns, or "" when it declares none: in
// exec mode or without Returns.
func resultInnerType(name, mode string, returns []string) string {
	if (mode == conf.ResultModeMany || mode == conf.ResultModeOne) && len(returns) > 0 {
		return queryResultInnerName(name)
	}
	return ""
}

// resultRowType returns the Go type of one row that general query nq returns,
// where tns are all tables: the struct of its own that resultInnerType names,
// or, with a ResultType, the Entity of the table it names or else the shared
// struct of that name. It is "" when nq returns no rows.
func resultRowType(nq structs.NamedQuery, tns []string) string {
	inner := resultInnerType(nq.Name, util.NormalizeResultMode(nq.Mode), nq.Returns)
	switch {
	case inner == "" || nq.ResultType == "":
		return inner
	case query.ResultTypeTable(nq.ResultType, tns) != "":
		return nq.ResultType + "." + conf.EntityType
	}
	return nq.ResultType
}

// queryRowName returns the row struct of a general rows query.
func queryRowName(name string) string {
	return "Query" + name + "Row"
}

// rowsQueryNames returns the functions that getRowsQueryFunctions declares
// for rows query name with core function core.
func rowsQueryNames(name, core string) []string {
	return append([]string{appendRowName(name), core}, variantNames(execName(name))...)
}

// generalQueryNames returns the package-level names that general query nq
// declares in queries.go, as GetDBFunctionsQueries renders them. A ResultType
// is declared once for all of its queries, so sharedTypes lists it instead.
func generalQueryNames(nq structs.NamedQuery) []string {
	if len(nq.Rows) > 0 {
		names := []string{queryRowName(nq.Name), queryResultName(nq.Name)}
		return append(names, rowsQueryNames(nq.Name, queryCoreName(nq.Name))...)
	}
	mode := util.NormalizeResultMode(nq.Mode)
	var names []string
	if inner := resultInnerType(nq.Name, mode, nq.Returns); inner != "" && nq.ResultType == "" {
		names = append(names, inner)
	}
	names = append(names, queryResultName(nq.Name), queryCoreName(nq.Name))
	return append(names, variantNames(wrapperName(nq.Name, mode))...)
}

// mappedQueryNames returns the package-level names that MapAs query nq
// declares in entity.go, as GetNamedQueryFunctions renders them.
func mappedQueryNames(nq structs.NamedQuery) []string {
	if len(nq.Rows) > 0 {
		return rowsQueryNames(nq.Name, execRowsName(nq.Name))
	}
	return variantNames(wrapperName(nq.Name, util.NormalizeResultMode(nq.Mode)))
}

// queryLookup returns the expression that looks a named query up in the
// generated queries map.
func queryLookup(name string) string {
	return `queries["` + name + `"]`
}

// fieldConst returns the generated constant that holds a column's name.
func fieldConst(column string) string {
	return "Field" + util.NormalizeString(column)
}

// nameConst returns the generated constant that holds the name of a column's
// Entity field.
func nameConst(column string) string {
	return "Name" + util.NormalizeString(column)
}

// ptrVar returns the generated *string variable that a column scans into.
func ptrVar(column string) string {
	return "ptr" + util.NormalizeString(column)
}
