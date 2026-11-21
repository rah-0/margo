package template_test

import (
	"os"
	"path/filepath"
	"strconv"
	"testing"

	"github.com/rah-0/margo/errs"
	"github.com/rah-0/margo/util"
)

func TestPathCreateDBDir(t *testing.T) {
	t.Parallel()
	renderer := setupTemplateTest(t)

	if err := renderer.PathCreateDBDir(); err != nil {
		t.Fatal(err)
	}
	databasePath := filepath.Join(renderer.OutputPath, "MargoTest")
	if info, err := os.Stat(databasePath); err != nil {
		t.Fatalf("stat database directory: %v", err)
	} else if !info.IsDir() {
		t.Fatalf("expected %s to be a directory", databasePath)
	}
}

// databaseNameCase is a database name that generation must reject with want,
// in an error that holds detail.
type databaseNameCase struct {
	name   string
	want   error
	detail string
}

// TestDatabaseName checks that each entry point that creates the database
// directory or writes queries.go rejects a database name that does not form
// a package name valid in an import path, or whose package differs only in
// case from the shared errs package beside it, before it creates any output.
func TestDatabaseName(t *testing.T) {
	t.Parallel()
	var cases []databaseNameCase
	for _, name := range []string{"", "1st", "a`b", "my db!", "daten_über"} {
		detail := strconv.Quote(name) + " becomes " + strconv.Quote(util.NormalizeString(name))
		cases = append(cases, databaseNameCase{name: name, want: errs.ErrDatabaseName, detail: detail})
	}
	cases = append(cases,
		databaseNameCase{name: "aux", want: errs.ErrDatabaseName, detail: reservedDetail("aux", "Aux")},
		databaseNameCase{name: "con", want: errs.ErrDatabaseName, detail: reservedDetail("con", "Con")},
		databaseNameCase{name: "LPT1", want: errs.ErrDatabaseName, detail: reservedDetail("LPT1", "Lpt1")},
		databaseNameCase{name: "errs", want: errs.ErrDatabaseNameConflict, detail: `"errs" becomes Errs, which differs only in case from the generated package errs`},
		databaseNameCase{name: "ERRS", want: errs.ErrDatabaseNameConflict, detail: `"ERRS" becomes Errs, which differs only in case from the generated package errs`},
		databaseNameCase{name: "e_r_r_s", want: errs.ErrDatabaseNameConflict, detail: `"e_r_r_s" becomes ERRS, which differs only in case from the generated package errs`},
	)
	for _, tc := range cases {
		t.Run(strconv.Quote(tc.name), func(t *testing.T) {
			t.Parallel()
			renderer := setupTemplateTest(t)
			renderer.DBName = tc.name

			assertErrorDetail(t, "PathCreateDBDir", renderer.PathCreateDBDir(), tc.want, tc.detail)
			assertErrorDetail(t, "PathCreateTableDirs", renderer.PathCreateTableDirs(tableNames), tc.want, tc.detail)
			_, err := renderer.CreateGoFileQueries(tableNames, nil)
			assertErrorDetail(t, "CreateGoFileQueries", err, tc.want, tc.detail)
			assertNotExist(t, renderer.OutputPath)
		})
	}
}

// TestDatabaseNameNearReserved checks that database names that come close to
// the device names that Windows reserves or to the shared errs package are
// accepted.
func TestDatabaseNameNearReserved(t *testing.T) {
	t.Parallel()
	for _, name := range []string{"com0", "auxiliary", "errors", "errs_db", "err"} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			renderer := setupTemplateTest(t)
			renderer.DBName = name
			if err := renderer.PathCreateDBDir(); err != nil {
				t.Fatal(err)
			}
			if _, err := renderer.CreateGoFileQueries(tableNames, nil); err != nil {
				t.Fatal(err)
			}
		})
	}
}
