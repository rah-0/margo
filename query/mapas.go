package query

import (
	"fmt"
	"slices"

	"github.com/rah-0/margo/errs"
	"github.com/rah-0/margo/structs"
)

// CheckMapAsTables rejects the first of queries whose MapAs is set but is not
// exactly one of tables, with errs.ErrMapAsTable in an error that names the
// query and its MapAs. A query without MapAs passes.
func CheckMapAsTables(queries []structs.NamedQuery, tables []string) error {
	for _, nq := range queries {
		if nq.MapAs != "" && !slices.Contains(tables, nq.MapAs) {
			return fmt.Errorf(errs.FmtNamedQueryDetail, nq.Name, errs.ErrMapAsTable, nq.MapAs)
		}
	}
	return nil
}
