package template

import (
	"fmt"
	"path"
	"path/filepath"
	"slices"

	"github.com/rah-0/margo/conf"
	"github.com/rah-0/margo/errs"
	"github.com/rah-0/margo/query"
	"github.com/rah-0/margo/structs"
	"github.com/rah-0/margo/util"
)

// CreateGoFileQueries renders general queries and returns queries mapped to tables.
// Queries must already be loaded and parsed. The input slice is not modified.
// Before any file is written, it fails with errs.ErrDatabaseName or
// errs.ErrTableName when the database name or a table of tns does not form a
// package name valid in an import path, with errs.ErrDatabaseNameConflict
// when the database name differs only in case from errs, the shared package
// beside it, with errs.ErrTableNameDuplicate when two of tns form package
// names that differ at most in case, with errs.ErrMapAsTable when a
// query's MapAs is not exactly one of tns (query.CheckMapAsTables), with the
// sentinels of query.CheckResultTypes when a ResultType is invalid, with
// errs.ErrReturnsRequired when a general many or one query has neither Rows
// nor Returns, with errs.ErrRowsName or errs.ErrReturnsName when the Rows or
// Returns names of a general query do not form distinct exported Go fields,
// with errs.ErrTableNameConflict when the package of a table has the name of
// a declaration of queries.go, and with errs.ErrQueryNameConflict when a name
// that a general query generates is declared twice in queries.go: by
// queries.go itself, by a table package, or by an earlier query. A type that
// queries share by ResultType fails the same way with
// errs.ErrResultTypeConflict. Rendering does not know the columns of
// tables, so check a query that returns a table's Entity with
// query.CheckResultTypeColumns first, or queries.go may not compile.
func (r Renderer) CreateGoFileQueries(tns []string, queries []structs.NamedQuery) ([]structs.NamedQuery, error) {
	if err := r.checkDBName(); err != nil {
		return nil, err
	}
	if err := checkTableNames(tns); err != nil {
		return nil, err
	}
	pathModuleOutput, err := r.outputImportPath()
	if err != nil {
		return nil, err
	}
	pathModuleOutput = path.Join(pathModuleOutput, util.NormalizeString(r.DBName))

	if err := query.CheckMapAsTables(queries, tns); err != nil {
		return nil, err
	}
	if err := query.CheckResultTypes(queries, tns); err != nil {
		return nil, err
	}
	var general, mapped []structs.NamedQuery
	for _, nq := range queries {
		if nq.MapAs == "" {
			general = append(general, nq)
		} else {
			mapped = append(mapped, nq)
		}
	}
	for _, nq := range general {
		if err := checkGeneralQuery(nq); err != nil {
			return nil, err
		}
	}
	content := r.GetFileContentQueries(pathModuleOutput, tns, general)
	if err := checkConflicts(queriesFile, content, queriesSources(tns, general)); err != nil {
		return nil, err
	}
	if err := r.createGoFileErrors(); err != nil {
		return nil, fmt.Errorf(errs.FmtCreateSharedErrorsFile, err)
	}

	p := filepath.Join(r.dbDir(), queriesFile)
	return mapped, util.WriteGoFile(p, content)
}

func (r Renderer) GetFileContentQueries(pathModuleOutput string, tns []string, nqs []structs.NamedQuery) string {
	hasCustomQueries := len(nqs) > 0
	t := "package " + util.NormalizeString(r.DBName) + "\n\n"
	t += GetCommentWarning()
	t += getImportsQueries(pathModuleOutput, tns, nqs)
	t += GetVarsQueries(nqs)
	t += GetStructsQueries(hasCustomQueries)
	t += GetGeneralFunctionsQueries(tns, hasCustomQueries)
	t += GetDBFunctionsQueries(tns, nqs)
	if hasRowsQueries(nqs) {
		t += getRowsFunctions()
	}
	return t
}

func getImportsQueries(pathModuleOutput string, tns []string, nqs []structs.NamedQuery) string {
	hasSingleRowQuery, hasRows := false, false
	for _, nq := range nqs {
		if len(nq.Rows) > 0 {
			hasRows = true
			continue
		}
		if util.NormalizeResultMode(nq.Mode) == conf.ResultModeOne {
			hasSingleRowQuery = true
		}
	}
	var std, tables []string
	if hasSingleRowQuery {
		std = append(std, "errors")
	}
	if hasRows {
		std = append(std, "strings")
	}
	for _, tn := range tns {
		tables = append(tables, path.Join(pathModuleOutput, util.NormalizeString(tn)))
	}
	return importDecl(path.Dir(pathModuleOutput), len(nqs) > 0, std, tables)
}

func GetVarsQueries(nqs []structs.NamedQuery) string {
	return "var (\n" + sharedVars(nqs) + ")\n\n"
}

func GetGeneralFunctionsQueries(tns []string, hasCustomQueries bool) string {
	t := "func SetDB(x *sql.DB) error {\n"
	t += "db = x\n\n"
	if hasCustomQueries {
		t += decodeQueries() + "\n"
	}
	for _, tn := range tns {
		t += "if err := " + util.NormalizeString(tn) + ".SetDB(x); err != nil {\n"
		t += "return err\n"
		t += "}\n"
	}
	t += "\nreturn nil\n"
	t += "}\n\n"

	t += getDBFunc()

	t += "func NewTx() (*sql.Tx, error) {\n"
	t += "if db == nil {\n"
	t += `return nil, errs.ErrDatabaseNotInitialized` + "\n"
	t += "}\n"
	t += "return db.Begin()\n"
	t += "}\n\n"
	t += "func NewCtxTx(ctx context.Context) (*sql.Tx, error) {\n"
	t += "if db == nil {\n"
	t += `return nil, errs.ErrDatabaseNotInitialized` + "\n"
	t += "}\n"
	t += "return db.BeginTx(ctx, nil)\n"
	t += "}\n\n"
	t += "func NewTxOpts(opts *sql.TxOptions) (*sql.Tx, error) {\n"
	t += "if db == nil {\n"
	t += `return nil, errs.ErrDatabaseNotInitialized` + "\n"
	t += "}\n"
	t += "return db.BeginTx(context.Background(), opts)\n"
	t += "}\n\n"
	t += "func NewCtxTxOpts(ctx context.Context, opts *sql.TxOptions) (*sql.Tx, error) {\n"
	t += "if db == nil {\n"
	t += `return nil, errs.ErrDatabaseNotInitialized` + "\n"
	t += "}\n"
	t += "return db.BeginTx(ctx, opts)\n"
	t += "}\n\n"

	t += preparedStmtFunc()
	t += bindStmtFunc()
	return t
}

// GetDBFunctionsQueries renders the result types and functions of general
// queries nqs, where tns are all tables. A type that queries share by
// ResultType is rendered once, with the first of them.
func GetDBFunctionsQueries(tns []string, nqs []structs.NamedQuery) string {
	t := ""
	shared := sharedTypes(tns, nqs)

	genCore := func(nq structs.NamedQuery, mode string, fields []string, hasParams bool, innerType string) string {
		resType := innerType
		if resType == "" {
			resType = queryResultInnerName(nq.Name)
		}
		resultName := queryResultName(nq.Name)

		// signatures - all return *QueryResult now
		s := "func " + queryCoreName(nq.Name) + "(ctx context.Context, tx *sql.Tx, params *QueryParams) (qr *" + resultName + ") {\n"
		s += "qr = &" + resultName + "{}\n"
		s += "q := " + queryLookup(nq.Name) + "\n"
		s += "base, err := getPreparedStmt(ctx, q.Query)\n"
		s += "if err != nil { qr.Error = err; return }\n\n"
		s += "stmt, needClose := bindStmtCtxTx(base, ctx, tx)\n"
		s += "if needClose { defer func(){ if cerr := stmt.Close(); err == nil && cerr != nil { qr.Error = cerr } }() }\n\n"

		// arguments of the statement call with and without ctx
		ctxArgs, args := "ctx", ""
		if hasParams {
			ctxArgs, args = "ctx, params.Params...", "params.Params..."
		}
		scanTargets := util.JoinMap(fields, ", ", func(f string) string { return "&" + ptrVar(f) })
		ptrs, copies := ptrDecls("var ", fields), ptrCopies(fields)
		switch mode {
		case conf.ResultModeExec:
			s += "var res sql.Result\n"
			s += "if ctx != nil { res, err = stmt.ExecContext(" + ctxArgs + ") } else { res, err = stmt.Exec(" + args + ") }\n"
			s += "qr.Result = res\n"
			s += "qr.Error = err\n"
			s += "return\n"
			s += "}\n\n"
			return s

		case conf.ResultModeOne:
			// use QueryRow(…): no rows.Close needed
			s += ptrs
			s += "if ctx != nil { err = stmt.QueryRowContext(" + ctxArgs + ").Scan(" + scanTargets + ") } else { err = stmt.QueryRow(" + args + ").Scan(" + scanTargets + ") }\n"
			s += "if errors.Is(err, sql.ErrNoRows) { return }\n"
			s += "if err != nil { qr.Error = err; return }\n\n"
			s += "x := &" + resType + "{}\n"
			s += copies
			s += "qr.Entity = x\n"
			s += "qr.Exists = true\n"
			s += "return\n"
			s += "}\n\n"
			return s

		default: // many
			// materialize all rows
			s += "var rows *sql.Rows\n"
			s += "if ctx != nil { rows, err = stmt.QueryContext(" + ctxArgs + ") } else { rows, err = stmt.Query(" + args + ") }\n"
			s += "if err != nil { qr.Error = err; return }\n"
			s += "defer func() { if cerr := rows.Close(); cerr != nil && qr.Error == nil { qr.Error = cerr } }()\n\n"
			s += "for rows.Next() {\n"
			s += ptrs
			s += "if err = rows.Scan(" + scanTargets + "); err != nil { qr.Error = err; return }\n"
			s += "x := " + resType + "{}\n"
			s += copies
			s += "qr.Entities = append(qr.Entities, &x)\n"
			s += "}\n"
			s += "if err = rows.Err(); err != nil { qr.Error = err; return }\n"
			s += "return\n"
			s += "}\n\n"
			return s
		}
	}

	genWrappers := func(nq structs.NamedQuery, mode string, hasParams bool) string {
		var extra []string
		paramsArg := "nil"
		if hasParams {
			extra, paramsArg = paramsDecl, "params"
		}
		return variantFuncs(wrapperName(nq.Name, mode), extra, "*"+queryResultName(nq.Name), func(ctxTx string) string {
			return "return " + queryCoreName(nq.Name) + "(" + ctxTx + ", " + paramsArg + ")"
		})
	}

	for _, nq := range nqs {
		if len(nq.Rows) > 0 {
			t += stringStruct(queryRowName(nq.Name), nq.Rows)
			t += getQueryResultStruct(nq.Name, conf.ResultModeExec, "")
			t += getRowsQueryFunctions(nq, queryCoreName(nq.Name), "*"+queryRowName(nq.Name), queryResultName(nq.Name))
			continue
		}
		mode := util.NormalizeResultMode(nq.Mode)
		fields := nq.Returns
		hasParams := util.HasPlaceholder(nq.Query)

		// struct for query modes - generate inner result struct if needed
		innerType := resultRowType(nq, tns)
		declared := nq.ResultType == "" || slices.Contains(shared, sharedType{name: nq.ResultType, query: nq.Name})
		if innerType != "" && declared {
			t += stringStruct(innerType, fields)
		}
		t += getQueryResultStruct(nq.Name, mode, innerType)

		// core + 4 wrappers
		t += genCore(nq, mode, fields, hasParams, innerType)
		t += genWrappers(nq, mode, hasParams)
	}

	return t
}

// stringStruct renders struct typeName with a string field named
// NormalizeString(name) per name, in order, skipping a name whose field is
// already declared, as a repeated Rows name is.
func stringStruct(typeName string, names []string) string {
	t := "type " + typeName + " struct {\n"
	var fields []string
	for _, name := range names {
		field := util.NormalizeString(name)
		if slices.Contains(fields, field) {
			continue
		}
		fields = append(fields, field)
		t += field + " string\n"
	}
	t += "}\n\n"
	return t
}

// getQueryResultStruct renders the result struct of a general named query:
// with innerType set, Entity in mode one or Entities otherwise; then Error
// and Result; and Exists in mode one.
func getQueryResultStruct(name, mode, innerType string) string {
	t := "type " + queryResultName(name) + " struct {\n"
	if innerType != "" {
		if mode == conf.ResultModeOne {
			t += "Entity *" + innerType + "\n"
		} else {
			t += "Entities []*" + innerType + "\n"
		}
	}
	t += "Error error\n"
	t += "Result sql.Result\n"
	if mode == conf.ResultModeOne {
		t += "Exists bool\n"
	}
	t += "}\n\n"
	return t
}

func GetStructsQueries(hasCustomQueries bool) string {
	if !hasCustomQueries {
		return ""
	}
	return namedQueryType() + queryParamsType()
}
