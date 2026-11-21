package template

import (
	"github.com/rah-0/margo/structs"
	"github.com/rah-0/margo/util"
)

// The functions below render code that both queries.go and each entity.go
// declare, since every generated package keeps its own pool, statement
// cache, and named queries.

// importDecl renders the import declaration: context, database/sql,
// encoding/base64 when hasNamedQueries, std, and sync in the first group, and
// the shared errors package below outputImportPath and local in the second.
func importDecl(outputImportPath string, hasNamedQueries bool, std, local []string) string {
	quoted := func(p string) string { return `"` + p + `"` + "\n" }
	t := "import (\n"
	t += quoted("context")
	t += quoted("database/sql")
	if hasNamedQueries {
		t += quoted("encoding/base64")
	}
	t += util.JoinMap(std, "", quoted)
	t += quoted("sync") + "\n"
	t += errsImport(outputImportPath)
	t += util.JoinMap(local, "", quoted)
	t += ")\n\n"
	return t
}

// sharedVars renders the var specs of db, stmtMu, and stmtCache, and of the
// queries map when nqs is not empty.
func sharedVars(nqs []structs.NamedQuery) string {
	t := "db *sql.DB\n"
	t += "stmtMu sync.RWMutex\n"
	t += "stmtCache = make(map[string]*sql.Stmt)\n"
	if len(nqs) > 0 {
		t += "queries = map[string]*NamedQuery{\n"
		for _, nq := range nqs {
			t += `"` + nq.Name + `": {QueryEncoded: "` + nq.QueryEncoded + `"},` + "\n"
		}
		t += "}\n"
	}
	return t
}

// namedQueryType renders NamedQuery, the element type of the queries map.
func namedQueryType() string {
	t := "type NamedQuery struct {\n"
	t += "Name string\n"
	t += "Query string\n"
	t += "QueryEncoded string\n"
	t += "}\n\n"
	return t
}

// queryParamsType renders QueryParams with a []string field per name in
// lists and a Params field, NewQueryParams, a With method per name in lists,
// and WithParams.
func queryParamsType(lists ...string) string {
	t := "type QueryParams struct {\n"
	for _, list := range lists {
		t += list + " []string\n"
	}
	t += "Params []any\n"
	t += "}\n\n"

	t += "func NewQueryParams() *QueryParams {\n"
	t += "return &QueryParams{}\n"
	t += "}\n\n"

	for _, list := range lists {
		t += "func (qp *QueryParams) With" + list + "(fields ...string) *QueryParams {\n"
		t += "qp." + list + " = fields\n"
		t += "return qp\n"
		t += "}\n\n"
	}

	t += "func (qp *QueryParams) WithParams(params ...any) *QueryParams {\n"
	t += "qp.Params = params\n"
	t += "return qp\n"
	t += "}\n\n"
	return t
}

// decodeQueries renders the loop of SetDB that decodes each named query.
func decodeQueries() string {
	t := "for _, q := range queries {\n"
	t += "b, err := base64.StdEncoding.DecodeString(q.QueryEncoded)\n"
	t += "if err != nil {\n"
	t += "return err\n"
	t += "}\n"
	t += "q.Query = string(b)\n"
	t += "}\n"
	return t
}

// getDBFunc renders GetDB.
func getDBFunc() string {
	t := "// GetDB returns the pool supplied to SetDB, or nil if none is set.\n"
	t += "func GetDB() *sql.DB {\n"
	t += "return db\n"
	t += "}\n\n"
	return t
}

// preparedStmtFunc renders getPreparedStmt, which prepares each query once
// on the pool and caches the statement.
func preparedStmtFunc() string {
	t := "func getPreparedStmt(ctx context.Context, query string) (*sql.Stmt, error) {\n"
	t += "	stmtMu.RLock()\n"
	t += "	if stmt, ok := stmtCache[query]; ok {\n"
	t += "		stmtMu.RUnlock()\n"
	t += "		return stmt, nil\n"
	t += "	}\n"
	t += "	stmtMu.RUnlock()\n\n"
	t += "	stmtMu.Lock()\n"
	t += "	defer stmtMu.Unlock()\n"
	t += "	if stmt, ok := stmtCache[query]; ok {\n"
	t += "		return stmt, nil\n"
	t += "	}\n"
	t += "	if ctx == nil {\n"
	t += "		ctx = context.Background()\n"
	t += "	}\n"
	t += "	stmt, err := db.PrepareContext(ctx, query)\n"
	t += "	if err != nil {\n"
	t += "		return nil, err\n"
	t += "	}\n"
	t += "	stmtCache[query] = stmt\n"
	t += "	return stmt, nil\n"
	t += "}\n\n"
	return t
}

// bindStmtFunc renders bindStmtCtxTx, which binds a cached statement to tx
// when tx is set.
func bindStmtFunc() string {
	t := "func bindStmtCtxTx(base *sql.Stmt, ctx context.Context, tx *sql.Tx) (*sql.Stmt, bool) {\n"
	t += "	if tx == nil {\n"
	t += "		return base, false\n"
	t += "	}\n"
	t += "	if ctx != nil {\n"
	t += "		return tx.StmtContext(ctx, base), true\n"
	t += "	}\n"
	t += "	return tx.Stmt(base), true\n"
	t += "}\n\n"
	return t
}

// ptrDecls renders, one per line after prefix, the *string variable that
// each column scans into: prefix "var " declares each one, and "" lists them
// as the specs of a var block.
func ptrDecls(prefix string, columns []string) string {
	return util.JoinMap(columns, "", func(column string) string { return prefix + ptrVar(column) + " *string\n" })
}

// ptrCopy renders the statement that copies the scanned value of column into
// x, or "" when it is NULL.
func ptrCopy(column string) string {
	ptr, field := ptrVar(column), util.NormalizeString(column)
	return "if " + ptr + " != nil { x." + field + " = *" + ptr + " } else { x." + field + " = \"\" }\n"
}

// ptrCopies renders ptrCopy for each column.
func ptrCopies(columns []string) string {
	return util.JoinMap(columns, "", ptrCopy)
}
