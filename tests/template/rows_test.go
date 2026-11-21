package template_test

import (
	"errors"
	"os"
	"strings"
	"testing"

	"github.com/rah-0/margo/errs"
	"github.com/rah-0/margo/query"
	"github.com/rah-0/margo/structs"
)

const (
	insertBetaNamesSQL = "-- ResultMode: exec\n-- Rows: uuid name name\nINSERT INTO beta (uuid, name) VALUES (?, CONCAT(?, '/', ?))\n"
	mergeAlphaSQL      = "-- ResultMode: exec\n-- MapAs: alpha\n-- Rows: uuid animal\n" +
		"INSERT INTO alpha (uuid, animal) VALUES (?, NULLIF(?, ''))\nON DUPLICATE KEY UPDATE animal = VALUES(animal)\n"
	generatedModulePath = "example.com/margo-template-test/output/MargoTest"
)

type rowsNamesCase struct {
	name  string
	query string
	want  error
}

// rowsQuery parses content as query.Load does and requires valid Rows metadata.
func rowsQuery(t *testing.T, content, name string) structs.NamedQuery {
	t.Helper()
	nq := query.ExtractNamedQuery(content, name)
	if err := query.CheckRows(nq); err != nil {
		t.Fatal(err)
	}
	return nq
}

func TestRowsRenderingIsGated(t *testing.T) {
	t.Parallel()
	renderer := setupTemplateTest(t)
	general := []structs.NamedQuery{
		query.ExtractNamedQuery("-- ResultMode: exec\nINSERT INTO beta (uuid, name) VALUES (?, ?)\n", "InsertBeta"),
		query.ExtractNamedQuery("-- Returns: name\n-- ResultMode: one\nSELECT name FROM beta WHERE uuid = ?\n", "FindBeta"),
		query.ExtractNamedQuery("-- Returns: name\nSELECT name FROM beta\n", "ListBeta"),
	}
	queries := renderer.GetFileContentQueries(generatedModulePath, []string{"alpha"}, general)
	mapped := []structs.NamedQuery{
		query.ExtractNamedQuery("-- ResultMode: exec\n-- MapAs: alpha\nINSERT INTO alpha (uuid, animal) VALUES (?, ?)\n", "InsertAlpha"),
	}
	entity, err := renderer.GetFileContentEntity("alpha", tableFields, mapped)
	if err != nil {
		t.Fatal(err)
	}
	for file, content := range map[string]string{"queries.go": queries, "entity.go": entity} {
		for _, unexpected := range []string{"rowsQuery", "execRows", `"fmt"`} {
			if strings.Contains(content, unexpected) {
				t.Errorf("%s without rows queries contains %s", file, unexpected)
			}
		}
	}
	if strings.Contains(queries, `"strings"`) {
		t.Error("queries.go without rows queries imports strings")
	}
}

func TestCreateGoFileQueriesRowsNames(t *testing.T) {
	t.Parallel()
	for _, tc := range []rowsNamesCase{
		{name: "not an identifier", query: "-- ResultMode: exec\n-- Rows: 1x\nINSERT INTO beta (name) VALUES (?)\n", want: errs.ErrRowsName},
		{name: "one field for two names", query: "-- ResultMode: exec\n-- Rows: date_value DateValue\nINSERT INTO beta (a, b) VALUES (?, ?)\n", want: errs.ErrRowsName},
		{name: "repeated name", query: "-- ResultMode: exec\n-- Rows: name name\nINSERT INTO beta (name) VALUES (CONCAT(?, ?))\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			renderer := setupTemplateTest(t)
			if err := renderer.PathCreateDBDir(); err != nil {
				t.Fatal(err)
			}
			_, err := renderer.CreateGoFileQueries(nil, []structs.NamedQuery{rowsQuery(t, tc.query, "InsertNames")})
			if !errors.Is(err, tc.want) || (tc.want != nil && !strings.Contains(err.Error(), `named query "InsertNames"`)) {
				t.Fatalf("CreateGoFileQueries error = %v, want %v naming the query", err, tc.want)
			}
		})
	}
}

func TestCreateGoFileEntityRowsColumns(t *testing.T) {
	t.Parallel()
	renderer := setupTemplateTest(t)
	if err := renderer.PathCreateTableDirs([]string{"alpha"}); err != nil {
		t.Fatal(err)
	}
	for _, names := range []string{"uuid name", "UUID animal"} {
		content := "-- ResultMode: exec\n-- MapAs: alpha\n-- Rows: " + names + "\nINSERT INTO alpha (uuid, animal) VALUES (?, ?)\n"
		err := renderer.CreateGoFileEntity("alpha", tableFields, []structs.NamedQuery{rowsQuery(t, content, "MergeAlpha")})
		if !errors.Is(err, errs.ErrRowsColumn) || !strings.Contains(err.Error(), `table "alpha"`) {
			t.Fatalf("Rows %q: CreateGoFileEntity error = %v, want ErrRowsColumn", names, err)
		}
	}
}

// TestRowsGeneratedRuntime runs testdata's in-package tests against generated
// rows functions and the fakesql driver.
func TestRowsGeneratedRuntime(t *testing.T) {
	t.Parallel()
	renderer := setupTemplateTest(t)
	if err := renderer.PathCreateTableDirs([]string{"alpha"}); err != nil {
		t.Fatal(err)
	}
	mapped, err := renderer.CreateGoFileQueries([]string{"alpha"}, []structs.NamedQuery{
		rowsQuery(t, insertBetaNamesSQL, "InsertBetaNames"),
		rowsQuery(t, mergeAlphaSQL, "MergeAlpha"),
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := renderer.CreateGoFileEntity("alpha", tableFields, mapped); err != nil {
		t.Fatal(err)
	}
	if err := os.CopyFS(renderer.OutputPath, os.DirFS("testdata")); err != nil {
		t.Fatal(err)
	}
	testGeneratedPackages(t, renderer.OutputPath)
}
