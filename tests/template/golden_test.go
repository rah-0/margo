package template_test

import (
	"flag"
	"io/fs"
	"os"
	"path/filepath"
	"testing"

	"github.com/rah-0/margo/query"
	"github.com/rah-0/margo/structs"
	"github.com/rah-0/margo/template"
)

// updateGolden rewrites the golden file of TestPlainQueriesUnchanged:
// go test ./template -run TestPlainQueriesUnchanged -update
var updateGolden = flag.Bool("update", false, "rewrite golden files")

// goldenTables lists the tables of examples/app/migrations with their columns.
var goldenTables = []goldenTable{
	{name: "files", columns: []string{"id", "name", "size", "added_at"}},
	{name: "playlist_files", columns: []string{"id_playlist", "id_file"}},
	{name: "users", columns: []string{"id", "name", "email"}},
}

type goldenTable struct {
	name    string
	columns []string
}

// renderGolden writes every generated file for goldenTables and the queries in
// directory.
func renderGolden(t *testing.T, renderer template.Renderer, directory string) {
	t.Helper()
	queries, err := query.Load(t.Context(), os.DirFS(directory))
	if err != nil {
		t.Fatal(err)
	}
	var tables []string
	for _, table := range goldenTables {
		tables = append(tables, table.name)
	}
	if err := renderer.PathCreateTableDirs(tables); err != nil {
		t.Fatal(err)
	}
	mapped, err := renderer.CreateGoFileQueries(tables, queries)
	if err != nil {
		t.Fatal(err)
	}
	for _, table := range goldenTables {
		var nqs []structs.NamedQuery
		for _, nq := range mapped {
			if nq.MapAs == table.name {
				nqs = append(nqs, nq)
			}
		}
		if err := renderer.CreateGoFileEntity(table.name, conflictColumns(table.columns...), nqs); err != nil {
			t.Fatal(err)
		}
	}
}

func assertSameFile(t *testing.T, got, want string) {
	t.Helper()
	gotContent, err := os.ReadFile(got)
	if err != nil {
		t.Fatal(err)
	}
	wantContent, err := os.ReadFile(want)
	if err != nil {
		t.Fatal(err)
	}
	if string(gotContent) != string(wantContent) {
		t.Errorf("rendered code differs from %s:\n%s", want, gotContent)
	}
}

// TestPlainQueriesUnchanged renders queries of every mode without
// -- ResultType. The golden file is what MarGO rendered before that tag
// existed.
func TestPlainQueriesUnchanged(t *testing.T) {
	t.Parallel()
	renderer := setupTemplateTest(t)
	renderer.DBName = "app"
	directory := filepath.Join("golden", "plain")
	renderGolden(t, renderer, directory)
	rendered, golden := filepath.Join(renderer.OutputPath, "App", "queries.go"), filepath.Join(directory, "queries.go.golden")
	if *updateGolden {
		content, err := os.ReadFile(rendered)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(golden, content, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	assertSameFile(t, rendered, golden)
	testGeneratedPackages(t, renderer.OutputPath)
}

// TestExamplesGenerated checks that examples/app/generated is what MarGO
// renders for examples/app/queries: queries that return a table's Entity,
// wholly and in part, queries in both modes that share a struct, and MapAs and
// Rows queries. Regenerate it with examples/generate.
func TestExamplesGenerated(t *testing.T) {
	t.Parallel()
	// The import paths must match those of the repository.
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "go.mod"), []byte("module github.com/rah-0/margo\n\ngo 1.27\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	renderer := template.Renderer{DBName: "app", OutputPath: filepath.Join(root, "examples", "app", "generated")}
	example := filepath.Join("..", "..", "examples", "app")
	renderGolden(t, renderer, filepath.Join(example, "queries"))
	generated := filepath.Join(example, "generated")
	count := 0
	err := filepath.WalkDir(generated, func(path string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return err
		}
		relative, err := filepath.Rel(generated, path)
		if err != nil {
			return err
		}
		count++
		assertSameFile(t, filepath.Join(renderer.OutputPath, relative), path)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if want := len(goldenTables) + 2; count != want { // with queries.go and errors.go
		t.Errorf("examples/app/generated holds %d files, want %d", count, want)
	}
}
