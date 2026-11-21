package template

import (
	"fmt"
	"path/filepath"

	"github.com/rah-0/margo/errs"
	"github.com/rah-0/margo/util"
)

// PathCreateTableDirs creates the directory of each table's generated
// package below the database directory. Before creating any, it fails with
// errs.ErrDatabaseName or errs.ErrTableName when the database name or a table
// of tableNames does not form a package name valid in an import path, with
// errs.ErrDatabaseNameConflict when the database name differs only in case
// from errs, the shared package beside it, and with errs.ErrTableNameDuplicate
// when two of tableNames form package names that differ at most in case.
func (r Renderer) PathCreateTableDirs(tableNames []string) error {
	if err := r.checkDBName(); err != nil {
		return err
	}
	if err := checkTableNames(tableNames); err != nil {
		return err
	}
	for _, tableName := range tableNames {
		if err := util.EnsureDir(r.tableDir(tableName)); err != nil {
			return fmt.Errorf(errs.FmtCreateTableDirectory, tableName, err)
		}
	}
	return nil
}

// tableDir returns the directory of the generated package of a table.
func (r Renderer) tableDir(tableName string) string {
	return filepath.Join(r.dbDir(), util.NormalizeString(tableName))
}
