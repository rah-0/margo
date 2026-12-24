// Package query loads and parses custom SQL queries and their metadata.
package query

import (
	"context"
	"fmt"
	"io/fs"
	"path"
	"strings"

	"github.com/rah-0/margo/errs"
	"github.com/rah-0/margo/structs"
	"github.com/rah-0/margo/util"
)

// Load reads SQL files directly from source's root (".") in filename order.
// It ignores subdirectories and non-SQL files, accepts any case for the .sql
// extension, and returns parsed general and table-mapped queries together.
// Each file name without its extension names its query.
// It rejects SELECT * (errs.ErrSelectStarNotAllowed), a query that fails
// CheckNamedQuery (a name with characters other than letters, digits, and
// underscores, an unknown -- ResultMode, ResultMode many or one without
// -- Returns, or invalid -- ResultType or -- Rows metadata), and two files that yield the same
// query name, such as Foo.sql and Foo.SQL (errs.ErrQueryNameDuplicate). These
// errors name the file and wrap the sentinel for errors.Is.
// Use os.DirFS for a disk directory or fs.Sub for a filesystem subdirectory.
// A nil source returns an error matching fs.ErrInvalid.
// The caller retains ownership and keeps source valid and stable during Load.
// Cancellation is checked between operations; it cannot interrupt a blocking
// filesystem operation. No partial results are returned on error.
func Load(ctx context.Context, source fs.FS) ([]structs.NamedQuery, error) {
	if source == nil {
		return nil, &fs.PathError{Op: "readdir", Path: ".", Err: fs.ErrInvalid}
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	entries, err := fs.ReadDir(source, ".")
	if err != nil {
		return nil, fmt.Errorf(errs.FmtReadQueriesDirectory, ".", err)
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	var queries []structs.NamedQuery
	files := make(map[string]string) // query name -> file name
	for _, entry := range entries {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		filename := entry.Name()
		if entry.IsDir() || !util.IsSQLFile(filename) {
			continue
		}
		data, err := fs.ReadFile(source, filename)
		if err != nil {
			return nil, fmt.Errorf(errs.FmtReadQueryFile, filename, err)
		}
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		content := string(data)
		if err := CheckNoSelectStar([]string{content}); err != nil {
			return nil, fmt.Errorf(errs.FmtValidateQueryFile, filename, err)
		}
		name := strings.TrimSuffix(filename, path.Ext(filename))
		nq := ExtractNamedQuery(content, name)
		if err := CheckNamedQuery(nq); err != nil {
			return nil, fmt.Errorf(errs.FmtValidateQueryFile, filename, err)
		}
		if previous, ok := files[name]; ok {
			err := fmt.Errorf(errs.FmtDuplicateNameFiles, errs.ErrQueryNameDuplicate, name, previous, filename)
			return nil, fmt.Errorf(errs.FmtValidateQueryFile, filename, err)
		}
		files[name] = filename
		queries = append(queries, nq)
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return queries, nil
}
