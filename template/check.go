package template

import (
	"fmt"
	"slices"
	"strings"

	"github.com/rah-0/margo/conf"
	"github.com/rah-0/margo/errs"
	"github.com/rah-0/margo/structs"
	"github.com/rah-0/margo/util"
)

// The functions below reject names that cannot form the generated Go code,
// so that generation fails before it writes the code instead of the code
// failing to compile.

// checkSchemaName returns the NormalizeString of a database, table, or
// column name, or an error wrapping invalid when valid rejects it. It need not
// be exported: package names and struct fields compile either way. Database
// and table names also form import paths, which the go command limits to ASCII.
func checkSchemaName(name string, valid func(string) bool, invalid error) (string, error) {
	normalized := util.NormalizeString(name)
	if !valid(normalized) {
		return "", fmt.Errorf(errs.FmtBecomes, invalid, name, normalized)
	}
	return normalized, nil
}

// checkSchemaNames rejects names with invalid when valid rejects their
// NormalizeString, and with duplicate when two of them have the same
// NormalizeString.
func checkSchemaNames(names []string, valid func(string) bool, invalid, duplicate error) error {
	seen := make(map[string]string, len(names)) // NormalizeString → name
	for _, name := range names {
		normalized, err := checkSchemaName(name, valid, invalid)
		if err != nil {
			return err
		}
		if other, ok := seen[normalized]; ok {
			return fmt.Errorf(errs.FmtBothBecome, duplicate, other, name, normalized)
		}
		seen[normalized] = name
	}
	return nil
}

// windowsReservedNames are the device names that Windows reserves. The go
// command rejects an import path with one of them as an element, ignoring
// case, on every OS (golang.org/x/mod/module.CheckImportPath).
var windowsReservedNames = []string{
	"CON", "PRN", "AUX", "NUL",
	"COM1", "COM2", "COM3", "COM4", "COM5", "COM6", "COM7", "COM8", "COM9",
	"LPT1", "LPT2", "LPT3", "LPT4", "LPT5", "LPT6", "LPT7", "LPT8", "LPT9",
}

// isWindowsReserved reports whether name is a device name that Windows
// reserves, ignoring case.
func isWindowsReserved(name string) bool {
	return slices.ContainsFunc(windowsReservedNames, func(reserved string) bool {
		return strings.EqualFold(reserved, name)
	})
}

// checkPathName returns the NormalizeString of a database or table name,
// which becomes a package name and an element of import paths, or an error
// wrapping invalid when it is not an ASCII Go identifier or is a device name
// that Windows reserves.
func checkPathName(name string, invalid error) (string, error) {
	normalized, err := checkSchemaName(name, util.IsASCIIIdentifier, invalid)
	if err != nil {
		return "", err
	}
	if isWindowsReserved(normalized) {
		return "", fmt.Errorf(errs.FmtBecomesReserved, invalid, name, normalized)
	}
	return normalized, nil
}

// checkDBName rejects with errs.ErrDatabaseName a database name whose
// NormalizeString, the package of queries.go, is not an ASCII Go identifier
// or is a device name that Windows reserves, and with
// errs.ErrDatabaseNameConflict one whose NormalizeString differs only in case
// from errs, the shared package beside it: the go command rejects import
// paths of one build that differ only in case, and a case-insensitive file
// system would put both packages in one directory.
func (r Renderer) checkDBName() error {
	normalized, err := checkPathName(r.DBName, errs.ErrDatabaseName)
	if err != nil {
		return err
	}
	if strings.EqualFold(normalized, errsPackage) {
		return fmt.Errorf(errs.FmtBecomesCaseOfPackage, errs.ErrDatabaseNameConflict, r.DBName, normalized, errsPackage)
	}
	return nil
}

// checkTableNames rejects with errs.ErrTableName a table name that does not
// form an ASCII package name valid in an import path, and with
// errs.ErrTableNameDuplicate two table names whose packages have the same
// name or names that differ only in case: queries.go imports every table
// package, the go command rejects import paths of one build that differ only
// in case, and a case-insensitive file system would put both packages in one
// directory.
func checkTableNames(tableNames []string) error {
	seen := make(map[string]string, len(tableNames)) // lowercase NormalizeString → name
	for _, name := range tableNames {
		normalized, err := checkPathName(name, errs.ErrTableName)
		if err != nil {
			return err
		}
		// normalized is ASCII, whose case ToLower folds.
		folded := strings.ToLower(normalized)
		if other, ok := seen[folded]; ok {
			if otherNormalized := util.NormalizeString(other); otherNormalized != normalized {
				return fmt.Errorf(errs.FmtBecomeCaseOnly, errs.ErrTableNameDuplicate, other, name, otherNormalized, normalized)
			}
			return fmt.Errorf(errs.FmtBothBecome, errs.ErrTableNameDuplicate, other, name, normalized)
		}
		seen[folded] = name
	}
	return nil
}

// checkFieldNames rejects the names of named query queryName with sentinel
// when their NormalizeString is not an exported Go identifier, or when two of
// them have the same NormalizeString. When repeatable, an exact repeat is
// the same field and passes.
func checkFieldNames(queryName string, names []string, sentinel error, repeatable bool) error {
	seen := make(map[string]string, len(names)) // field → name
	for _, name := range names {
		field := util.NormalizeString(name)
		if !util.IsExportedIdentifier(field) {
			return fmt.Errorf(errs.FmtNamedQueryDetail, queryName, sentinel, name)
		}
		if other, ok := seen[field]; ok {
			if other != name {
				return fmt.Errorf(errs.FmtNamedQueryBothBecome, queryName, sentinel, other, name, field)
			}
			if !repeatable {
				return fmt.Errorf(errs.FmtNamedQueryDetail, queryName, sentinel, name)
			}
		}
		seen[field] = name
	}
	return nil
}

// checkColumns rejects the names of named query queryName that are not
// exactly one of columns with sentinel.
func checkColumns(queryName string, names, columns []string, sentinel error) error {
	for _, name := range names {
		if !slices.Contains(columns, name) {
			return fmt.Errorf(errs.FmtNamedQueryDetail, queryName, sentinel, name)
		}
	}
	return nil
}

// checkReturnsRequired rejects with errs.ErrReturnsRequired a many or one
// query without Rows or Returns, as query.CheckNamedQuery does: the code
// generated for it would have no result fields.
func checkReturnsRequired(nq structs.NamedQuery) error {
	mode := util.NormalizeResultMode(nq.Mode)
	if mode != conf.ResultModeExec && len(nq.Rows) == 0 && len(nq.Returns) == 0 {
		return fmt.Errorf(errs.FmtNamedQueryResultMode, nq.Name, errs.ErrReturnsRequired, mode)
	}
	return nil
}

// checkGeneralQuery rejects a general query that checkReturnsRequired
// rejects, and its field names: Rows names that do not form distinct exported
// Go fields, where an exact repeat is the same field, with errs.ErrRowsName,
// and Returns names of a many or one query without Rows that do not with
// errs.ErrReturnsName. An exec query ignores Returns.
func checkGeneralQuery(nq structs.NamedQuery) error {
	if err := checkReturnsRequired(nq); err != nil {
		return err
	}
	if len(nq.Rows) > 0 {
		return checkFieldNames(nq.Name, nq.Rows, errs.ErrRowsName, true)
	}
	if util.NormalizeResultMode(nq.Mode) != conf.ResultModeExec {
		return checkFieldNames(nq.Name, nq.Returns, errs.ErrReturnsName, false)
	}
	return nil
}

// checkMappedQuery rejects a MapAs query that checkReturnsRequired rejects,
// and its field names that are not exact columns of its table: Rows names
// with errs.ErrRowsColumn, and Returns names of a many or one query without
// Rows with errs.ErrReturnsColumn. An exec query ignores Returns.
func checkMappedQuery(nq structs.NamedQuery, columns []string) error {
	if err := checkReturnsRequired(nq); err != nil {
		return err
	}
	if len(nq.Rows) > 0 {
		return checkColumns(nq.Name, nq.Rows, columns, errs.ErrRowsColumn)
	}
	if util.NormalizeResultMode(nq.Mode) != conf.ResultModeExec {
		return checkColumns(nq.Name, nq.Returns, columns, errs.ErrReturnsColumn)
	}
	return nil
}
