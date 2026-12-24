package template_test

import (
	"go/ast"
	"go/parser"
	"go/token"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/rah-0/margo/errs"
	"github.com/rah-0/margo/query"
	"github.com/rah-0/margo/structs"
)

const (
	resultTypeAlphaSQL        = "-- Returns: uuid animal\n-- ResultType: Alpha\nSELECT uuid, animal FROM alpha\n"
	resultTypeAlphaPartialSQL = "-- Returns: animal\n-- ResultType: Alpha\n-- ResultMode: one\nSELECT animal FROM alpha WHERE uuid = ?\n"
	resultTypeRankedSQL       = "-- Returns: uuid animal_rank\n-- ResultType: RankedAnimal\nSELECT uuid, 1 AS animal_rank FROM alpha\n"
	resultTypeRankedOneSQL    = "-- Returns: uuid animal_rank\n-- ResultType: RankedAnimal\n-- ResultMode: one\nSELECT uuid, 1 AS animal_rank FROM alpha WHERE uuid = ?\n"
)

// resultTypeConflictCase is a set of tables and queries that generation
// rejects with errs.ErrResultTypeConflict for query blamed, in an error that
// ends with detail.
type resultTypeConflictCase struct {
	name    string
	tables  []string
	queries []structs.NamedQuery
	blamed  string
	detail  string
}

// resultTypeQuery parses a query named name that returns the names returns
// and has ResultType resultType.
func resultTypeQuery(name, resultType, returns string) structs.NamedQuery {
	return query.ExtractNamedQuery("-- Returns: "+returns+"\n-- ResultType: "+resultType+"\nSELECT "+returns+" FROM alpha\n", name)
}

// structFields parses src as a Go file and returns, by name, the field names
// and types of its package-level structs.
func structFields(t *testing.T, src string) map[string][]string {
	t.Helper()
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, "generated.go", src, 0)
	if err != nil {
		t.Fatalf("parse generated code: %v\n%s", err, src)
	}
	fields := make(map[string][]string)
	for _, decl := range file.Decls {
		gen, ok := decl.(*ast.GenDecl)
		if !ok || gen.Tok != token.TYPE {
			continue
		}
		for _, spec := range gen.Specs {
			typ := spec.(*ast.TypeSpec)
			st, ok := typ.Type.(*ast.StructType)
			if !ok {
				continue
			}
			fields[typ.Name.Name] = []string{}
			for _, field := range st.Fields.List {
				start, end := fset.Position(field.Type.Pos()).Offset, fset.Position(field.Type.End()).Offset
				for _, id := range field.Names {
					fields[typ.Name.Name] = append(fields[typ.Name.Name], id.Name+" "+src[start:end])
				}
			}
		}
	}
	return fields
}

// TestResultTypes checks the types of queries that return a table's Entity,
// wholly or in part, and of queries in both modes that share a struct, beside
// a query without ResultType, and compiles the result.
func TestResultTypes(t *testing.T) {
	t.Parallel()
	renderer := setupTemplateTest(t)
	if err := renderer.PathCreateTableDirs([]string{"alpha"}); err != nil {
		t.Fatal(err)
	}
	mapped, err := renderer.CreateGoFileQueries([]string{"alpha"}, []structs.NamedQuery{
		query.ExtractNamedQuery(resultTypeAlphaSQL, "AlphaAll"),
		query.ExtractNamedQuery(resultTypeAlphaPartialSQL, "AlphaAnimal"),
		query.ExtractNamedQuery("-- Returns: name\nSELECT name FROM beta\n", "Plain"),
		query.ExtractNamedQuery(resultTypeRankedSQL, "RankedAsc"),
		query.ExtractNamedQuery(resultTypeRankedSQL, "RankedDesc"),
		query.ExtractNamedQuery(resultTypeRankedOneSQL, "RankedOne"),
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(mapped) != 0 {
		t.Errorf("ResultType moved %d queries to a table package", len(mapped))
	}
	if err := renderer.CreateGoFileEntity("alpha", tableFields, nil); err != nil {
		t.Fatal(err)
	}
	content, err := os.ReadFile(filepath.Join(renderer.OutputPath, "MargoTest", "queries.go"))
	if err != nil {
		t.Fatal(err)
	}
	got := structFields(t, string(content))
	delete(got, "NamedQuery")
	delete(got, "QueryParams")
	want := map[string][]string{
		"RankedAnimal":           {"Uuid string", "AnimalRank string"},
		"QueryAlphaAllResult":    {"Entities []*Alpha.Entity", "Error error", "Result sql.Result"},
		"QueryAlphaAnimalResult": {"Entity *Alpha.Entity", "Error error", "Result sql.Result", "Exists bool"},
		"QueryPlainResult":       {"Entities []*QueryPlainResultInner", "Error error", "Result sql.Result"},
		"QueryPlainResultInner":  {"Name string"},
		"QueryRankedAscResult":   {"Entities []*RankedAnimal", "Error error", "Result sql.Result"},
		"QueryRankedDescResult":  {"Entities []*RankedAnimal", "Error error", "Result sql.Result"},
		"QueryRankedOneResult":   {"Entity *RankedAnimal", "Error error", "Result sql.Result", "Exists bool"},
	}
	if !maps.EqualFunc(got, want, slices.Equal) {
		t.Errorf("generated structs = %q, want %q", got, want)
	}
	if got, want := stringConsts(t, string(content)), map[string]string{"NameUuid": "Uuid", "NameAnimalRank": "AnimalRank"}; !maps.Equal(got, want) {
		t.Errorf("generated constants = %q, want %q", got, want)
	}
	testGeneratedPackages(t, renderer.OutputPath)
}

// TestResultTypesShareNameConsts checks that shared types with fields in
// common declare each Name constant once, also when two column names become
// one field name.
func TestResultTypesShareNameConsts(t *testing.T) {
	t.Parallel()
	renderer := setupTemplateTest(t)
	if err := renderer.PathCreateDBDir(); err != nil {
		t.Fatal(err)
	}
	if _, err := renderer.CreateGoFileQueries(nil, []structs.NamedQuery{
		resultTypeQuery("ListFirst", "First", "uuid last_update"),
		resultTypeQuery("ListSecond", "Second", "LastUpdate uuid name"),
	}); err != nil {
		t.Fatal(err)
	}
	content, err := os.ReadFile(filepath.Join(renderer.OutputPath, "MargoTest", "queries.go"))
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]string{"NameUuid": "Uuid", "NameLastUpdate": "LastUpdate", "NameName": "Name"}
	if got := stringConsts(t, string(content)); !maps.Equal(got, want) {
		t.Errorf("generated constants = %q, want %q", got, want)
	}
	testGeneratedPackages(t, renderer.OutputPath)
}

// TestResultTypeConflicts checks that a shared type whose name, or whose Name
// constant, clashes with another generated name is rejected before any file is
// written, naming the first query that uses the type.
func TestResultTypeConflicts(t *testing.T) {
	t.Parallel()
	list := query.ExtractNamedQuery(conflictListBetaSQL, "List")
	for _, tc := range []resultTypeConflictCase{
		{
			name:    "table",
			tables:  []string{"user_files"},
			queries: []structs.NamedQuery{resultTypeQuery("Find", "User_Files", "uuid")},
			blamed:  "Find", detail: `User_Files resembles table "user_files", whose Go name is UserFiles`,
		},
		{
			name:    "entity",
			queries: []structs.NamedQuery{resultTypeQuery("Find", "Entity", "uuid")},
			blamed:  "Find", detail: "Entity, the type of every table's rows",
		},
		{
			name:    "result type of a query",
			queries: []structs.NamedQuery{resultTypeQuery("Find", "QueryListResult", "uuid"), list},
			blamed:  "Find", detail: `QueryListResult, which named query "List" also generates`,
		},
		{
			name:    "row type of a query",
			queries: []structs.NamedQuery{resultTypeQuery("Find", "QueryListResultInner", "uuid"), list},
			blamed:  "Find", detail: `QueryListResultInner, which named query "List" also generates`,
		},
		{
			name:    "function of its own query",
			queries: []structs.NamedQuery{resultTypeQuery("Find", "QueryFindCtx", "uuid")},
			blamed:  "Find", detail: `QueryFindCtx, which named query "Find" also generates`,
		},
		{
			name:    "fixed type",
			queries: []structs.NamedQuery{resultTypeQuery("Find", "QueryParams", "uuid")},
			blamed:  "Find", detail: "QueryParams" + conflictInQueries,
		},
		{
			name:    "own Name constant",
			queries: []structs.NamedQuery{resultTypeQuery("Find", "NameUuid", "uuid")},
			blamed:  "Find", detail: `NameUuid, which named query "Find" also generates`,
		},
		{
			name: "Name constant of types that share it",
			queries: []structs.NamedQuery{
				resultTypeQuery("First", "First", "uuid"),
				resultTypeQuery("Second", "Second", "uuid"),
				resultTypeQuery("Third", "NameUuid", "animal"),
			},
			blamed: "First", detail: `NameUuid, which named query "Third" also generates`,
		},
		{
			name:    "Name constant and table",
			tables:  []string{"name_uuid"},
			queries: []structs.NamedQuery{resultTypeQuery("Find", "Found", "uuid")},
			blamed:  "Find", detail: `NameUuid, which table "name_uuid" also becomes`,
		},
		{
			name:   "later Name constant of a later type and table",
			tables: []string{"name_animal"},
			queries: []structs.NamedQuery{
				resultTypeQuery("First", "First", "uuid"),
				resultTypeQuery("Second", "Second", "uuid animal"),
				resultTypeQuery("Third", "Second", "uuid animal"),
			},
			blamed: "Second", detail: `NameAnimal, which table "name_animal" also becomes`,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			renderer := setupTemplateTest(t)
			_, err := renderer.CreateGoFileQueries(tc.tables, tc.queries)
			assertErrorDetail(t, "CreateGoFileQueries", err, errs.ErrResultTypeConflict,
				`named query "`+tc.blamed+`": `+errs.ErrResultTypeConflict.Error()+": "+tc.detail)
			if err != nil && !strings.HasSuffix(err.Error(), tc.detail) {
				t.Errorf("CreateGoFileQueries error = %q, want it to end with %q", err, tc.detail)
			}
			assertNotExist(t, renderer.OutputPath)
		})
	}
}

// TestResultTypeRejected checks that rendering rejects what query.Load and
// query.CheckResultTypes reject, for callers that did not run them.
func TestResultTypeRejected(t *testing.T) {
	t.Parallel()
	for want, queries := range map[error][]structs.NamedQuery{
		errs.ErrResultTypeName:    {resultTypeQuery("Find", "type", "uuid")},
		errs.ErrResultTypeReturns: {resultTypeQuery("Find", "Found", "uuid"), resultTypeQuery("List", "Found", "animal")},
		errs.ErrResultTypeMode:    {query.ExtractNamedQuery("-- ResultMode: exec\n-- ResultType: Found\nDELETE FROM alpha\n", "Delete")},
		errs.ErrResultTypeMapAs:   {query.ExtractNamedQuery("-- Returns: uuid\n-- ResultType: Alpha\n-- MapAs: alpha\nSELECT uuid FROM alpha\n", "Find")},
		errs.ErrReturnsName:       {resultTypeQuery("Find", "Found", "1x")},
	} {
		t.Run(want.Error(), func(t *testing.T) {
			t.Parallel()
			renderer := setupTemplateTest(t)
			_, err := renderer.CreateGoFileQueries([]string{"alpha"}, queries)
			assertErrorDetail(t, "CreateGoFileQueries", err, want, `named query "`)
			assertNotExist(t, renderer.OutputPath)
		})
	}
}
