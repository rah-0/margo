//go:build integration

package integration

import (
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

type exampleCase struct {
	name string
	want string // standard output
}

// TestExamples regenerates the code of the examples from their migrations and
// queries, compares it with the committed code, and runs each example twice.
func TestExamples(t *testing.T) {
	server := StartMariaDB(t)
	repository := margoRepositoryDir(t)
	runExample := func(t *testing.T, name string, args ...string) string {
		t.Helper()
		command := exec.CommandContext(t.Context(), "go", append([]string{"run", "./examples/" + name, "-port=" + server.Settings.Port}, args...)...)
		command.Dir = repository
		command.Env = append(os.Environ(), "GOWORK=off")
		var stderr strings.Builder
		command.Stderr = &stderr
		output, err := command.Output()
		if err != nil {
			t.Fatalf("example %s: %v\n%s", name, err, stderr.String())
		}
		return string(output)
	}

	// The import paths must match those of the repository.
	module := t.TempDir()
	writeTestFile(t, filepath.Join(module, "go.mod"), []byte("module github.com/rah-0/margo\n\ngo 1.27\n"))
	generated := filepath.Join("examples", "app", "generated")
	runExample(t, "generate", "-output="+filepath.Join(module, generated))
	got := snapshotMigrationOutput(t, filepath.Join(module, generated))
	want := snapshotMigrationOutput(t, filepath.Join(repository, generated))
	if len(want) == 0 || !maps.Equal(got, want) {
		t.Error("examples/app/generated is out of date; run go run ./examples/generate")
	}

	for _, tc := range []exampleCase{
		{name: "crud", want: "Selected: id=1 email=ada@example.com\nFound: Ada\nDeleted: 1\n"},
		{
			name: "multi-row-writes",
			want: "User: id=1 name=Ada email=\"ada@example.com\"\n" +
				"User: id=2 name=Grace email=\"grace@example.com\"\n" +
				"User: id=3 name=Alan email=\"\"\n" +
				"Linked files: 2\n",
		},
		{
			name: "result-types",
			want: "By name: a.flac b.flac c.flac\n" +
				"Largest: a.flac c.flac b.flac\n" +
				"Largest has size: \"\"\n" +
				"Checked by name: a.flac c.flac\n" +
				"Checked by name, descending: c.flac a.flac\n" +
				"Checked of b.flac: 0\n",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			for range 2 {
				if got := runExample(t, tc.name); got != tc.want {
					t.Fatalf("output = %q, want %q", got, tc.want)
				}
			}
		})
	}
}
