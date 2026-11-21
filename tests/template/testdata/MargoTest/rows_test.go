package MargoTest

import (
	"context"
	"database/sql"
	"strconv"
	"testing"

	"example.com/margo-template-test/output/rowstest"
)

var (
	_ func([]*QueryInsertBetaNamesRow) *QueryInsertBetaNamesResult                           = ExecInsertBetaNames
	_ func(context.Context, []*QueryInsertBetaNamesRow) *QueryInsertBetaNamesResult          = ExecInsertBetaNamesCtx
	_ func(*sql.Tx, []*QueryInsertBetaNamesRow) *QueryInsertBetaNamesResult                  = ExecInsertBetaNamesTx
	_ func(context.Context, *sql.Tx, []*QueryInsertBetaNamesRow) *QueryInsertBetaNamesResult = ExecInsertBetaNamesCtxTx
)

func TestInsertBetaNamesRows(t *testing.T) {
	rowstest.Target[*QueryInsertBetaNamesRow]{
		Row: func(i int) *QueryInsertBetaNamesRow {
			return &QueryInsertBetaNamesRow{Uuid: "u" + strconv.Itoa(i), Name: "n" + strconv.Itoa(i)}
		},
		Args: func(i int) []any {
			return []any{"u" + strconv.Itoa(i), "n" + strconv.Itoa(i), "n" + strconv.Itoa(i)}
		},
		SetDB:            SetDB,
		CachedStatements: cachedStatements,
		Exec: func(rows []*QueryInsertBetaNamesRow) (sql.Result, error) {
			result := ExecInsertBetaNames(rows)
			return result.Result, result.Error
		},
		ExecCtx: func(ctx context.Context, rows []*QueryInsertBetaNamesRow) (sql.Result, error) {
			result := ExecInsertBetaNamesCtx(ctx, rows)
			return result.Result, result.Error
		},
		ExecTx: func(tx *sql.Tx, rows []*QueryInsertBetaNamesRow) (sql.Result, error) {
			result := ExecInsertBetaNamesTx(tx, rows)
			return result.Result, result.Error
		},
		ExecCtxTx: func(ctx context.Context, tx *sql.Tx, rows []*QueryInsertBetaNamesRow) (sql.Result, error) {
			result := ExecInsertBetaNamesCtxTx(ctx, tx, rows)
			return result.Result, result.Error
		},
	}.Run(t)
}

func cachedStatements() int {
	stmtMu.RLock()
	defer stmtMu.RUnlock()
	return len(stmtCache)
}
