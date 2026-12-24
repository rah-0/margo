package query_test

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/rah-0/margo/errs"
	"github.com/rah-0/margo/query"
	"github.com/rah-0/margo/structs"
)

type extractRowsCase struct {
	name    string
	content string
	rows    []string
	tuple   string // Query[RowStart:RowEnd]; empty without Rows
}

type selectStarCase struct {
	queries []string
	index   string // the detail naming the query that holds SELECT *
}

type checkNamedQueryCase struct {
	name    string
	query   string // the query name
	content string
	want    error
	detail  string
}

type checkRowsCase struct {
	name    string
	content string
	shift   int // added to RowStart, as a hand-built NamedQuery might
	want    error
	detail  string
}

func TestCheckNoSelectStar_Allowed(t *testing.T) {
	tests := []string{
		"SELECT id, name FROM users",
		"select count(*) from logs",
		"SELECT a.* FROM table a",
		"SELECT\nname\nFROM customers",
		// SELECT * in quoted text or in a comment MariaDB ignores.
		"SELECT 'SELECT *' AS s FROM t",
		`SELECT "select *" AS s FROM t`,
		"SELECT `select *` FROM t",
		"SELECT 'it''s SELECT *' AS s",
		"SELECT a FROM t -- SELECT *",
		"SELECT a FROM t # SELECT * FROM u",
		"SELECT a /* SELECT * */ FROM t",
		"SELECT a FROM t --\nWHERE b = 'SELECT *'",
		// A word that ends in select is an identifier, not SELECT.
		"SELECT last_select * 2 AS n FROM t",
		"SELECT cost$select * 2 AS n FROM t",
		"SELECT éselect * 2 AS n FROM t",
	}

	if err := query.CheckNoSelectStar(tests); err != nil {
		t.Errorf("Expected no error, got: %v", err)
	}
}

func TestCheckNoSelectStar_Disallowed(t *testing.T) {
	tests := []selectStarCase{
		{[]string{"SELECT * FROM users"}, "query at index 0"},
		{[]string{"select\n* from products"}, "query at index 0"},
		{[]string{"Select     *     from items"}, "query at index 0"},
		{[]string{"SELECT id FROM users", "SELECT *, id FROM items"}, "query at index 1"},
		{[]string{"SELECT /* columns */ * FROM t"}, "query at index 0"},
		{[]string{"SELECT a FROM t; # note\nSELECT * FROM u"}, "query at index 0"},
		{[]string{"SELECT 'it''s' AS s; SELECT * FROM t"}, "query at index 0"},
		{[]string{"SELECT a--1 AS x FROM t WHERE b IN (SELECT * FROM u)"}, "query at index 0"},
		{[]string{"SELECT a FROM t --note\nUNION SELECT * FROM u"}, "query at index 0"},
		{[]string{"SELECT a FROM t UNION(SELECT * FROM u)"}, "query at index 0"},
		{[]string{"SELECT last_select * 2 AS n FROM t;SELECT * FROM u"}, "query at index 0"},
		// MariaDB runs executable comments.
		{[]string{"SELECT a FROM t /*! UNION SELECT * FROM u */"}, "query at index 0"},
		{[]string{"SELECT 'x' AS s", "SELECT a FROM t /*M!100100 UNION SELECT * FROM u */"}, "query at index 1"},
	}

	for i, tc := range tests {
		err := query.CheckNoSelectStar(tc.queries)
		if want := errs.ErrSelectStarNotAllowed.Error() + ": " + tc.index; !errors.Is(err, errs.ErrSelectStarNotAllowed) || err.Error() != want {
			t.Errorf("test %d: expected %q, got %v", i, want, err)
		}
	}
}

func TestCheckNamedQuery(t *testing.T) {
	t.Parallel()
	for _, tc := range []checkNamedQueryCase{
		{name: "many", query: "ListAlpha", content: "-- Returns: id\n-- ResultMode: many\nSELECT id FROM alpha\n"},
		{name: "default many", query: "ListAlpha", content: "-- Returns: id\nSELECT id FROM alpha\n"},
		{name: "empty tag value", query: "ListAlpha", content: "-- Returns: id\n-- ResultMode:\nSELECT id FROM alpha\n"},
		{name: "one", query: "FindAlpha", content: "-- Params: id\n-- Returns: id\n-- ResultMode: one\nSELECT id FROM alpha WHERE id = ?\n"},
		{name: "exec without returns", query: "DeleteAlpha", content: "-- ResultMode: exec\nDELETE FROM alpha\n"},
		{name: "rows", query: "InsertAlpha", content: "-- ResultMode: exec\n-- Rows: id\nINSERT INTO alpha (id) VALUES (?)\n"},
		{name: "unicode name", query: "Ärger", content: "-- Returns: id\nSELECT id FROM alpha\n"},
		{name: "lower-case name", query: "listAlpha", content: "-- Returns: id\nSELECT id FROM alpha\n"},
		{name: "leading digit", query: "1ListAlpha", content: "-- Returns: id\nSELECT id FROM alpha\n"},
		{name: "leading underscore", query: "_listAlpha", content: "-- Returns: id\nSELECT id FROM alpha\n"},
		{
			name: "hyphenated name", query: "List-Alpha", content: "-- Returns: id\nSELECT id FROM alpha\n",
			want: errs.ErrQueryName, detail: `: "List-Alpha"`,
		},
		{
			name: "dotted name", query: "List.Alpha", content: "-- Returns: id\nSELECT id FROM alpha\n",
			want: errs.ErrQueryName, detail: `: "List.Alpha"`,
		},
		{
			name: "spaced name", query: "List Alpha", content: "-- Returns: id\nSELECT id FROM alpha\n",
			want: errs.ErrQueryName, detail: `: "List Alpha"`,
		},
		{
			name: "empty name", query: "", content: "-- Returns: id\nSELECT id FROM alpha\n",
			want: errs.ErrQueryName, detail: `: ""`,
		},
		{
			name: "unknown mode", query: "ListAlpha", content: "-- Returns: id\n-- ResultMode: Single\nSELECT id FROM alpha\n",
			want: errs.ErrResultModeInvalid, detail: `: "single"`,
		},
		{
			name: "unknown first of several modes", query: "ListAlpha", content: "-- Returns: id\n-- ResultMode: all, many\nSELECT id FROM alpha\n",
			want: errs.ErrResultModeInvalid, detail: `: "all"`,
		},
		{
			name: "many without returns", query: "ListAlpha", content: "-- ResultMode: many\nSELECT id FROM alpha\n",
			want: errs.ErrReturnsRequired, detail: `ResultMode is "many"`,
		},
		{
			name: "default many without returns", query: "ListAlpha", content: "SELECT id FROM alpha\n",
			want: errs.ErrReturnsRequired, detail: `ResultMode is "many"`,
		},
		{
			name: "one without returns", query: "FindAlpha", content: "-- ResultMode: one\nSELECT id FROM alpha LIMIT 1\n",
			want: errs.ErrReturnsRequired, detail: `ResultMode is "one"`,
		},
		{
			name: "rows without exec", query: "InsertAlpha", content: "-- Rows: id\nINSERT INTO alpha (id) VALUES (?)\n",
			want: errs.ErrRowsRequireExec, detail: `ResultMode is "many"`,
		},
		{
			name: "rows without tuple", query: "UpdateAlpha", content: "-- ResultMode: exec\n-- Rows: id\nUPDATE alpha SET id = ?\n",
			want: errs.ErrRowsTuple, detail: "no VALUES tuple holds a placeholder",
		},
		{name: "result type", query: "ListAlpha", content: "-- Returns: id\n-- ResultType: FoundAlpha\nSELECT id FROM alpha\n"},
		{name: "empty result type", query: "ListAlpha", content: "-- Returns: id\n-- ResultType:\nSELECT id FROM alpha\n"},
		{
			name: "result type keyword", query: "ListAlpha", content: "-- Returns: id\n-- ResultType: type\nSELECT id FROM alpha\n",
			want: errs.ErrResultTypeName, detail: `: "type" is a Go keyword`,
		},
		{
			name: "unexported result type", query: "ListAlpha", content: "-- Returns: id\n-- ResultType: alpha\nSELECT id FROM alpha\n",
			want: errs.ErrResultTypeName, detail: `: "alpha"`,
		},
		{
			name: "qualified result type", query: "ListAlpha", content: "-- Returns: id\n-- ResultType: Alpha.Entity\nSELECT id FROM alpha\n",
			want: errs.ErrResultTypeName, detail: `: "Alpha.Entity"`,
		},
		{
			name: "two result types", query: "ListAlpha", content: "-- Returns: id\n-- ResultType: Alpha Beta\nSELECT id FROM alpha\n",
			want: errs.ErrResultTypeName, detail: `: "Alpha Beta"`,
		},
		{
			name: "result type with exec", query: "DeleteAlpha", content: "-- ResultMode: exec\n-- ResultType: Alpha\nDELETE FROM alpha\n",
			want: errs.ErrResultTypeMode, detail: `ResultMode is "exec"`,
		},
		{
			name: "result type with rows", query: "InsertAlpha", content: "-- ResultMode: exec\n-- ResultType: Alpha\n-- Rows: id\nINSERT INTO alpha (id) VALUES (?)\n",
			want: errs.ErrResultTypeMode, detail: `ResultMode is "exec"`,
		},
		{
			name: "result type with MapAs", query: "ListAlpha", content: "-- Returns: id\n-- ResultType: Alpha\n-- MapAs: alpha\nSELECT id FROM alpha\n",
			want: errs.ErrResultTypeMapAs, detail: `: "alpha"`,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			err := query.CheckNamedQuery(query.ExtractNamedQuery(tc.content, tc.query))
			if tc.want == nil {
				if err != nil {
					t.Fatalf("CheckNamedQuery = %v, want nil", err)
				}
				return
			}
			if !errors.Is(err, tc.want) || !strings.Contains(err.Error(), tc.detail) {
				t.Fatalf("CheckNamedQuery = %v, want %v with %q", err, tc.want, tc.detail)
			}
		})
	}
}

func TestCheckNamedQueryHandBuiltMode(t *testing.T) {
	t.Parallel()
	for _, mode := range []string{"", "MANY", "One", "Exec"} {
		nq := structs.NamedQuery{Name: "FindAlpha", Query: "SELECT id FROM alpha", Returns: []string{"id"}, Mode: mode}
		if err := query.CheckNamedQuery(nq); err != nil {
			t.Errorf("CheckNamedQuery(Mode %q) = %v, want nil", mode, err)
		}
	}
	nq := structs.NamedQuery{Name: "FindAlpha", Query: "SELECT id FROM alpha"}
	if err := query.CheckNamedQuery(nq); !errors.Is(err, errs.ErrReturnsRequired) || !strings.Contains(err.Error(), `ResultMode is "many"`) {
		t.Errorf("CheckNamedQuery(empty Mode, no Returns) = %v, want %v for many", err, errs.ErrReturnsRequired)
	}
}

// extractRowsCases also seed FuzzCheckRows.
func extractRowsCases() []extractRowsCase {
	return []extractRowsCase{
		{
			name:    "plain VALUES",
			content: "-- ResultMode: exec\n-- Rows: a b\nINSERT INTO t (a, b) VALUES (?, ?)\n",
			rows:    []string{"a", "b"},
			tuple:   "(?, ?)",
		},
		{
			name:    "VALUE",
			content: "-- ResultMode: exec\n-- Rows: a\nINSERT INTO t (a) VALUE (?)\n",
			rows:    []string{"a"},
			tuple:   "(?)",
		},
		{
			name:    "lowercase keyword before a newline",
			content: "-- ResultMode: exec\n-- Rows: a\nINSERT INTO t (a) values\n(?)\n",
			rows:    []string{"a"},
			tuple:   "(?)",
		},
		{
			name: "on duplicate key update",
			content: "-- ResultMode: exec\n-- Rows: a b\nINSERT INTO t (a, `b`)\nVALUES (?, ?)\n" +
				"ON DUPLICATE KEY UPDATE `b` = IF(VALUES(a) > a, VALUES(`b`), `b`), a = GREATEST(a, VALUES(a))\n",
			rows:  []string{"a", "b"},
			tuple: "(?, ?)",
		},
		{
			name:    "quoted and commented marks",
			content: "-- ResultMode: exec\n-- Rows: a\nINSERT INTO `t?` (a, b, c, d) VALUES ('?', \"?\", `?`, ?) # VALUES (?)\n",
			rows:    []string{"a"},
			tuple:   "('?', \"?\", `?`, ?)",
		},
		{
			name:    "escaped and doubled quotes",
			content: "-- ResultMode: exec\n-- Rows: a\nINSERT INTO t (a, b, c, d) VALUES ('it''s ?', 'a\\'?', \"say \"\"?\"\"\", ?)\n",
			rows:    []string{"a"},
			tuple:   "('it''s ?', 'a\\'?', \"say \"\"?\"\"\", ?)",
		},
		{
			name:    "nested expression",
			content: "-- ResultMode: exec\n-- Rows: a b\nINSERT INTO t (a, b) VALUES (NULLIF(?, ''), IF(? REGEXP '^[(]', 1, NULL))\n",
			rows:    []string{"a", "b"},
			tuple:   "(NULLIF(?, ''), IF(? REGEXP '^[(]', 1, NULL))",
		},
		{
			name:    "repeated name",
			content: "-- ResultMode: exec\n-- Rows: id name name\nINSERT INTO t (id, name) VALUES (?, CONCAT(?, '/', ?))\n",
			rows:    []string{"id", "name", "name"},
			tuple:   "(?, CONCAT(?, '/', ?))",
		},
		{
			name:    "trailing semicolon",
			content: "-- ResultMode: exec\n-- Rows: a\nINSERT INTO t (a) VALUES (?);\n",
			rows:    []string{"a"},
			tuple:   "(?)",
		},
		{
			name:    "last non-empty tag wins",
			content: "-- Rows: x\n-- ResultMode: exec\nINSERT INTO t (a, b) VALUES (?, ?)\n-- Rows: a b\n-- Rows:\n",
			rows:    []string{"a", "b"},
			tuple:   "(?, ?)",
		},
		{
			name:    "without rows",
			content: "-- ResultMode: exec\nINSERT INTO t (a) VALUES (?)\n",
		},
	}
}

// TestExtractNamedQueryCommentLines checks that whole-line comments follow
// MariaDB's rules: a -- line needs whitespace after the dashes.
func TestExtractNamedQueryCommentLines(t *testing.T) {
	t.Parallel()
	nq := query.ExtractNamedQuery("-- ResultMode: exec\n# note\n-- note\n--note\nDELETE FROM t\n", "Purge")
	if want := "--note\nDELETE FROM t"; nq.Query != want {
		t.Fatalf("Query = %q, want %q", nq.Query, want)
	}
}

func TestExtractNamedQueryRows(t *testing.T) {
	t.Parallel()
	for _, tc := range extractRowsCases() {
		t.Run(tc.name, func(t *testing.T) {
			nq := query.ExtractNamedQuery(tc.content, "Rows")
			if !slices.Equal(nq.Rows, tc.rows) {
				t.Fatalf("Rows = %q, want %q", nq.Rows, tc.rows)
			}
			if tc.rows == nil {
				if nq.Rows != nil || nq.RowStart != 0 || nq.RowEnd != 0 {
					t.Fatalf("query without Rows: Rows=%q RowStart=%d RowEnd=%d", nq.Rows, nq.RowStart, nq.RowEnd)
				}
			} else if got := nq.Query[nq.RowStart:nq.RowEnd]; got != tc.tuple {
				t.Fatalf("tuple = %q, want %q", got, tc.tuple)
			}
			var lines []string
			for line := range strings.Lines(tc.content) {
				if !strings.HasPrefix(line, "-- Rows:") {
					lines = append(lines, line)
				}
			}
			untagged := query.ExtractNamedQuery(strings.Join(lines, ""), "Rows")
			if nq.Query != untagged.Query || nq.QueryEncoded != untagged.QueryEncoded {
				t.Fatalf("the Rows tag changed the SQL: %q, want %q", nq.Query, untagged.Query)
			}
			if err := query.CheckRows(nq); err != nil {
				t.Fatalf("CheckRows = %v", err)
			}
		})
	}
}

// checkRowsCases also seed FuzzCheckRows.
func checkRowsCases() []checkRowsCase {
	const valid = "-- ResultMode: exec\n-- Rows: a b\nINSERT INTO t (a, b) VALUES (?, ?)\n"
	return []checkRowsCase{
		{name: "valid", content: valid},
		{name: "no rows", content: "-- Returns: a\nSELECT a FROM t WHERE a = ?\n"},
		{
			name:    "mode many",
			content: "-- ResultMode: many\n-- Rows: a\nINSERT INTO t (a) VALUES (?)\n",
			want:    errs.ErrRowsRequireExec, detail: `ResultMode is "many"`,
		},
		{
			name:    "mode one",
			content: "-- ResultMode: one\n-- Rows: a\nINSERT INTO t (a) VALUES (?)\n",
			want:    errs.ErrRowsRequireExec, detail: `ResultMode is "one"`,
		},
		{
			name:    "mode missing",
			content: "-- Rows: a\nINSERT INTO t (a) VALUES (?)\n",
			want:    errs.ErrRowsRequireExec, detail: `ResultMode is "many"`,
		},
		{
			name:    "update",
			content: "-- ResultMode: exec\n-- Rows: a\nUPDATE t SET a = ?\n",
			want:    errs.ErrRowsTuple, detail: "no VALUES tuple holds a placeholder",
		},
		{
			name:    "two statements with tuples",
			content: "-- ResultMode: exec\n-- Rows: a\nINSERT INTO t (a) VALUES (?); INSERT INTO u (a) VALUES (?)\n",
			want:    errs.ErrRowsTuple, detail: "2 VALUES tuples hold placeholders",
		},
		{
			name:    "two row tuples",
			content: "-- ResultMode: exec\n-- Rows: a\nINSERT INTO t (a) VALUES (?), (?)\n",
			want:    errs.ErrRowsTuple, detail: "placeholder at offset 31 is outside the VALUES tuple",
		},
		{
			name:    "constant row after the tuple",
			content: "-- ResultMode: exec\n-- Rows: a\nINSERT INTO t (a) VALUES (?), (0)\n",
			want:    errs.ErrRowsTuple, detail: "the VALUES list must hold only the row tuple",
		},
		{
			name:    "constant row after a comment",
			content: "-- ResultMode: exec\n-- Rows: a\nINSERT INTO t (a) VALUES (?) # first\n, (0)\n",
			want:    errs.ErrRowsTuple, detail: "the VALUES list must hold only the row tuple",
		},
		{
			name:    "constant row before the tuple",
			content: "-- ResultMode: exec\n-- Rows: a\nINSERT INTO t (a) VALUES (0), (?)\n",
			want:    errs.ErrRowsTuple, detail: "no VALUES tuple holds a placeholder",
		},
		{
			name:    "placeholder in update clause",
			content: "-- ResultMode: exec\n-- Rows: a\nINSERT INTO t (a) VALUES (?) ON DUPLICATE KEY UPDATE a = a + ?\n",
			want:    errs.ErrRowsTuple, detail: "placeholder at offset 61 is outside the VALUES tuple",
		},
		{
			name:    "unclosed parenthesis",
			content: "-- ResultMode: exec\n-- Rows: a\nINSERT INTO t (a) VALUES ((?)\n",
			want:    errs.ErrRowsTuple, detail: "unbalanced parentheses at offset 25",
		},
		{
			name:    "unopened parenthesis",
			content: "-- ResultMode: exec\n-- Rows: a\nINSERT INTO t (a) VALUES (?))\n",
			want:    errs.ErrRowsTuple, detail: "unbalanced parentheses at offset 28",
		},
		{
			name:    "unterminated quote",
			content: "-- ResultMode: exec\n-- Rows: a\nINSERT INTO t (a, b) VALUES (?, 'x)\n",
			want:    errs.ErrRowsTuple, detail: "unterminated quoted text at offset 32",
		},
		{
			name:    "name count",
			content: "-- ResultMode: exec\n-- Rows: a\nINSERT INTO t (a, b) VALUES (?, ?)\n",
			want:    errs.ErrRowsCount, detail: "1 names for 2 placeholders",
		},
		{
			name:    "hand-built offsets",
			content: valid,
			shift:   1,
			want:    errs.ErrRowsTuple, detail: "tuple at 28-34, metadata says 29-34",
		},
	}
}

func TestCheckRows(t *testing.T) {
	t.Parallel()
	for _, tc := range checkRowsCases() {
		t.Run(tc.name, func(t *testing.T) {
			nq := query.ExtractNamedQuery(tc.content, "Rows")
			nq.RowStart += tc.shift
			err := query.CheckRows(nq)
			if tc.want == nil {
				if err != nil {
					t.Fatalf("CheckRows = %v, want nil", err)
				}
				return
			}
			if !errors.Is(err, tc.want) || !strings.Contains(err.Error(), tc.detail) {
				t.Fatalf("CheckRows = %v, want %v with %q", err, tc.want, tc.detail)
			}
		})
	}
}
