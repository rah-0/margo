package template

import (
	"path/filepath"

	"github.com/rah-0/margo/util"
)

// PathCreateDBDir creates the directory of the generated database package.
// Before creating it, it fails with errs.ErrDatabaseName when the database
// name does not form a package name valid in an import path, and with
// errs.ErrDatabaseNameConflict when that name differs only in case from errs,
// the shared package beside it.
func (r Renderer) PathCreateDBDir() error {
	if err := r.checkDBName(); err != nil {
		return err
	}
	return util.EnsureDir(r.dbDir())
}

// dbDir returns the directory of the generated database package.
func (r Renderer) dbDir() string {
	return filepath.Join(r.OutputPath, util.NormalizeString(r.DBName))
}
