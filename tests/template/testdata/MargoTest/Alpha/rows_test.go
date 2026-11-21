package Alpha

import (
	"context"
	"database/sql"
	"strconv"
	"testing"

	"example.com/margo-template-test/output/rowstest"
)

var (
	_ func([]*Entity) *QueryResult                           = ExecMergeAlpha
	_ func(context.Context, []*Entity) *QueryResult          = ExecMergeAlphaCtx
	_ func(*sql.Tx, []*Entity) *QueryResult                  = ExecMergeAlphaTx
	_ func(context.Context, *sql.Tx, []*Entity) *QueryResult = ExecMergeAlphaCtxTx
)

func TestMergeAlphaRows(t *testing.T) {
	rowstest.Target[*Entity]{
		Row: func(i int) *Entity {
			return &Entity{Uuid: "u" + strconv.Itoa(i), Animal: "a" + strconv.Itoa(i)}
		},
		Args: func(i int) []any {
			return []any{"u" + strconv.Itoa(i), "a" + strconv.Itoa(i)}
		},
		SetDB:            SetDB,
		CachedStatements: cachedStatements,
		Exec: func(rows []*Entity) (sql.Result, error) {
			result := ExecMergeAlpha(rows)
			return result.Result, result.Error
		},
		ExecCtx: func(ctx context.Context, rows []*Entity) (sql.Result, error) {
			result := ExecMergeAlphaCtx(ctx, rows)
			return result.Result, result.Error
		},
		ExecTx: func(tx *sql.Tx, rows []*Entity) (sql.Result, error) {
			result := ExecMergeAlphaTx(tx, rows)
			return result.Result, result.Error
		},
		ExecCtxTx: func(ctx context.Context, tx *sql.Tx, rows []*Entity) (sql.Result, error) {
			result := ExecMergeAlphaCtxTx(ctx, tx, rows)
			return result.Result, result.Error
		},
	}.Run(t)
}

func cachedStatements() int {
	stmtMu.RLock()
	defer stmtMu.RUnlock()
	return len(stmtCache)
}
