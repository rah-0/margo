package query

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"fmt"

	"github.com/rah-0/margo/conf"
	"github.com/rah-0/margo/errs"
	"github.com/rah-0/margo/structs"
	"github.com/rah-0/margo/util"
)

// The statements that read the result columns of a many or one query without
// reading rows. The parenthesized form keeps duplicate column names, as a join
// can return, and the derived-table form accepts a query that starts with
// WITH. A newline ends a trailing # comment before the closing parenthesis.
const (
	probeParenthesizedStart = "("
	probeParenthesizedEnd   = "\n) LIMIT 0"
	probeDerivedStart       = "SELECT * FROM ("
	probeDerivedEnd         = "\n) AS margo_returns LIMIT 0"
)

// Verify checks queries against the database db is connected to, in order, on
// one connection that it takes from db and closes before returning. db must
// not be nil unless queries is empty, in which case Verify does nothing.
//
// For every query, in every ResultMode, general or MapAs, Verify prepares
// Query on the server without executing it (a -- Rows query in its one-row
// form), reads the server's placeholder count, and closes the statement. A
// query the server cannot prepare fails with errs.ErrQueryPrepare wrapping the
// driver error. A placeholder count other than util.CountPlaceholders(Query),
// which the generated signatures follow, fails with errs.ErrQueryPlaceholders;
// a negative count, meaning the driver does not know it, skips that check.
//
// For a many or one query without Rows, Verify then executes a probe that
// reads no rows to count the result columns:
// util.TrimSQLStatementEnd(Query) as "(query) LIMIT 0", or, when that fails,
// as "SELECT * FROM (query) AS margo_returns LIMIT 0". It runs each form with
// NULL bound to each placeholder the server counted, which a comparison with
// a UUID or INET6 column accepts, and, when that fails and there are
// placeholders, with int64(0), which LIMIT ? needs. Each attempt runs in its
// own READ ONLY transaction that Verify always rolls back. A count other than len(Returns) fails with
// errs.ErrReturnsCount. When every attempt fails, as for
// SELECT ... FOR UPDATE, or the placeholder count is negative, Verify skips
// the column count check for that query, which the server has already
// prepared.
//
// Errors name the query, and Verify returns the first in query order. A
// statement that cannot be closed or a read-only transaction that cannot
// begin or roll back is also an error. Verify checks ctx before taking the
// connection and before each query, and returns ctx.Err() when ctx is done.
func Verify(ctx context.Context, db *sql.DB, queries []structs.NamedQuery) (err error) {
	if len(queries) == 0 {
		return nil
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	conn, err := db.Conn(ctx)
	if err != nil {
		return fmt.Errorf(errs.FmtVerifyAcquireConnection, err)
	}
	defer func() {
		if closeErr := conn.Close(); closeErr != nil {
			err = errors.Join(err, fmt.Errorf(errs.FmtVerifyReleaseConnection, closeErr))
		}
	}()

	for _, nq := range queries {
		if err := ctx.Err(); err != nil {
			return err
		}
		if err := verifyQuery(ctx, conn, nq); err != nil {
			return err
		}
	}
	return nil
}

// verifyQuery prepares nq on conn, checks its placeholder count against
// util.CountPlaceholders, and, for a many or one query without Rows, checks its
// result column count against its Returns.
func verifyQuery(ctx context.Context, conn *sql.Conn, nq structs.NamedQuery) error {
	placeholders, err := prepareQuery(ctx, conn, nq)
	if err != nil {
		return err
	}
	// Generated signatures follow MarGO's own count, so it must match the server's.
	if counted := util.CountPlaceholders(nq.Query); placeholders >= 0 && counted != placeholders {
		return fmt.Errorf(errs.FmtNamedQueryPlaceholders, nq.Name, errs.ErrQueryPlaceholders, counted, placeholders)
	}
	switch util.NormalizeResultMode(nq.Mode) {
	case conf.ResultModeMany, conf.ResultModeOne:
	default:
		return nil
	}
	if len(nq.Rows) > 0 || placeholders < 0 {
		return nil
	}

	query := util.TrimSQLStatementEnd(nq.Query)
	argLists := probeArgs(placeholders)
	for _, probe := range []string{
		probeParenthesizedStart + query + probeParenthesizedEnd,
		probeDerivedStart + query + probeDerivedEnd,
	} {
		for _, args := range argLists {
			columns, ok, err := probeColumns(ctx, conn, nq.Name, probe, args)
			if err != nil {
				return err
			}
			if !ok {
				continue
			}
			if columns != len(nq.Returns) {
				return fmt.Errorf(errs.FmtNamedQueryReturnsCount, nq.Name, errs.ErrReturnsCount, len(nq.Returns), columns)
			}
			return nil
		}
	}
	return nil
}

// probeArgs returns the argument lists to try a probe with placeholders
// placeholders with, in order: all NULL, which a comparison with a column of
// any type accepts, as one with a UUID or INET6 column needs, and, when there
// are placeholders, all int64(0), which LIMIT ? needs.
func probeArgs(placeholders int) [][]any {
	nulls := make([]any, placeholders)
	if placeholders == 0 {
		return [][]any{nulls}
	}
	zeros := make([]any, placeholders)
	for i := range zeros {
		zeros[i] = int64(0)
	}
	return [][]any{nulls, zeros}
}

// prepareQuery prepares nq.Query on conn's driver connection without
// executing it, closes the statement, and returns the server's placeholder
// count.
func prepareQuery(ctx context.Context, conn *sql.Conn, nq structs.NamedQuery) (int, error) {
	placeholders := 0
	var closeErr error
	err := conn.Raw(func(driverConn any) error {
		var stmt driver.Stmt
		var err error
		if preparer, ok := driverConn.(driver.ConnPrepareContext); ok {
			stmt, err = preparer.PrepareContext(ctx, nq.Query)
		} else {
			// database/sql always passes a driver.Conn.
			stmt, err = driverConn.(driver.Conn).Prepare(nq.Query)
		}
		if err != nil {
			return err
		}
		placeholders = stmt.NumInput()
		closeErr = stmt.Close()
		return nil
	})
	if err != nil {
		if ctxErr := ctx.Err(); ctxErr != nil {
			return 0, ctxErr
		}
		return 0, fmt.Errorf(errs.FmtNamedQueryCause, nq.Name, errs.ErrQueryPrepare, err)
	}
	if closeErr != nil {
		return 0, fmt.Errorf(errs.FmtNamedQueryCloseStatement, nq.Name, closeErr)
	}
	return placeholders, nil
}

// probeColumns runs probe with args inside a READ ONLY transaction on conn,
// which it always rolls back, and returns the number of result columns. ok is
// false when the probe statement fails; err reports a transaction that cannot
// begin or roll back, or ctx.Err() once ctx is done.
func probeColumns(ctx context.Context, conn *sql.Conn, name, probe string, args []any) (columns int, ok bool, err error) {
	tx, err := conn.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		if ctxErr := ctx.Err(); ctxErr != nil {
			return 0, false, ctxErr
		}
		return 0, false, fmt.Errorf(errs.FmtNamedQueryBeginReadOnly, name, err)
	}
	defer func() {
		// database/sql rolls the transaction back itself once ctx is done,
		// and Rollback then reports sql.ErrTxDone.
		if rollbackErr := tx.Rollback(); rollbackErr != nil && !errors.Is(rollbackErr, sql.ErrTxDone) {
			err = errors.Join(err, fmt.Errorf(errs.FmtNamedQueryRollbackReadOnly, name, rollbackErr))
		}
	}()

	rows, err := tx.QueryContext(ctx, probe, args...)
	if err != nil {
		return 0, false, ctx.Err()
	}
	names, err := rows.Columns()
	if closeErr := rows.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return 0, false, ctx.Err()
	}
	return len(names), true, nil
}
