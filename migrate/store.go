package migrate

import (
	"context"
	"database/sql"
	"fmt"

	"github.com/rah-0/margo/errs"
	"github.com/rah-0/margo/util"
)

// versionTable is TableName quoted as a MariaDB identifier.
var versionTable = util.QuoteIdent(TableName)

func initializeVersion(ctx context.Context, conn *sql.Conn) (uint64, error) {
	if _, err := conn.ExecContext(ctx, "CREATE TABLE IF NOT EXISTS "+versionTable+" ("+
		"`id` TINYINT UNSIGNED NOT NULL PRIMARY KEY CHECK (`id` = 1), "+
		"`version` BIGINT UNSIGNED NOT NULL) ENGINE=InnoDB"); err != nil {
		return 0, fmt.Errorf(errs.FmtCreateVersionTable, err)
	}
	if _, err := conn.ExecContext(ctx, "INSERT INTO "+versionTable+" (`id`, `version`) "+
		"SELECT 1, 0 WHERE NOT EXISTS (SELECT 1 FROM "+versionTable+" WHERE `id` = 1)"); err != nil {
		return 0, fmt.Errorf(errs.FmtInitializeVersion, err)
	}
	var version uint64
	if err := conn.QueryRowContext(ctx, "SELECT `version` FROM "+versionTable+" WHERE `id` = 1").Scan(&version); err != nil {
		return 0, fmt.Errorf(errs.FmtReadVersion, err)
	}
	return version, nil
}

func saveVersion(ctx context.Context, conn *sql.Conn, previous, version uint64) error {
	result, err := conn.ExecContext(ctx, "UPDATE "+versionTable+" SET `version` = ? WHERE `id` = 1 AND `version` = ?", version, previous)
	if err != nil {
		return err
	}
	count, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if count != 1 {
		return fmt.Errorf(errs.FmtVersionUpdateCount, errs.ErrVersionUpdateFailed, count)
	}
	return nil
}
