package migrate

import (
	"context"
	"database/sql"
	"fmt"

	"github.com/rah-0/margo/errs"
)

func validateSession(ctx context.Context, conn *sql.Conn, expectedDatabase string) (string, error) {
	var database sql.NullString
	var autocommit, inTransaction bool
	if err := conn.QueryRowContext(ctx, "SELECT DATABASE(), @@autocommit, @@in_transaction").Scan(
		&database, &autocommit, &inTransaction,
	); err != nil {
		return "", fmt.Errorf(errs.FmtReadSessionState, err)
	}
	if !database.Valid || database.String == "" {
		return "", fmt.Errorf(errs.FmtWrapCause, errs.ErrInvalidSessionState, errs.ErrDatabaseNotSelected)
	}
	if expectedDatabase != "" && database.String != expectedDatabase {
		return "", fmt.Errorf(errs.FmtSessionDatabase, errs.ErrInvalidSessionState, expectedDatabase, database.String)
	}
	if !autocommit || inTransaction {
		return "", fmt.Errorf(errs.FmtSessionAutocommit, errs.ErrInvalidSessionState, autocommit, inTransaction)
	}
	return database.String, nil
}
