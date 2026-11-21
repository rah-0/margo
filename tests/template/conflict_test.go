package template_test

import (
	"path/filepath"
	"slices"
	"testing"

	"github.com/rah-0/margo/errs"
	"github.com/rah-0/margo/query"
	"github.com/rah-0/margo/structs"
	"github.com/rah-0/margo/template"
)

const (
	conflictListBetaSQL    = "-- Returns: name\nSELECT name FROM beta\n"
	conflictListAlphaSQL   = "-- MapAs: alpha\n-- Returns: uuid\nSELECT uuid FROM alpha\n"
	conflictFindAlphaSQL   = "-- MapAs: alpha\n-- ResultMode: one\n-- Returns: uuid\nSELECT uuid FROM alpha WHERE uuid = ?\n"
	conflictDeleteAlphaSQL = "-- MapAs: alpha\n-- ResultMode: exec\nDELETE FROM alpha WHERE uuid = ?\n"
	conflictDeleteBetaSQL  = "-- ResultMode: exec\nDELETE FROM beta WHERE uuid = ?\n"
	conflictInQueries      = ", which the generated queries.go already declares"
	conflictInEntity       = ", which the generated entity.go already declares"
	conflictWithMethod     = ", which the generated Entity type already declares as a method"
)

// tableConflictCase is a table whose package has the name of a declaration
// of queries.go, which queries.go makes when it renders queries.
type tableConflictCase struct {
	table   string
	name    string
	queries []structs.NamedQuery
}

// queryConflictCase is a set of tables and queries that generation rejects
// with errs.ErrQueryNameConflict for query blamed, in an error that ends
// with detail.
type queryConflictCase struct {
	name    string
	tables  []string
	queries []structs.NamedQuery
	blamed  string
	detail  string
}

// legalNamesCase is a schema and queries whose generated names come close
// to other generated names without clashing.
type legalNamesCase struct {
	name     string
	database string // the DBName; margo_test otherwise
	tables   []string
	columns  map[string][]structs.TableField // by table; tableFields otherwise
	queries  []structs.NamedQuery
}

// conflictColumns returns a varchar column per name.
func conflictColumns(names ...string) []structs.TableField {
	tfs := make([]structs.TableField, 0, len(names))
	for _, name := range names {
		tfs = append(tfs, structs.TableField{Name: name, DataType: "varchar", ColumnType: "varchar(255)"})
	}
	return tfs
}

// assertConflictEntityNotWritten fails t unless neither entity.go of table
// alpha nor the shared errors package exists.
func assertConflictEntityNotWritten(t *testing.T, renderer template.Renderer) {
	t.Helper()
	assertNotExist(t, filepath.Join(renderer.OutputPath, "MargoTest", "Alpha", "entity.go"))
	assertNotExist(t, filepath.Join(renderer.OutputPath, "errs"))
}

// TestCreateGoFileEntityColumnConflicts checks that rendering a table rejects
// a column that becomes an Entity field with the name of an Entity method,
// which Go rejects, before it writes any file.
func TestCreateGoFileEntityColumnConflicts(t *testing.T) {
	t.Parallel()
	for column, field := range map[string]string{
		"get_field_value":   "GetFieldValue",
		"GetFieldsValues":   "GetFieldsValues",
		"d_b_insert":        "DBInsert",
		"d_b_delete_ctx":    "DBDeleteCtx",
		"d_b_update_tx":     "DBUpdateTx",
		"d_b_select_ctx_tx": "DBSelectCtxTx",
		"d_b_exists":        "DBExists",
	} {
		t.Run(column, func(t *testing.T) {
			t.Parallel()
			renderer := setupTemplateTest(t)
			if err := renderer.PathCreateTableDirs([]string{"alpha"}); err != nil {
				t.Fatal(err)
			}
			tfs := append(slices.Clone(tableFields), conflictColumns(column)...)
			err := renderer.CreateGoFileEntity("alpha", tfs, nil)
			assertErrorDetail(t, "CreateGoFileEntity", err, errs.ErrColumnNameConflict,
				errs.ErrColumnNameConflict.Error()+`: "`+column+`" becomes field `+field+conflictWithMethod)
			assertConflictEntityNotWritten(t, renderer)
		})
	}
}

// TestCreateGoFileQueriesTableConflicts checks that a table whose package has
// the name of a declaration of queries.go is rejected before any file is
// written, and that NamedQuery and the QueryParams names count only when
// queries.go declares them, which it does for general queries.
func TestCreateGoFileQueriesTableConflicts(t *testing.T) {
	t.Parallel()
	general := []structs.NamedQuery{query.ExtractNamedQuery(conflictListBetaSQL, "ListBeta")}
	for _, tc := range []tableConflictCase{
		{table: "new_tx", name: "NewTx"},
		{table: "new_ctx_tx", name: "NewCtxTx"},
		{table: "new_tx_opts", name: "NewTxOpts"},
		{table: "new_ctx_tx_opts", name: "NewCtxTxOpts"},
		{table: "set_d_b", name: "SetDB"},
		{table: "get_d_b", name: "GetDB"},
		{table: "named_query", name: "NamedQuery", queries: general},
		{table: "query_params", name: "QueryParams", queries: general},
		{table: "new_query_params", name: "NewQueryParams", queries: general},
	} {
		t.Run(tc.table, func(t *testing.T) {
			t.Parallel()
			renderer := setupTemplateTest(t)
			_, err := renderer.CreateGoFileQueries([]string{"alpha", tc.table}, tc.queries)
			assertErrorDetail(t, "CreateGoFileQueries", err, errs.ErrTableNameConflict,
				errs.ErrTableNameConflict.Error()+`: "`+tc.table+`" becomes `+tc.name+conflictInQueries)
			assertNotExist(t, renderer.OutputPath)
		})
	}
}

// TestCreateGoFileQueriesQueryConflicts checks that general queries whose
// generated names clash with queries.go, a table package, or each other are
// rejected before any file is written, blaming the later input.
func TestCreateGoFileQueriesQueryConflicts(t *testing.T) {
	t.Parallel()
	x := query.ExtractNamedQuery(conflictListBetaSQL, "X")
	xResult := query.ExtractNamedQuery(conflictListBetaSQL, "XResult")
	find := query.ExtractNamedQuery(conflictListBetaSQL, "Find")
	for _, tc := range []queryConflictCase{
		{
			name:    "QueryParams function and type",
			queries: []structs.NamedQuery{query.ExtractNamedQuery(conflictListBetaSQL, "Params")},
			blamed:  "Params", detail: "QueryParams" + conflictInQueries,
		},
		{
			name:    "result type and later wrapper",
			queries: []structs.NamedQuery{x, xResult},
			blamed:  "XResult", detail: `QueryXResult, which named query "X" also generates`,
		},
		{
			name:    "wrapper and later result type",
			queries: []structs.NamedQuery{xResult, x},
			blamed:  "X", detail: `QueryXResult, which named query "XResult" also generates`,
		},
		{
			name:    "variant and later wrapper",
			queries: []structs.NamedQuery{find, query.ExtractNamedQuery(conflictListBetaSQL, "FindCtx")},
			blamed:  "FindCtx", detail: `QueryFindCtx, which named query "Find" also generates`,
		},
		{
			name:    "rows type and later wrapper",
			queries: []structs.NamedQuery{rowsQuery(t, insertBetaNamesSQL, "InsertBetaNames"), query.ExtractNamedQuery(conflictListBetaSQL, "InsertBetaNamesRow")},
			blamed:  "InsertBetaNamesRow", detail: `QueryInsertBetaNamesRow, which named query "InsertBetaNames" also generates`,
		},
		{
			name:    "table package",
			tables:  []string{"alpha", "query_find_result"},
			queries: []structs.NamedQuery{find},
			blamed:  "Find", detail: `QueryFindResult, which table "query_find_result" also becomes`,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			renderer := setupTemplateTest(t)
			_, err := renderer.CreateGoFileQueries(tc.tables, tc.queries)
			assertErrorDetail(t, "CreateGoFileQueries", err, errs.ErrQueryNameConflict,
				`named query "`+tc.blamed+`": `+errs.ErrQueryNameConflict.Error()+": "+tc.detail)
			assertNotExist(t, renderer.OutputPath)
		})
	}
}

// TestCreateGoFileEntityQueryConflicts checks that MapAs queries whose
// generated names clash with entity.go or each other are rejected before any
// file is written, blaming the later query.
func TestCreateGoFileEntityQueryConflicts(t *testing.T) {
	t.Parallel()
	find := query.ExtractNamedQuery(conflictListAlphaSQL, "Find")
	for _, tc := range []queryConflictCase{
		{
			name:    "QueryResult function and type",
			queries: []structs.NamedQuery{query.ExtractNamedQuery(conflictListAlphaSQL, "Result")},
			blamed:  "Result", detail: "QueryResult" + conflictInEntity,
		},
		{
			name:    "QueryParams function and type",
			queries: []structs.NamedQuery{query.ExtractNamedQuery(conflictFindAlphaSQL, "Params")},
			blamed:  "Params", detail: "QueryParams" + conflictInEntity,
		},
		{
			name:    "variant and later wrapper",
			queries: []structs.NamedQuery{find, query.ExtractNamedQuery(conflictListAlphaSQL, "FindTx")},
			blamed:  "FindTx", detail: `QueryFindTx, which named query "Find" also generates`,
		},
		{
			name:    "rows variant and later wrapper",
			queries: []structs.NamedQuery{rowsQuery(t, mergeAlphaSQL, "MergeAlpha"), query.ExtractNamedQuery(conflictDeleteAlphaSQL, "MergeAlphaCtx")},
			blamed:  "MergeAlphaCtx", detail: `ExecMergeAlphaCtx, which named query "MergeAlpha" also generates`,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			renderer := setupTemplateTest(t)
			if err := renderer.PathCreateTableDirs([]string{"alpha"}); err != nil {
				t.Fatal(err)
			}
			err := renderer.CreateGoFileEntity("alpha", tableFields, tc.queries)
			assertErrorDetail(t, "CreateGoFileEntity", err, errs.ErrQueryNameConflict,
				`named query "`+tc.blamed+`": `+errs.ErrQueryNameConflict.Error()+": "+tc.detail)
			assertConflictEntityNotWritten(t, renderer)
		})
	}
}

// TestCreateGoFilesLegalNames generates and compiles names that come close to
// generated declarations without clashing: table packages and Entity fields
// named like package-level declarations, a NamedQuery package without general
// queries, general queries whose names are only reserved in entity.go, and
// database and table packages whose import paths come close to Windows device
// names or to the shared errs package.
func TestCreateGoFilesLegalNames(t *testing.T) {
	t.Parallel()
	for _, tc := range []legalNamesCase{
		{
			name:   "schema",
			tables: []string{"named_query", "entity", "d_b_truncate"},
			columns: map[string][]structs.TableField{
				"named_query": conflictColumns("uuid", "s", "x", "field", "fields", "entity", "d_b_truncate", "query_result", "get_field_values"),
			},
			queries: []structs.NamedQuery{
				query.ExtractNamedQuery("-- MapAs: named_query\n-- Returns: uuid s\nSELECT uuid, s FROM named_query\n", "Fields"),
			},
		},
		{
			name:     "import paths",
			database: "errors",
			tables:   []string{"com0", "auxiliary", "errs", "order_items"},
		},
		{
			name:   "queries",
			tables: []string{"alpha"},
			queries: []structs.NamedQuery{
				query.ExtractNamedQuery(conflictListBetaSQL, "Result"),
				query.ExtractNamedQuery(conflictListBetaSQL, "ResultRow"),
				query.ExtractNamedQuery(conflictDeleteBetaSQL, "Params"),
				query.ExtractNamedQuery(conflictListAlphaSQL, "Results"),
			},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			renderer := setupTemplateTest(t)
			if tc.database != "" {
				renderer.DBName = tc.database
			}
			if err := renderer.PathCreateTableDirs(tc.tables); err != nil {
				t.Fatal(err)
			}
			mapped, err := renderer.CreateGoFileQueries(tc.tables, tc.queries)
			if err != nil {
				t.Fatal(err)
			}
			for _, table := range tc.tables {
				tfs, ok := tc.columns[table]
				if !ok {
					tfs = tableFields
				}
				var nqs []structs.NamedQuery
				for _, nq := range mapped {
					if nq.MapAs == table {
						nqs = append(nqs, nq)
					}
				}
				if err := renderer.CreateGoFileEntity(table, tfs, nqs); err != nil {
					t.Fatal(err)
				}
			}
			testGeneratedPackages(t, renderer.OutputPath)
		})
	}
}
