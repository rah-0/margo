package template

import (
	"slices"
	"strconv"

	"github.com/rah-0/margo/structs"
	"github.com/rah-0/margo/util"
)

// hasRowsQueries reports whether any query binds a slice of rows (-- Rows).
func hasRowsQueries(nqs []structs.NamedQuery) bool {
	return slices.ContainsFunc(nqs, func(nq structs.NamedQuery) bool { return len(nq.Rows) > 0 })
}

// getRowsQueryFunctions renders append<Name>Row, the core function named core,
// and the Exec<Name>, Ctx, Tx, and CtxTx wrappers of a rows query. rowType is
// the element type of the rows slice, and resultType the returned struct.
func getRowsQueryFunctions(nq structs.NamedQuery, core, rowType, resultType string) string {
	appendRow := appendRowName(nq.Name)
	values := util.JoinMap(nq.Rows, ", ", func(name string) string { return "x." + util.NormalizeString(name) })
	t := "func " + appendRow + "(args []any, x " + rowType + ") []any {\n"
	t += "return append(args, " + values + ")\n"
	t += "}\n\n"

	t += "func " + core + "(ctx context.Context, tx *sql.Tx, rows []" + rowType + ") *" + resultType + " {\n"
	t += "q := rowsQuery{query: " + queryLookup(nq.Name) + ".Query, tupleStart: " + strconv.Itoa(nq.RowStart) +
		", tupleEnd: " + strconv.Itoa(nq.RowEnd) + ", width: " + strconv.Itoa(len(nq.Rows)) + "}\n"
	t += "res, err := execRows(ctx, tx, q, rows, " + appendRow + ")\n"
	t += "return &" + resultType + "{Result: res, Error: err}\n"
	t += "}\n\n"

	t += variantFuncs(execName(nq.Name), []string{"rows []" + rowType}, "*"+resultType, func(ctxTx string) string {
		return "return " + core + "(" + ctxTx + ", rows)"
	})
	return t
}

// getRowsFunctions renders the helpers shared by the rows queries of one
// package, which must also hold db.
func getRowsFunctions() string {
	return `// rowsQuery locates the VALUES tuple that a rows query writes once per row.
type rowsQuery struct {
	query      string // SQL with a single row tuple
	tupleStart int    // offset of the tuple's "("
	tupleEnd   int    // offset just past the tuple's ")"
	width      int    // values each row binds
}

// statement returns the query with its tuple written n times.
func (q rowsQuery) statement(n int) string {
	return q.query[:q.tupleEnd] + strings.Repeat(", "+q.query[q.tupleStart:q.tupleEnd], n-1) + q.query[q.tupleEnd:]
}

// noRowsResult is the result of a rows call without rows.
type noRowsResult struct{}

func (noRowsResult) LastInsertId() (int64, error) { return 0, nil }

func (noRowsResult) RowsAffected() (int64, error) { return 0, nil }

// execRows writes rows in input order with one statement, on tx or, when tx
// is nil, on the pool. The statement bypasses stmtCache: its text depends on
// the number of rows.
func execRows[R any](ctx context.Context, tx *sql.Tx, q rowsQuery, rows []R, appendRow func([]any, R) []any) (sql.Result, error) {
	if len(rows) == 0 {
		return noRowsResult{}, nil
	}
	if db == nil {
		return nil, errs.ErrDatabaseNotInitialized
	}
	if ctx == nil {
		ctx = context.Background()
	}
	args := make([]any, 0, len(rows)*q.width)
	for _, row := range rows {
		args = appendRow(args, row)
	}
	if tx != nil {
		return tx.ExecContext(ctx, q.statement(len(rows)), args...)
	}
	return db.ExecContext(ctx, q.statement(len(rows)), args...)
}

`
}
