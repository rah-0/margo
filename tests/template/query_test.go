package template_test

import (
	"encoding/base64"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/rah-0/margo/errs"
	"github.com/rah-0/margo/query"
	"github.com/rah-0/margo/structs"
)

type queryModesCase struct {
	name    string
	queries []structs.NamedQuery
}

// returnsNamesCase is a general query that CreateGoFileQueries rejects with
// errs.ErrReturnsName in an error that holds detail, or accepts when detail
// is empty.
type returnsNamesCase struct {
	name   string
	query  string
	detail string
}

// returnsRequiredCase is a many or one query in ResultMode mode without
// Returns, which rendering rejects with errs.ErrReturnsRequired.
type returnsRequiredCase struct {
	query string
	mode  string
}

func TestCreateGoFileQueries(t *testing.T) {
	t.Parallel()
	renderer := setupTemplateTest(t)
	if err := renderer.PathCreateDBDir(); err != nil {
		t.Fatal(err)
	}

	tableQueries, err := renderer.CreateGoFileQueries(tableNames, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(tableQueries) != 0 {
		t.Fatalf("expected no table queries, got %d", len(tableQueries))
	}
	content, err := os.ReadFile(filepath.Join(renderer.OutputPath, "MargoTest", "queries.go"))
	if err != nil {
		t.Fatalf("read generated queries file: %v", err)
	}
	assertContextAwareStatementPreparation(t, content)
}

func TestCreateGoFileQueriesPartitionsParsedInput(t *testing.T) {
	t.Parallel()
	renderer := setupTemplateTest(t)
	if err := renderer.PathCreateDBDir(); err != nil {
		t.Fatal(err)
	}
	queries := []structs.NamedQuery{
		{Name: "FindAlpha", Query: "SELECT uuid FROM alpha;", Returns: []string{"uuid"}, Mode: "many", MapAs: "alpha"},
		{Name: "FindCount", Query: "SELECT COUNT(uuid) AS count FROM alpha;", Returns: []string{"count"}, Mode: "one"},
		{Name: "FindBeta", Query: "SELECT uuid FROM beta;", Returns: []string{"uuid"}, Mode: "many", MapAs: "beta"},
	}
	for i := range queries {
		queries[i].QueryEncoded = base64.StdEncoding.EncodeToString([]byte(queries[i].Query))
	}
	before := slices.Clone(queries)
	mapped, err := renderer.CreateGoFileQueries(tableNames, queries)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(mapped, []structs.NamedQuery{queries[0], queries[2]}) || !reflect.DeepEqual(queries, before) {
		t.Fatalf("rendering changed parsed input or mapped-query order: input=%v mapped=%v", queries, mapped)
	}
	content, err := os.ReadFile(filepath.Join(renderer.OutputPath, "MargoTest", "queries.go"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(content), "func QueryFindCount(") || strings.Contains(string(content), "func QueryFindAlpha(") || strings.Contains(string(content), "func QueryFindBeta(") {
		t.Fatal("general output must use only the parsed queries without a table mapping")
	}
}

func TestCreateGoFileQueriesPassesContextToNamedQueries(t *testing.T) {
	t.Parallel()
	renderer := setupTemplateTest(t)
	if err := renderer.PathCreateDBDir(); err != nil {
		t.Fatal(err)
	}
	queries := []structs.NamedQuery{query.ExtractNamedQuery("-- Returns: uuid\n-- ResultMode: one\nSELECT uuid FROM alpha WHERE uuid = ?\n", "FindAlpha")}

	tableQueries, err := renderer.CreateGoFileQueries(tableNames, queries)
	if err != nil {
		t.Fatal(err)
	}
	if len(tableQueries) != 0 {
		t.Fatalf("expected no table queries, got %d", len(tableQueries))
	}
	content, err := os.ReadFile(filepath.Join(renderer.OutputPath, "MargoTest", "queries.go"))
	if err != nil {
		t.Fatalf("read generated queries file: %v", err)
	}
	assertContextAwareStatementPreparation(t, content)
	if !strings.Contains(string(content), "base, err := getPreparedStmt(ctx, q.Query)") {
		t.Error("generated named query does not pass its context to statement preparation")
	}
}

func TestCreateGoFileQueriesMapAsTable(t *testing.T) {
	t.Parallel()
	for _, table := range []string{"gamma", "Alpha"} {
		t.Run(table, func(t *testing.T) {
			t.Parallel()
			renderer := setupTemplateTest(t)
			queries := []structs.NamedQuery{
				query.ExtractNamedQuery("-- Returns: uuid\nSELECT uuid FROM alpha\n", "ListAlpha"),
				query.ExtractNamedQuery("-- Returns: uuid\n-- MapAs: "+table+"\nSELECT uuid FROM alpha\n", "FindMapped"),
			}
			_, err := renderer.CreateGoFileQueries(tableNames, queries)
			if !errors.Is(err, errs.ErrMapAsTable) || !strings.Contains(err.Error(), `named query "FindMapped"`) || !strings.Contains(err.Error(), `"`+table+`"`) {
				t.Fatalf("CreateGoFileQueries error = %v, want ErrMapAsTable naming the query and table", err)
			}
			if _, err := os.Stat(renderer.OutputPath); !os.IsNotExist(err) {
				t.Fatalf("rejected MapAs created output: %v", err)
			}
		})
	}
}

// TestCreateGoFileQueriesReturnsNames checks that the Returns names of a
// general many or one query must form distinct exported Go fields, which is
// reported before any file is written, and that an exec query ignores them.
func TestCreateGoFileQueriesReturnsNames(t *testing.T) {
	t.Parallel()
	for _, tc := range []returnsNamesCase{
		{name: "not an identifier", query: "-- Returns: name 1x\nSELECT name, 1 AS `1x` FROM beta\n", detail: `: "1x"`},
		{name: "not exported", query: "-- Returns: 名前\n-- ResultMode: one\nSELECT name AS `名前` FROM beta\n", detail: `: "名前"`},
		{name: "one field for two names", query: "-- Returns: date_value DateValue\nSELECT a, b FROM beta\n", detail: `: "date_value" and "DateValue" both become DateValue`},
		{name: "repeated name", query: "-- Returns: uuid name name\n-- ResultMode: one\nSELECT uuid, name, name FROM beta\n", detail: `: "name"`},
		{name: "exec ignores Returns", query: "-- Returns: 1x 1x\n-- ResultMode: exec\nDELETE FROM beta\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			renderer := setupTemplateTest(t)
			queries := []structs.NamedQuery{query.ExtractNamedQuery(tc.query, "FindNames")}
			if tc.detail == "" {
				if err := renderer.PathCreateDBDir(); err != nil {
					t.Fatal(err)
				}
				if _, err := renderer.CreateGoFileQueries(nil, queries); err != nil {
					t.Fatal(err)
				}
				return
			}
			_, err := renderer.CreateGoFileQueries(nil, queries)
			assertErrorDetail(t, "CreateGoFileQueries", err, errs.ErrReturnsName, `named query "FindNames": `+errs.ErrReturnsName.Error()+tc.detail)
			assertNotExist(t, renderer.OutputPath)
		})
	}
}

// TestCreateGoFileQueriesReturnsRequired checks that a general many or one
// query without Returns, whose queries.go would not compile, is rejected
// before any file is written.
func TestCreateGoFileQueriesReturnsRequired(t *testing.T) {
	t.Parallel()
	for _, tc := range []returnsRequiredCase{
		{query: "SELECT name FROM beta\n", mode: "many"},
		{query: "-- ResultMode: one\nSELECT name FROM beta WHERE uuid = ?\n", mode: "one"},
	} {
		t.Run(tc.mode, func(t *testing.T) {
			t.Parallel()
			renderer := setupTemplateTest(t)
			queries := []structs.NamedQuery{query.ExtractNamedQuery(tc.query, "FindNames")}
			_, err := renderer.CreateGoFileQueries(nil, queries)
			assertErrorDetail(t, "CreateGoFileQueries", err, errs.ErrReturnsRequired, `named query "FindNames": `+errs.ErrReturnsRequired.Error()+`: ResultMode is "`+tc.mode+`"`)
			assertNotExist(t, renderer.OutputPath)
		})
	}
}

// TestCreateGoFileQueriesModes compiles the general queries file for each
// result mode alone and together, so every import combination is checked.
func TestCreateGoFileQueriesModes(t *testing.T) {
	t.Parallel()
	many := query.ExtractNamedQuery("-- Returns: name\nSELECT name FROM beta\n", "ListBeta")
	one := query.ExtractNamedQuery("-- Returns: name\n-- ResultMode: one\nSELECT name FROM beta WHERE uuid = ?\n", "FindBeta")
	insert := query.ExtractNamedQuery("-- ResultMode: exec\nINSERT INTO beta (uuid, name) VALUES (?, ?)\n", "InsertBeta")
	rows := rowsQuery(t, insertBetaNamesSQL, "InsertBetaNames")
	for _, tc := range []queryModesCase{
		{name: "many", queries: []structs.NamedQuery{many}},
		{name: "one", queries: []structs.NamedQuery{one}},
		{name: "exec", queries: []structs.NamedQuery{insert}},
		{name: "rows", queries: []structs.NamedQuery{rows}},
		{name: "all", queries: []structs.NamedQuery{many, one, insert, rows}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			renderer := setupTemplateTest(t)
			if err := renderer.PathCreateDBDir(); err != nil {
				t.Fatal(err)
			}
			if _, err := renderer.CreateGoFileQueries(nil, tc.queries); err != nil {
				t.Fatal(err)
			}
			for _, file := range []string{filepath.Join("MargoTest", "queries.go"), filepath.Join("errs", "errors.go")} {
				content, err := os.ReadFile(filepath.Join(renderer.OutputPath, file))
				if err != nil {
					t.Fatal(err)
				}
				for _, unexpected := range []string{"ErrMissingReturns", `"fmt"`} {
					if strings.Contains(string(content), unexpected) {
						t.Errorf("%s contains %s", file, unexpected)
					}
				}
			}
			testGeneratedPackages(t, renderer.OutputPath)
		})
	}
}

func TestCreateGoFileQueriesEmptySchema(t *testing.T) {
	t.Parallel()
	renderer := setupTemplateTest(t)
	if err := renderer.PathCreateDBDir(); err != nil {
		t.Fatal(err)
	}
	if _, err := renderer.CreateGoFileQueries(nil, nil); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(renderer.OutputPath, "errs", "errors.go")); err != nil {
		t.Fatalf("empty-schema shared errors file: %v", err)
	}
	testGeneratedPackages(t, renderer.OutputPath)
}
