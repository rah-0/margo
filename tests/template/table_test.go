package template_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/rah-0/margo/errs"
)

func TestPathCreateTableDirs(t *testing.T) {
	t.Parallel()
	renderer := setupTemplateTest(t)

	if err := renderer.PathCreateTableDirs(tableNames); err != nil {
		t.Fatal(err)
	}
	for _, tableName := range []string{"Alpha", "Beta"} {
		tablePath := filepath.Join(renderer.OutputPath, "MargoTest", tableName)
		if info, err := os.Stat(tablePath); err != nil {
			t.Fatalf("stat table directory %s: %v", tableName, err)
		} else if !info.IsDir() {
			t.Fatalf("expected %s to be a directory", tablePath)
		}
	}
}

// TestTableNames checks that the entry points that take every table reject
// names that do not form package names valid in an import path, or that
// form package names that differ at most in case, before they create any
// output.
func TestTableNames(t *testing.T) {
	t.Parallel()
	for _, tc := range []schemaNamesCase{
		{name: "not an identifier", names: []string{"alpha", "1st"}, want: errs.ErrTableName, detail: `"1st" becomes "1St"`},
		{name: "no letters", names: []string{"alpha", "_"}, want: errs.ErrTableName, detail: `"_" becomes ""`},
		{name: "not ASCII", names: []string{"alpha", "über"}, want: errs.ErrTableName, detail: `"über" becomes "Über"`},
		{name: "reserved aux", names: []string{"alpha", "aux"}, want: errs.ErrTableName, detail: reservedDetail("aux", "Aux")},
		{name: "reserved CON", names: []string{"alpha", "CON"}, want: errs.ErrTableName, detail: reservedDetail("CON", "Con")},
		{name: "reserved prn", names: []string{"alpha", "prn"}, want: errs.ErrTableName, detail: reservedDetail("prn", "Prn")},
		{name: "reserved n_u_l", names: []string{"alpha", "n_u_l"}, want: errs.ErrTableName, detail: reservedDetail("n_u_l", "NUL")},
		{name: "reserved com1", names: []string{"alpha", "com1"}, want: errs.ErrTableName, detail: reservedDetail("com1", "Com1")},
		{name: "reserved COM9", names: []string{"alpha", "COM9"}, want: errs.ErrTableName, detail: reservedDetail("COM9", "Com9")},
		{name: "reserved lpt1", names: []string{"alpha", "lpt1"}, want: errs.ErrTableName, detail: reservedDetail("lpt1", "Lpt1")},
		{name: "reserved Lpt9", names: []string{"alpha", "Lpt9"}, want: errs.ErrTableName, detail: reservedDetail("Lpt9", "Lpt9")},
		{name: "same package", names: []string{"user_role", "UserRole"}, want: errs.ErrTableNameDuplicate, detail: `"user_role" and "UserRole" both become UserRole`},
		{name: "different case", names: []string{"alpha", "beta", "Alpha"}, want: errs.ErrTableNameDuplicate, detail: `"alpha" and "Alpha" both become Alpha`},
		{name: "packages differ only in case", names: []string{"order_items", "alpha", "orderitems"}, want: errs.ErrTableNameDuplicate, detail: `"order_items" and "orderitems" become OrderItems and Orderitems, which differ only in case`},
		{name: "packages differ only in case after separators", names: []string{"a_b", "ab"}, want: errs.ErrTableNameDuplicate, detail: `"a_b" and "ab" become AB and Ab, which differ only in case`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			renderer := setupTemplateTest(t)
			assertErrorDetail(t, "PathCreateTableDirs", renderer.PathCreateTableDirs(tc.names), tc.want, tc.detail)
			_, err := renderer.CreateGoFileQueries(tc.names, nil)
			assertErrorDetail(t, "CreateGoFileQueries", err, tc.want, tc.detail)
			assertNotExist(t, renderer.OutputPath)
		})
	}
}

// TestTableNamesNearReserved checks that table names that come close to the
// device names that Windows reserves, or that differ only in case from the
// shared errs package at another level of the output, are accepted.
func TestTableNamesNearReserved(t *testing.T) {
	t.Parallel()
	renderer := setupTemplateTest(t)
	names := []string{"com0", "com10", "lpt", "auxiliary", "con_fig", "nul1", "errs", "order_items"}
	if err := renderer.PathCreateTableDirs(names); err != nil {
		t.Fatal(err)
	}
	if _, err := renderer.CreateGoFileQueries(names, nil); err != nil {
		t.Fatal(err)
	}
}

// TestCreateGoFileEntityTableName checks that rendering one table rejects a
// name that does not form a package name valid in an import path before it
// writes any file.
func TestCreateGoFileEntityTableName(t *testing.T) {
	t.Parallel()
	for _, tc := range []schemaNamesCase{
		{name: "not an identifier", names: []string{"1st"}, want: errs.ErrTableName, detail: `"1st" becomes "1St"`},
		{name: "reserved", names: []string{"aux"}, want: errs.ErrTableName, detail: reservedDetail("aux", "Aux")},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			renderer := setupTemplateTest(t)
			err := renderer.CreateGoFileEntity(tc.names[0], tableFields, nil)
			assertErrorDetail(t, "CreateGoFileEntity", err, tc.want, tc.detail)
			assertNotExist(t, renderer.OutputPath)
		})
	}
}
