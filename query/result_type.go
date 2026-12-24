package query

import (
	"fmt"
	"go/token"
	"slices"
	"strings"

	"github.com/rah-0/margo/conf"
	"github.com/rah-0/margo/errs"
	"github.com/rah-0/margo/structs"
	"github.com/rah-0/margo/util"
)

// ResultTypeTable returns the one of tables whose Go name, its
// util.NormalizeString, is exactly resultType, or "" when there is none. A
// query with that ResultType returns the Entity of the table; a ResultType
// without a table is a struct that every query naming it shares.
func ResultTypeTable(resultType string, tables []string) string {
	for _, table := range tables {
		if util.NormalizeString(table) == resultType {
			return table
		}
	}
	return ""
}

// CheckResultTypes validates the ResultType of queries in order, given the
// names of all tables. A query without ResultType passes. Errors name the
// query and wrap:
//   - errs.ErrResultTypeName, errs.ErrResultTypeMode, or
//     errs.ErrResultTypeMapAs as CheckNamedQuery does,
//   - errs.ErrResultTypeConflict for a shared type named Entity, or named like
//     a table without being its exact Go name: it differs only in case or in
//     separators, as User_Files and Userfiles do from UserFiles,
//   - errs.ErrResultTypeReturns for a shared type whose Returns are not the
//     same names in the same order as in an earlier query that names it.
//
// Two tables with the Go name of a ResultType, for which no code can be
// generated, fail with errs.ErrTableNameDuplicate in an error that names them.
//
// CheckResultTypeColumns checks a query that returns the Entity of a table,
// and rendering checks shared types against the other generated names.
func CheckResultTypes(queries []structs.NamedQuery, tables []string) error {
	shared := make(map[string]structs.NamedQuery) // ResultType → first query that names it
	for _, nq := range queries {
		if nq.ResultType == "" {
			continue
		}
		if err := checkResultType(nq); err != nil {
			return fmt.Errorf(errs.FmtNamedQuery, nq.Name, err)
		}
		if table := ResultTypeTable(nq.ResultType, tables); table != "" {
			if err := checkOneTable(nq.ResultType, table, tables); err != nil {
				return err
			}
			continue
		}
		if err := checkSharedTypeName(nq.ResultType, tables); err != nil {
			return fmt.Errorf(errs.FmtNamedQuery, nq.Name, err)
		}
		first, ok := shared[nq.ResultType]
		if !ok {
			shared[nq.ResultType] = nq
			continue
		}
		if !slices.Equal(nq.Returns, first.Returns) {
			err := fmt.Errorf(errs.FmtResultTypeReturns, errs.ErrResultTypeReturns, nq.ResultType,
				strings.Join(nq.Returns, " "), strings.Join(first.Returns, " "), first.Name)
			return fmt.Errorf(errs.FmtNamedQuery, nq.Name, err)
		}
	}
	return nil
}

// CheckResultTypeColumns rejects the first of queries whose ResultType is set
// to the Go name of table and whose Returns hold a name that is not exactly one of
// columns, with errs.ErrResultTypeColumn in an error that names the query, the
// Returns name, and the table.
func CheckResultTypeColumns(queries []structs.NamedQuery, table string, columns []structs.TableField) error {
	goName := util.NormalizeString(table)
	for _, nq := range queries {
		// The Go name of a table such as _ is empty, as is a missing ResultType.
		if nq.ResultType == "" || nq.ResultType != goName {
			continue
		}
		for _, name := range nq.Returns {
			if !slices.ContainsFunc(columns, func(tf structs.TableField) bool { return tf.Name == name }) {
				err := fmt.Errorf(errs.FmtResultTypeColumn, errs.ErrResultTypeColumn, name, table)
				return fmt.Errorf(errs.FmtNamedQuery, nq.Name, err)
			}
		}
	}
	return nil
}

// checkOneTable rejects a table of tables other than table that also has the
// Go name goName, with errs.ErrTableNameDuplicate.
func checkOneTable(goName, table string, tables []string) error {
	for _, other := range tables {
		if other != table && util.NormalizeString(other) == goName {
			return fmt.Errorf(errs.FmtBothBecome, errs.ErrTableNameDuplicate, table, other, goName)
		}
	}
	return nil
}

// checkResultType validates the ResultType of nq by itself: it must be an
// exported Go identifier, on a query that returns rows and has no MapAs, which
// already returns the Entity of its table.
func checkResultType(nq structs.NamedQuery) error {
	if nq.ResultType == "" {
		return nil
	}
	if token.IsKeyword(nq.ResultType) {
		return fmt.Errorf(errs.FmtResultTypeKeyword, errs.ErrResultTypeName, nq.ResultType)
	}
	if !util.IsExportedIdentifier(nq.ResultType) {
		return fmt.Errorf(errs.FmtWrapQuoted, errs.ErrResultTypeName, nq.ResultType)
	}
	if mode := util.NormalizeResultMode(nq.Mode); mode == conf.ResultModeExec {
		return fmt.Errorf(errs.FmtResultMode, errs.ErrResultTypeMode, mode)
	}
	if nq.MapAs != "" {
		return fmt.Errorf(errs.FmtWrapQuoted, errs.ErrResultTypeMapAs, nq.MapAs)
	}
	return nil
}

// checkSharedTypeName rejects shared type name when readers would take it for
// a table's Entity, with errs.ErrResultTypeConflict: when it is Entity, or
// when it is the name or Go name of one of tables but for case or separators.
func checkSharedTypeName(name string, tables []string) error {
	if name == conf.EntityType {
		return fmt.Errorf(errs.FmtResultTypeEntity, errs.ErrResultTypeConflict, name)
	}
	normalized := util.NormalizeString(name)
	for _, table := range tables {
		if goName := util.NormalizeString(table); strings.EqualFold(normalized, goName) {
			return fmt.Errorf(errs.FmtResultTypeNearTable, errs.ErrResultTypeConflict, name, table, goName)
		}
	}
	return nil
}
