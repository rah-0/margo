package template_test

import (
	"errors"
	"go/ast"
	"go/parser"
	"go/token"
	"maps"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/rah-0/margo/errs"
	"github.com/rah-0/margo/query"
	"github.com/rah-0/margo/structs"
	"github.com/rah-0/margo/util"
)

// returnsColumnsCase is a MapAs query whose Returns name detail is not a
// column of table alpha.
type returnsColumnsCase struct {
	query  string
	detail string
}

func TestCreateGoFileEntity(t *testing.T) {
	t.Parallel()
	renderer := setupTemplateTest(t)
	if err := renderer.PathCreateTableDirs([]string{"alpha"}); err != nil {
		t.Fatal(err)
	}
	if err := renderer.CreateGoFileEntity("alpha", tableFields, nil); err != nil {
		t.Fatal(err)
	}

	entityPath := filepath.Join(renderer.OutputPath, "MargoTest", "Alpha", "entity.go")
	content, err := os.ReadFile(entityPath)
	if err != nil {
		t.Fatalf("read generated entity: %v", err)
	}
	if !strings.Contains(string(content), "package Alpha") {
		t.Fatalf("generated entity has unexpected package:\n%s", content)
	}
	assertContextAwareStatementPreparation(t, content)
	if count := strings.Count(string(content), "getPreparedStmt(ctx, query)"); count != 4 {
		t.Errorf("expected four context-aware statement preparation calls, got %d", count)
	}
	testGeneratedPackages(t, renderer.OutputPath)
}

// TestCreateGoFileEntityColumnNames checks that rendering a table rejects
// column names that do not form distinct Go identifiers before it writes any
// file.
func TestCreateGoFileEntityColumnNames(t *testing.T) {
	t.Parallel()
	for _, tc := range []schemaNamesCase{
		{name: "not an identifier", names: []string{"uuid", "1st"}, want: errs.ErrColumnName, detail: `"1st" becomes "1St"`},
		{name: "no letters", names: []string{"uuid", "-"}, want: errs.ErrColumnName, detail: `"-" becomes ""`},
		{name: "same field", names: []string{"date_value", "uuid", "DateValue"}, want: errs.ErrColumnNameDuplicate, detail: `"date_value" and "DateValue" both become DateValue`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			renderer := setupTemplateTest(t)
			if err := renderer.PathCreateTableDirs([]string{"alpha"}); err != nil {
				t.Fatal(err)
			}
			tfs := make([]structs.TableField, 0, len(tc.names))
			for _, name := range tc.names {
				tfs = append(tfs, structs.TableField{Name: name, DataType: "varchar", ColumnType: "varchar(255)"})
			}
			err := renderer.CreateGoFileEntity("alpha", tfs, nil)
			assertErrorDetail(t, "CreateGoFileEntity", err, tc.want, tc.detail)
			assertNotExist(t, filepath.Join(renderer.OutputPath, "MargoTest", "Alpha", "entity.go"))
			assertNotExist(t, filepath.Join(renderer.OutputPath, "errs"))
		})
	}
}

// TestCreateGoFileEntityColumnNeedNotBeExported compiles an entity with a
// column named in a script without case, which becomes an unexported field.
func TestCreateGoFileEntityColumnNeedNotBeExported(t *testing.T) {
	t.Parallel()
	renderer := setupTemplateTest(t)
	if err := renderer.PathCreateTableDirs([]string{"alpha"}); err != nil {
		t.Fatal(err)
	}
	tfs := []structs.TableField{
		{Name: "uuid", DataType: "uuid", ColumnType: "uuid"},
		{Name: "名前", DataType: "varchar", ColumnType: "varchar(255)"},
	}
	if err := renderer.CreateGoFileEntity("alpha", tfs, nil); err != nil {
		t.Fatal(err)
	}
	testGeneratedPackages(t, renderer.OutputPath)
}

// TestCreateGoFileEntityReturnsColumns checks that rendering a table rejects
// a Returns name of a many or one MapAs query that is not exactly one of its
// columns before it writes any file.
func TestCreateGoFileEntityReturnsColumns(t *testing.T) {
	t.Parallel()
	for _, tc := range []returnsColumnsCase{
		{query: "-- MapAs: alpha\n-- Returns: uuid name\nSELECT uuid, name FROM alpha\n", detail: `"name"`},
		{query: "-- MapAs: alpha\n-- ResultMode: one\n-- Returns: UUID animal\nSELECT uuid, animal FROM alpha WHERE uuid = ?\n", detail: `"UUID"`},
	} {
		t.Run(tc.detail, func(t *testing.T) {
			t.Parallel()
			renderer := setupTemplateTest(t)
			if err := renderer.PathCreateTableDirs([]string{"alpha"}); err != nil {
				t.Fatal(err)
			}
			err := renderer.CreateGoFileEntity("alpha", tableFields, []structs.NamedQuery{query.ExtractNamedQuery(tc.query, "FindAlpha")})
			assertErrorDetail(t, "CreateGoFileEntity", err, errs.ErrReturnsColumn, `named query "FindAlpha": `+errs.ErrReturnsColumn.Error()+": "+tc.detail)
			assertNotExist(t, filepath.Join(renderer.OutputPath, "MargoTest", "Alpha", "entity.go"))
			assertNotExist(t, filepath.Join(renderer.OutputPath, "errs"))
		})
	}
}

// TestCreateGoFileEntityReturnsRequired checks that rendering a table rejects
// a many or one MapAs query without Returns, which would have no fields to
// scan, before it writes any file.
func TestCreateGoFileEntityReturnsRequired(t *testing.T) {
	t.Parallel()
	for _, tc := range []returnsRequiredCase{
		{query: "-- MapAs: alpha\nSELECT uuid FROM alpha\n", mode: "many"},
		{query: "-- MapAs: alpha\n-- ResultMode: one\nSELECT uuid FROM alpha WHERE uuid = ?\n", mode: "one"},
	} {
		t.Run(tc.mode, func(t *testing.T) {
			t.Parallel()
			renderer := setupTemplateTest(t)
			if err := renderer.PathCreateTableDirs([]string{"alpha"}); err != nil {
				t.Fatal(err)
			}
			err := renderer.CreateGoFileEntity("alpha", tableFields, []structs.NamedQuery{query.ExtractNamedQuery(tc.query, "FindAlpha")})
			assertErrorDetail(t, "CreateGoFileEntity", err, errs.ErrReturnsRequired, `named query "FindAlpha": `+errs.ErrReturnsRequired.Error()+`: ResultMode is "`+tc.mode+`"`)
			assertNotExist(t, filepath.Join(renderer.OutputPath, "MargoTest", "Alpha", "entity.go"))
			assertNotExist(t, filepath.Join(renderer.OutputPath, "errs"))
		})
	}
}

func TestGetFileContentEntityDoesNotCreateOutput(t *testing.T) {
	t.Parallel()
	renderer := setupTemplateTest(t)
	content, err := renderer.GetFileContentEntity("alpha", tableFields, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(content, `"example.com/margo-template-test/output/errs"`) {
		t.Fatal("generated entity does not import shared errors from the consumer module")
	}
	if _, err := os.Stat(renderer.OutputPath); !os.IsNotExist(err) {
		t.Fatalf("content rendering created output: %v", err)
	}
}

func TestCreateGoFilesWithoutModuleDoesNotCreateOutput(t *testing.T) {
	t.Parallel()
	renderer := setupTemplateTest(t)
	if err := os.Remove(filepath.Join(filepath.Dir(renderer.OutputPath), "go.mod")); err != nil {
		t.Fatal(err)
	}
	if err := renderer.CreateGoFileEntity("alpha", tableFields, nil); !errors.Is(err, errs.ErrGoModuleNotFound) {
		t.Fatalf("entity generation without module: %v", err)
	}
	if _, err := renderer.CreateGoFileQueries(nil, nil); !errors.Is(err, errs.ErrGoModuleNotFound) {
		t.Fatalf("query generation without module: %v", err)
	}
	if _, err := os.Stat(renderer.OutputPath); !os.IsNotExist(err) {
		t.Fatalf("generation without module created output: %v", err)
	}
}

// TestGeneratedConstsQuoteNames renders a database, table, and column named
// with a backtick, a double quote, and a backslash: the generated code must
// parse, FQTN must hold the MariaDB-quoted table name, a Field constant the raw
// column name, and a Name constant the Go field name.
func TestGeneratedConstsQuoteNames(t *testing.T) {
	t.Parallel()
	const (
		name   = "a`b\"c\\d"
		quoted = "`a``b\"c\\d`"
	)
	renderer := setupTemplateTest(t)
	renderer.DBName = name
	entity, err := renderer.GetFileContentEntity("alpha", tableFields, nil)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]string{"FQTN": quoted + ".`alpha`", "FieldUuid": "uuid", "FieldAnimal": "animal", "NameUuid": "Uuid", "NameAnimal": "Animal"}
	if got := stringConsts(t, entity); !maps.Equal(got, want) {
		t.Errorf("entity constants = %q, want %q", got, want)
	}

	// The package clause and the constant identifiers keep these characters, so
	// the table and column names are checked in the const blocks alone, with the
	// identifiers renamed.
	consts := renderer.GetConsts(name, []structs.TableField{{Name: name}})
	field := util.NormalizeString(name)
	consts = strings.Replace(consts, "Field"+field+" ", "FieldName ", 1)
	consts = strings.Replace(consts, "Name"+field+" ", "NameName ", 1)
	want = map[string]string{"FQTN": quoted + "." + quoted, "FieldName": name, "NameName": field}
	if got := stringConsts(t, "package p\n\n"+consts); !maps.Equal(got, want) {
		t.Errorf("constants = %q, want %q", got, want)
	}
}

// TestGeneratedNameConsts checks that every column gets a Name constant that
// holds the name of its Entity field, beside the Field constant that holds the
// column name. Columns that themselves start with name must not clash.
func TestGeneratedNameConsts(t *testing.T) {
	t.Parallel()
	columns := map[string]string{ // column → Entity field
		"uuid":        "Uuid",
		"name":        "Name",
		"name_uuid":   "NameUuid",
		"named_query": "NamedQuery",
		"last_update": "LastUpdate",
		"odometerKm":  "OdometerKm",
	}
	renderer := setupTemplateTest(t)
	want := map[string]string{"FQTN": "`margo_test`.`alpha`"}
	var tfs []structs.TableField
	for column, field := range columns {
		tfs = append(tfs, structs.TableField{Name: column})
		want["Field"+field] = column
		want["Name"+field] = field
	}
	mapped := query.ExtractNamedQuery(conflictListAlphaSQL, "ListAlpha")
	entity, err := renderer.GetFileContentEntity("alpha", tfs, []structs.NamedQuery{mapped})
	if err != nil {
		t.Fatal(err)
	}
	if got := stringConsts(t, entity); !maps.Equal(got, want) {
		t.Errorf("entity constants = %q, want %q", got, want)
	}
	for _, field := range columns {
		if !strings.Contains(entity, "\n"+field+" string `json:\",omitempty,omitzero\"`\n") {
			t.Errorf("Entity has no field %s that takes its JSON name from Go", field)
		}
	}
}

// stringConsts parses src as a Go file and returns the values of its string
// constants by name.
func stringConsts(t *testing.T, src string) map[string]string {
	t.Helper()
	file, err := parser.ParseFile(token.NewFileSet(), "generated.go", src, 0)
	if err != nil {
		t.Fatalf("parse generated code: %v\n%s", err, src)
	}
	consts := make(map[string]string)
	for _, decl := range file.Decls {
		gen, ok := decl.(*ast.GenDecl)
		if !ok || gen.Tok != token.CONST {
			continue
		}
		for _, spec := range gen.Specs {
			value := spec.(*ast.ValueSpec)
			for i, ident := range value.Names {
				lit, ok := value.Values[i].(*ast.BasicLit)
				if !ok || lit.Kind != token.STRING {
					t.Fatalf("constant %s is not a string literal", ident.Name)
				}
				if consts[ident.Name], err = strconv.Unquote(lit.Value); err != nil {
					t.Fatalf("constant %s: %v", ident.Name, err)
				}
			}
		}
	}
	return consts
}
