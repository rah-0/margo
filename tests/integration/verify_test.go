//go:build integration

package integration

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/go-sql-driver/mysql"
	"github.com/rah-0/margo/errs"
	"github.com/rah-0/margo/query"
	"github.com/rah-0/margo/runner"
	"github.com/rah-0/margo/structs"
)

type verifyCase struct {
	name    string
	content string // query file content
	want    error  // sentinel, or nil when the query passes
	code    uint16 // MariaDB error number that an errs.ErrQueryPrepare failure wraps; 0 skips the check
	detail  string // text the error must hold
}

// resultTypeFailureCase is a set of query files that runner.Run rejects with
// want, in an error whose whole text is message.
type resultTypeFailureCase struct {
	name    string
	queries fstest.MapFS
	want    error
	message string
	// rendering tells that the failure comes from rendering the code, not from
	// the checks before it.
	rendering bool
}

// verifyCases run against the test schema, with one row in alpha and in beta,
// the verify_writes table, and the verify_write function, which inserts into
// verify_writes.
var verifyCases = []verifyCase{
	{name: "syntax error", content: "-- Returns: Animal\nSELEC `Animal` FROM `alpha`", want: errs.ErrQueryPrepare, code: 1064},
	{name: "unknown column", content: "-- Returns: Missing\nSELECT `Missing` FROM `alpha`", want: errs.ErrQueryPrepare, code: 1054},
	{name: "unknown table", content: "-- Returns: id\n-- ResultMode: one\nSELECT `id` FROM `verify_missing`", want: errs.ErrQueryPrepare, code: 1146},
	{name: "exec unknown column", content: "-- Params: animal\n-- ResultMode: exec\nUPDATE `alpha` SET `Missing` = ?", want: errs.ErrQueryPrepare, code: 1054},
	{name: "Rows unknown column", content: "-- ResultMode: exec\n-- Rows: uuid missing\nINSERT INTO `beta` (`uuid`, `missing`) VALUES (?, ?)", want: errs.ErrQueryPrepare, code: 1054},
	{name: "two statements", content: "-- ResultMode: exec\nDELETE FROM `alpha`; DELETE FROM `beta`", want: errs.ErrQueryPrepare},

	{name: "Returns too short", content: "-- Returns: Animal\nSELECT `Animal`, `BigNumber` FROM `alpha`", want: errs.ErrReturnsCount, detail: "1 names for 2 result columns"},
	{name: "Returns too long", content: "-- Returns: Animal BigNumber test_field\n-- ResultMode: one\nSELECT `Animal`, `BigNumber` FROM `alpha`", want: errs.ErrReturnsCount, detail: "3 names for 2 result columns"},
	{name: "MapAs Returns too short", content: "-- MapAs: alpha\n-- Returns: Animal\nSELECT `Animal`, `BigNumber` FROM `alpha`", want: errs.ErrReturnsCount, detail: "1 names for 2 result columns"},
	{name: "Returns too short with duplicate column names", content: "-- Returns: alpha_uuid\nSELECT a.`Uuid`, b.`uuid` FROM `alpha` a JOIN `beta` b ON b.`name` = a.`Animal`", want: errs.ErrReturnsCount, detail: "1 names for 2 result columns"},
	{name: "Returns too long with CTE", content: "-- Returns: animal total\nWITH animals AS (SELECT `Animal` FROM `alpha`) SELECT `Animal` AS animal FROM animals", want: errs.ErrReturnsCount, detail: "2 names for 1 result columns"},
	{name: "Returns too long with LIMIT ?", content: "-- Params: limit\n-- Returns: Animal BigNumber\nSELECT `Animal` FROM `alpha` ORDER BY `Animal` LIMIT ?", want: errs.ErrReturnsCount, detail: "2 names for 1 result columns"},
	// MariaDB rejects int64(0) for a UUID column (error 4078), so only the
	// probe with NULL can count the columns.
	{name: "Returns too long with uuid placeholder", content: "-- Params: uuid\n-- Returns: Animal BigNumber\n-- ResultMode: one\nSELECT `Animal` FROM `alpha` WHERE `Uuid` = ?", want: errs.ErrReturnsCount, detail: "2 names for 1 result columns"},
	{name: "Returns too long with trailing semicolon", content: "-- Returns: Animal BigNumber\n-- ResultMode: one\nSELECT `Animal` FROM `alpha`;", want: errs.ErrReturnsCount, detail: "2 names for 1 result columns"},
	// MarGO keeps the executable comment and counts its ?, but MariaDB skips a
	// comment for a later version (99.99.99) and counts none.
	{name: "placeholder in a skipped executable comment", content: "-- Returns: total\n-- ResultMode: one\nSELECT 1 AS total /*!999999 + ? */", want: errs.ErrQueryPlaceholders, detail: "MarGO counts 1, the database 0"},

	{name: "join with duplicate column names", content: "-- Returns: alpha_uuid beta_uuid\nSELECT a.`Uuid`, b.`uuid` FROM `alpha` a JOIN `beta` b ON b.`name` = a.`Animal`"},
	{name: "CTE", content: "-- Returns: animal\nWITH animals AS (SELECT `Animal` FROM `alpha`) SELECT `Animal` AS animal FROM animals"},
	{name: "CTE with placeholder", content: "-- Params: animal\n-- Returns: animal\n-- ResultMode: one\nWITH animals AS (SELECT `Animal` FROM `alpha` WHERE `Animal` = ?) SELECT `Animal` AS animal FROM animals"},
	{name: "LIMIT ?", content: "-- Params: limit\n-- Returns: Animal\nSELECT `Animal` FROM `alpha` ORDER BY `Animal` LIMIT ?"},
	{name: "trailing semicolon", content: "-- Returns: Animal\n-- ResultMode: one\nSELECT `Animal` FROM `alpha`;"},
	{name: "UNION", content: "-- Returns: name\nSELECT `Animal` AS name FROM `alpha` UNION SELECT `name` FROM `beta`"},
	{name: "window function", content: "-- Returns: Animal animal_rank\nSELECT `Animal`, ROW_NUMBER() OVER (ORDER BY `Animal`) AS animal_rank FROM `alpha`"},
	{name: "uuid compared with placeholder", content: "-- Params: uuid\n-- Returns: Animal\n-- ResultMode: one\nSELECT `Animal` FROM `alpha` WHERE `Uuid` = ?"},
	{name: "MapAs", content: "-- MapAs: alpha\n-- Returns: Animal BigNumber\nSELECT `Animal`, `BigNumber` FROM `alpha`"},
	// Neither MarGO nor MariaDB counts a ? in quoted text or a comment.
	{name: "? in quoted text and a comment", content: "-- Returns: mark\n-- ResultMode: one\nSELECT '?' AS mark # ?"},
	// MariaDB runs an executable comment for an earlier version (10.0.0), and
	// both count its ?.
	{name: "placeholder in a run executable comment", content: "-- Params: animal\n-- Returns: Animal\nSELECT `Animal` FROM `alpha` /*!100000 WHERE `Animal` = ? */"},
	// MariaDB rejects both probes in a read-only transaction (error 1792), so
	// the count check is skipped and even a wrong Returns count passes.
	{name: "FOR UPDATE skips the count", content: "-- Params: animal\n-- Returns: Animal BigNumber\n-- ResultMode: one\nSELECT `Animal` FROM `alpha` WHERE `Animal` = ? FOR UPDATE"},
	{name: "exec with placeholders", content: "-- Params: animal uuid\n-- ResultMode: exec\nUPDATE `alpha` SET `Animal` = ? WHERE `Uuid` = ?"},
	{name: "exec without placeholders", content: "-- ResultMode: exec\nINSERT INTO `verify_writes` (`id`) VALUES (NULL)"},
	{name: "Rows", content: "-- ResultMode: exec\n-- Rows: uuid name\nINSERT INTO `beta` (`uuid`, `name`) VALUES (?, ?)"},
	{name: "MapAs Rows", content: "-- MapAs: beta\n-- ResultMode: exec\n-- Rows: uuid name\nINSERT INTO `beta` (`uuid`, `name`) VALUES (?, ?)"},
	{name: "stored function that writes", content: "-- Returns: Animal written\nSELECT `Animal`, verify_write() AS written FROM `alpha`"},
}

func TestVerifyQueries(t *testing.T) {
	server := StartMariaDB(t)
	for _, statement := range []string{
		"CREATE TABLE `verify_writes` (`id` INT AUTO_INCREMENT PRIMARY KEY)",
		"CREATE FUNCTION verify_write() RETURNS INT MODIFIES SQL DATA BEGIN INSERT INTO `verify_writes` (`id`) VALUES (NULL); RETURN LAST_INSERT_ID(); END",
		"INSERT INTO `alpha` (`Uuid`, `Animal`, `BigNumber`) VALUES ('22222222-2222-4222-8222-222222222222', 'cat', 7)",
		"INSERT INTO `beta` (`uuid`, `name`) VALUES ('33333333-3333-4333-8333-333333333333', 'cat')",
	} {
		migrationExec(t, server.DB, statement)
	}
	before := verifyTableCounts(t, server.DB)
	statements := preparedStatementCount(t, server.DB)
	t.Cleanup(func() {
		if after := verifyTableCounts(t, server.DB); !maps.Equal(before, after) {
			t.Errorf("verification changed table rows from %v to %v", before, after)
		}
		if after := preparedStatementCount(t, server.DB); after > statements {
			t.Errorf("verification left prepared statements: %d before, %d after", statements, after)
		}
	})

	for _, tc := range verifyCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Run("Verify", func(t *testing.T) {
				err := query.Verify(t.Context(), server.DB, []structs.NamedQuery{verifyQuery(t, "Checked", tc.content)})
				assertVerifyError(t, err, tc, "Checked")
			})
			t.Run("runner", func(t *testing.T) {
				module := newMigrationOutputModule(t)
				output := filepath.Join(module, "generated")
				snapshot := snapshotMigrationOutput(t, module)
				err := runner.Run(t.Context(), runner.Options{
					DB: server.DB, OutputPath: output,
					Inputs: runner.Inputs{Queries: fstest.MapFS{"Checked.sql": {Data: []byte(tc.content)}}},
				})
				assertVerifyError(t, err, tc, "Checked")
				if tc.want != nil {
					if after := snapshotMigrationOutput(t, module); !maps.Equal(snapshot, after) {
						t.Error("failed verification wrote output")
					}
					return
				}
				if _, err := os.Stat(filepath.Join(output, "MargoTest", "queries.go")); err != nil {
					t.Errorf("verified query generated no output: %v", err)
				}
			})
		})
	}

	t.Run("failure keeps existing output", func(t *testing.T) {
		module := newMigrationOutputModule(t)
		if err := runner.Run(t.Context(), runner.Options{DB: server.DB, OutputPath: module}); err != nil {
			t.Fatal(err)
		}
		snapshot := snapshotMigrationOutput(t, module)
		for _, content := range []string{verifyCases[0].content, verifyCases[1].content, "-- Returns: Animal\nSELECT `Animal`, `BigNumber` FROM `alpha`"} {
			err := runner.Run(t.Context(), runner.Options{
				DB: server.DB, OutputPath: module,
				Inputs: runner.Inputs{Queries: fstest.MapFS{"Checked.sql": {Data: []byte(content)}}},
			})
			if !errors.Is(err, errs.ErrQueryPrepare) && !errors.Is(err, errs.ErrReturnsCount) {
				t.Fatalf("Run() = %v, want a verification failure", err)
			}
			if after := snapshotMigrationOutput(t, module); !maps.Equal(snapshot, after) {
				t.Fatal("failed verification changed existing output")
			}
		}
	})

	// A missing MapAs table fails before query.Verify, which reports a query
	// that reads the missing table as errs.ErrQueryPrepare.
	t.Run("missing MapAs table", func(t *testing.T) {
		for _, tc := range []verifyCase{
			{name: "SQL reads it", content: "-- MapAs: verify_missing\n-- Returns: id\n-- ResultMode: one\nSELECT `id` FROM `verify_missing`", want: errs.ErrMapAsTable, detail: `"verify_missing"`},
			{name: "case differs", content: "-- MapAs: Alpha\n-- Returns: Animal\nSELECT `Animal` FROM `alpha`", want: errs.ErrMapAsTable, detail: `"Alpha"`},
		} {
			t.Run(tc.name, func(t *testing.T) {
				module := newMigrationOutputModule(t)
				snapshot := snapshotMigrationOutput(t, module)
				err := runner.Run(t.Context(), runner.Options{
					DB: server.DB, OutputPath: filepath.Join(module, "generated"),
					Inputs: runner.Inputs{Queries: fstest.MapFS{"Checked.sql": {Data: []byte(tc.content)}}},
				})
				assertVerifyError(t, err, tc, "Checked")
				if after := snapshotMigrationOutput(t, module); !maps.Equal(snapshot, after) {
					t.Error("rejected MapAs wrote output")
				}
			})
		}
	})

	// Each ResultType failure stops generation before it writes queries.go,
	// with the messages that examples/result-types/README.md documents.
	t.Run("invalid ResultType", func(t *testing.T) {
		const counted = "-- Returns: Animal total\n-- ResultType: AnimalCount\nSELECT `Animal`, COUNT(*) AS total FROM `alpha` GROUP BY `Animal`"
		for _, tc := range []resultTypeFailureCase{
			{
				name:    "computed column with a table",
				queries: fstest.MapFS{"Totals.sql": {Data: []byte("-- Returns: Animal total\n-- ResultType: Alpha\nSELECT `Animal`, COUNT(*) AS total FROM `alpha` GROUP BY `Animal`")}},
				want:    errs.ErrResultTypeColumn,
				message: `verify queries: named query "Totals": query: -- Returns name is not a column of the -- ResultType table: "total" is not in table "alpha"`,
			},
			{
				name: "different Returns",
				queries: fstest.MapFS{
					"Counts.sql": {Data: []byte(counted)},
					"Totals.sql": {Data: []byte("-- Returns: total\n-- ResultType: AnimalCount\nSELECT COUNT(*) AS total FROM `alpha`")},
				},
				want:    errs.ErrResultTypeReturns,
				message: `verify queries: named query "Totals": query: queries that share a -- ResultType must have the same -- Returns: AnimalCount has "total" here and "Animal total" in named query "Counts"`,
			},
			{
				name:    "table",
				queries: fstest.MapFS{"Totals.sql": {Data: []byte(strings.Replace(counted, "AnimalCount", "All_types", 1))}},
				want:    errs.ErrResultTypeConflict,
				message: `verify queries: named query "Totals": query: -- ResultType conflicts with a name in the generated code: All_types resembles table "all_types", whose Go name is AllTypes`,
			},
			{
				name:    "entity",
				queries: fstest.MapFS{"Totals.sql": {Data: []byte(strings.Replace(counted, "AnimalCount", "Entity", 1))}},
				want:    errs.ErrResultTypeConflict,
				message: `verify queries: named query "Totals": query: -- ResultType conflicts with a name in the generated code: Entity, the type of every table's rows`,
			},
			{
				name:      "query type",
				queries:   fstest.MapFS{"Totals.sql": {Data: []byte(strings.Replace(counted, "AnimalCount", "QueryTotalsResult", 1))}},
				want:      errs.ErrResultTypeConflict,
				message:   `create queries file: named query "Totals": query: -- ResultType conflicts with a name in the generated code: QueryTotalsResult, which named query "Totals" also generates`,
				rendering: true,
			},
			{
				name:    "keyword",
				queries: fstest.MapFS{"Totals.sql": {Data: []byte(strings.Replace(counted, "AnimalCount", "type", 1))}},
				want:    errs.ErrResultTypeName,
				message: `load queries: validate query file "Totals.sql": query: -- ResultType must be an exported Go identifier: "type" is a Go keyword`,
			},
		} {
			t.Run(tc.name, func(t *testing.T) {
				output := filepath.Join(newMigrationOutputModule(t), "generated")
				err := runner.Run(t.Context(), runner.Options{DB: server.DB, OutputPath: output, Inputs: runner.Inputs{Queries: tc.queries}})
				if !errors.Is(err, tc.want) || err.Error() != tc.message {
					t.Fatalf("Run() = %v, want %v with text %q", err, tc.want, tc.message)
				}
				// Rendering finds a clash with generated code, after the output
				// directories exist but before any file does.
				unwritten := output
				if tc.rendering {
					unwritten = filepath.Join(output, "MargoTest", "queries.go")
				}
				if _, err := os.Stat(unwritten); !errors.Is(err, os.ErrNotExist) {
					t.Errorf("rejected ResultType wrote %s: %v", unwritten, err)
				}
			})
		}
	})

	t.Run("fixture queries", func(t *testing.T) {
		queries, err := query.Load(t.Context(), os.DirFS(filepath.Join(margoRepositoryDir(t), "tests", "integration", "testdata", "queries")))
		if err != nil {
			t.Fatal(err)
		}
		if err := query.Verify(t.Context(), server.DB, queries); err != nil {
			t.Fatalf("fixture queries fail verification: %v", err)
		}
	})

	t.Run("first failure wins", func(t *testing.T) {
		queries := []structs.NamedQuery{
			verifyQuery(t, "Passes", "-- Returns: Animal\nSELECT `Animal` FROM `alpha`"),
			verifyQuery(t, "Unprepared", "-- Returns: Missing\nSELECT `Missing` FROM `alpha`"),
			verifyQuery(t, "Miscounted", "-- Returns: Animal\nSELECT `Animal`, `BigNumber` FROM `alpha`"),
		}
		err := query.Verify(t.Context(), server.DB, queries)
		if !errors.Is(err, errs.ErrQueryPrepare) || !strings.Contains(err.Error(), `named query "Unprepared"`) {
			t.Fatalf("Verify() = %v, want the prepare failure of Unprepared", err)
		}
		err = query.Verify(t.Context(), server.DB, []structs.NamedQuery{queries[0], queries[2], queries[1]})
		if !errors.Is(err, errs.ErrReturnsCount) || !strings.Contains(err.Error(), `named query "Miscounted"`) {
			t.Fatalf("Verify() = %v, want the count failure of Miscounted", err)
		}
	})

	t.Run("one connection", func(t *testing.T) {
		pool := migrationPool(t, server.DSN, false, true)
		pool.SetMaxOpenConns(1)
		var queries []structs.NamedQuery
		for i, tc := range verifyCases {
			if tc.want == nil {
				queries = append(queries, verifyQuery(t, fmt.Sprintf("Q%d", i), tc.content))
			}
		}
		// A second connection would wait for the first until the deadline.
		ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
		defer cancel()
		if err := query.Verify(ctx, pool, queries); err != nil {
			t.Fatalf("Verify() = %v", err)
		}
		var inTransaction int
		if err := pool.QueryRowContext(ctx, "SELECT @@in_transaction").Scan(&inTransaction); err != nil {
			t.Fatal(err)
		}
		if inTransaction != 0 {
			t.Error("Verify left a transaction open on the pooled connection")
		}
	})

	t.Run("multi-statement connection", func(t *testing.T) {
		pool := migrationPool(t, server.DSN, true, true)
		for _, tc := range verifyCases {
			err := query.Verify(t.Context(), pool, []structs.NamedQuery{verifyQuery(t, "Checked", tc.content)})
			if !errors.Is(err, tc.want) {
				t.Errorf("%s: Verify() = %v, want %v", tc.name, err, tc.want)
			}
		}
	})

	t.Run("canceled", func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		cancel()
		err := query.Verify(ctx, server.DB, []structs.NamedQuery{verifyQuery(t, "Checked", verifyCases[0].content)})
		if !errors.Is(err, context.Canceled) || errors.Is(err, errs.ErrQueryPrepare) {
			t.Fatalf("Verify() = %v, want context.Canceled", err)
		}
	})
}

// verifyQuery parses content as query.Load does.
func verifyQuery(t *testing.T, name, content string) structs.NamedQuery {
	t.Helper()
	nq := query.ExtractNamedQuery(content, name)
	if err := query.CheckNamedQuery(nq); err != nil {
		t.Fatalf("invalid test query %s: %v", name, err)
	}
	return nq
}

func assertVerifyError(t *testing.T, err error, tc verifyCase, name string) {
	t.Helper()
	if tc.want == nil {
		if err != nil {
			t.Fatalf("verification failed: %v", err)
		}
		return
	}
	if !errors.Is(err, tc.want) {
		t.Fatalf("error = %v, want %v", err, tc.want)
	}
	if want := fmt.Sprintf("named query %q: %s", name, tc.want); !strings.Contains(err.Error(), want) {
		t.Errorf("error = %q, want it to hold %q", err, want)
	}
	if !strings.Contains(err.Error(), tc.detail) {
		t.Errorf("error = %q, want it to hold %q", err, tc.detail)
	}
	if tc.want != errs.ErrQueryPrepare {
		return
	}
	var databaseError *mysql.MySQLError
	if !errors.As(err, &databaseError) {
		t.Fatalf("prepare failure lost the database error: %v", err)
	}
	if tc.code != 0 && databaseError.Number != tc.code {
		t.Errorf("database error %d, want %d: %v", databaseError.Number, tc.code, err)
	}
}

// verifyTableCounts returns the row count of each table the verify cases can
// write to.
func verifyTableCounts(t *testing.T, database *sql.DB) map[string]int {
	t.Helper()
	counts := make(map[string]int)
	for _, table := range []string{"alpha", "beta", "verify_writes"} {
		var count int
		if err := database.QueryRowContext(context.Background(), "SELECT COUNT(*) FROM `"+table+"`").Scan(&count); err != nil {
			t.Fatalf("count %s: %v", table, err)
		}
		counts[table] = count
	}
	return counts
}

func preparedStatementCount(t *testing.T, database *sql.DB) int {
	t.Helper()
	var name string
	var count int
	if err := database.QueryRowContext(context.Background(), "SHOW GLOBAL STATUS LIKE 'Prepared_stmt_count'").Scan(&name, &count); err != nil {
		t.Fatalf("read prepared statement count: %v", err)
	}
	return count
}
