package util_test

import (
	"testing"

	"github.com/rah-0/margo/util"
)

type sqlOffsetCase struct {
	name string
	s    string
	i    int
	want int
}

type sqlByteCase struct {
	c    byte
	want bool
}

type stringPredicateCase struct {
	input string
	want  bool
}

type stringMapCase struct {
	input string
	want  string
}

type sqlTextCase struct {
	name  string
	input string
	want  string
}

type placeholderCountCase struct {
	input string
	want  int
}

func TestQuotedEnd(t *testing.T) {
	t.Parallel()
	for _, tc := range []sqlOffsetCase{
		{"single quotes", "'abc'", 0, 5},
		{"inside a statement", "x 'abc' y", 2, 7},
		{"empty string", "''", 0, 2},
		{"double quotes", `"abc"`, 0, 5},
		{"backticks", "`abc`", 0, 5},
		{"other quotes inside", `'say "hi" and ` + "`x`'", 0, 18},
		{"doubled single quote", "'it''s'", 0, 7},
		{"only a doubled quote", "''''", 0, 4},
		{"doubled double quote", `"say ""hi"""`, 0, 12},
		{"doubled backtick", "`a``b`", 0, 6},
		{"backslash escapes a single quote", `'it\'s'`, 0, 7},
		{"backslash escapes a double quote", `"say \"hi\""`, 0, 12},
		{"escaped backslash before the quote", `'a\\'`, 0, 5},
		{"backslash does not escape in backticks", "`a\\`b`", 0, 4},
		{"comment marks inside", "'-- /* */ #'", 0, 12},
		{"unterminated", "'abc", 0, -1},
		{"lone quote", "'", 0, -1},
		{"unterminated backticks", "`abc", 0, -1},
		{"doubled quote at the end", "'it''", 0, -1},
		{"escaped closing quote", `'abc\'`, 0, -1},
		{"trailing backslash", `"abc\`, 0, -1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			if got := util.QuotedEnd(tc.s, tc.i); got != tc.want {
				t.Fatalf("QuotedEnd(%q, %d) = %d; want %d", tc.s, tc.i, got, tc.want)
			}
		})
	}
}

func TestLineEnd(t *testing.T) {
	t.Parallel()
	for _, tc := range []sqlOffsetCase{
		{"comment before a newline", "-- x\nSELECT 1", 0, 4},
		{"comment at the end", "SELECT 1 -- x", 9, 13},
		{"no newline", "abc", 0, 3},
		{"at the end", "abc", 3, 3},
		{"at a newline", "\nabc", 0, 0},
		{"later line", "a\nb\nc", 2, 3},
		{"CRLF", "# x\r\ny", 0, 4},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			if got := util.LineEnd(tc.s, tc.i); got != tc.want {
				t.Fatalf("LineEnd(%q, %d) = %d; want %d", tc.s, tc.i, got, tc.want)
			}
		})
	}
}

func TestSQLTokenStart(t *testing.T) {
	t.Parallel()
	for _, tc := range []sqlOffsetCase{
		{"token", "SELECT", 0, 0},
		{"whitespace", " \t\r\n\f\vSELECT", 0, 6},
		{"from an offset", "a  b", 1, 3},
		{"hash comment", "# note\nSELECT", 0, 7},
		{"comments and whitespace", "  # a\n # b\n\tX", 0, 12},
		{"hash right after a token", "(?)# x\n, (0)", 3, 7},
		{"only whitespace", "   ", 0, 3},
		{"only a comment", "# note", 0, 6},
		{"empty", "", 0, 0},
		{"at the end", "ab", 2, 2},
		{"dash comment is a token", "-- note\nX", 0, 0},
		{"block comment is a token", "/* note */X", 0, 0},
		{"non-breaking space is a token", " X", 0, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			if got := util.SQLTokenStart(tc.s, tc.i); got != tc.want {
				t.Fatalf("SQLTokenStart(%q, %d) = %d; want %d", tc.s, tc.i, got, tc.want)
			}
		})
	}
}

func TestIsSQLSpace(t *testing.T) {
	t.Parallel()
	for _, tc := range []sqlByteCase{
		{' ', true}, {'\t', true}, {'\n', true}, {'\r', true}, {'\f', true}, {'\v', true},
		{0, false}, {'a', false}, {'#', false}, {'-', false}, {0xa0, false}, {0x85, false},
	} {
		if got := util.IsSQLSpace(tc.c); got != tc.want {
			t.Errorf("IsSQLSpace(%q) = %v; want %v", tc.c, got, tc.want)
		}
	}
}

func TestIsSQLWordByte(t *testing.T) {
	t.Parallel()
	for _, tc := range []sqlByteCase{
		{'a', true}, {'z', true}, {'A', true}, {'Z', true}, {'0', true}, {'9', true},
		{'_', true}, {'$', true}, {0x80, true}, {0xc3, true}, {0xff, true},
		{0, false}, {' ', false}, {'\n', false}, {'-', false}, {'.', false}, {',', false},
		{'(', false}, {')', false}, {'?', false}, {'#', false}, {'@', false},
		{'\'', false}, {'"', false}, {'`', false}, {0x7f, false},
	} {
		if got := util.IsSQLWordByte(tc.c); got != tc.want {
			t.Errorf("IsSQLWordByte(%q) = %v; want %v", tc.c, got, tc.want)
		}
	}
}

func TestIsSQLLineComment(t *testing.T) {
	t.Parallel()
	for _, tc := range []stringPredicateCase{
		{"# note", true},
		{"#note", true},
		{"#", true},
		{"-- note", true},
		{"--\tnote", true},
		{"--\x7fnote", true},
		{"--", true},
		{"--note", false},
		{"--1", false},
		{"-", false},
		{"SELECT 1 -- note", false},
		{"", false},
	} {
		if got := util.IsSQLLineComment(tc.input); got != tc.want {
			t.Errorf("IsSQLLineComment(%q) = %t, want %t", tc.input, got, tc.want)
		}
	}
}

func TestQuoteIdent(t *testing.T) {
	t.Parallel()
	for _, tc := range []stringMapCase{
		{"users", "`users`"},
		{"margo_schema_version", "`margo_schema_version`"},
		{"", "``"},
		{"my table", "`my table`"},
		{"東京", "`東京`"},
		{"a`b", "`a``b`"},
		{"`", "````"},
		{"``", "``````"},
		{"`a`", "```a```"},
		{"'\"", "`'\"`"},
	} {
		if got := util.QuoteIdent(tc.input); got != tc.want {
			t.Errorf("QuoteIdent(%q) = %q; want %q", tc.input, got, tc.want)
		}
	}
}

func TestStripSQLComments(t *testing.T) {
	t.Parallel()
	for _, tc := range []sqlTextCase{
		{
			"line comment at end",
			"SELECT 1; -- comment\nSELECT 2;",
			"SELECT 1; \nSELECT 2;",
		},
		{
			"block comment inline",
			"SELECT /* inline comment */ 1;",
			"SELECT   1;",
		},
		{
			"block comment multiline",
			"SELECT 1; /* comment\nacross lines */ SELECT 2;",
			"SELECT 1;   SELECT 2;",
		},
		{
			"quote with double dash",
			"SELECT '-- not a comment';",
			"SELECT '-- not a comment';",
		},
		{
			"quote with /* block */",
			`SELECT '/* not a comment */';`,
			`SELECT '/* not a comment */';`,
		},
		{
			"nested quotes and comments",
			`SELECT "abc"; -- comment`,
			`SELECT "abc"; `,
		},
		{
			"comment between queries",
			"SELECT 1; -- comment\n-- another\nSELECT 2;",
			"SELECT 1; \n\nSELECT 2;",
		},
		{
			"only comment",
			"-- full comment line\n",
			"\n",
		},
		{
			"no comments",
			"SELECT 1; SELECT 2;",
			"SELECT 1; SELECT 2;",
		},
		{
			"escaped quote before double dash",
			`SELECT 'it\'s -- x' AS a; -- note`,
			`SELECT 'it\'s -- x' AS a; `,
		},
		{
			"escaped quote before block comment",
			`SELECT 'it\'s /* x */' AS a /* note */;`,
			`SELECT 'it\'s /* x */' AS a  ;`,
		},
		{
			"escaped double quote",
			`SELECT "say \"-- hi\" /* x */" AS a; -- note`,
			`SELECT "say \"-- hi\" /* x */" AS a; `,
		},
		{
			"escaped backslash ends the string",
			`SELECT 'a\\' -- note` + "\nFROM t",
			`SELECT 'a\\' ` + "\nFROM t",
		},
		{
			"backtick identifier with comment marks",
			"SELECT `a--b/*c*/` FROM t -- note",
			"SELECT `a--b/*c*/` FROM t ",
		},
		{
			"backslash does not escape in backticks",
			"SELECT `a\\` -- note\nFROM t",
			"SELECT `a\\` \nFROM t",
		},
		{
			"doubled quote",
			"SELECT 'it''s -- x /* y */' AS a; -- note",
			"SELECT 'it''s -- x /* y */' AS a; ",
		},
		{
			"unterminated quote keeps the rest",
			"SELECT 1 -- note\nWHERE a = 'x -- y\n/* z */",
			"SELECT 1 \nWHERE a = 'x -- y\n/* z */",
		},
		{
			"double dash inside block comment",
			"SELECT /* a -- b */ 1;\nSELECT 2;",
			"SELECT   1;\nSELECT 2;",
		},
		{
			"unterminated block comment keeps the rest",
			"SELECT 1; /* never closed\nSELECT 'x';",
			"SELECT 1; /* never closed\nSELECT 'x';",
		},
		{
			"line comment at end without newline",
			"SELECT 1;\n-- trailing",
			"SELECT 1;\n",
		},
		// A -- comment needs whitespace, a control character, or the end after it.
		{"dashes inside an expression", "SELECT a--1 FROM t", "SELECT a--1 FROM t"},
		{"dashes before a letter", "SELECT 1 --note\nFROM t", "SELECT 1 --note\nFROM t"},
		{"dashes before a space", "SELECT 1 -- note\nFROM t", "SELECT 1 \nFROM t"},
		{"dashes before a tab", "SELECT 1 --\tx\nFROM t", "SELECT 1 \nFROM t"},
		{"dashes before a control character", "SELECT 1 --\x01x\nFROM t", "SELECT 1 \nFROM t"},
		{"dashes before DEL", "SELECT 1 --\x7f it's\nFROM t", "SELECT 1 \nFROM t"},
		{"dashes at the end", "SELECT 1 --", "SELECT 1 "},
		{"dashes before a newline", "SELECT 1 --\nFROM t", "SELECT 1 \nFROM t"},
		{"dashes before CRLF", "SELECT 1 --\r\nFROM t", "SELECT 1 \nFROM t"},
		{"hash comment", "SELECT 1 # x\nFROM t", "SELECT 1 \nFROM t"},
		{"hash without a space", "SELECT 1 #x\nFROM t", "SELECT 1 \nFROM t"},
		{"hash at the end", "SELECT 1 #", "SELECT 1 "},
		{"hash inside quotes", "SELECT '#', \"#\", `#` FROM t # note", "SELECT '#', \"#\", `#` FROM t "},
		// MariaDB reads executable comments and optimizer hints.
		{"executable comment", "SELECT /*! STRAIGHT_JOIN */ a FROM t", "SELECT /*! STRAIGHT_JOIN */ a FROM t"},
		{"versioned executable comment", "SELECT 1 /*!50001 + 1 */", "SELECT 1 /*!50001 + 1 */"},
		{"MariaDB executable comment", "SELECT 1 /*M!100100 + 1 */", "SELECT 1 /*M!100100 + 1 */"},
		{"optimizer hint", "SELECT /*+ NO_INDEX(t) */ a FROM t", "SELECT /*+ NO_INDEX(t) */ a FROM t"},
		{"plain block comment", "SELECT /* plain */ a FROM t", "SELECT   a FROM t"},
		{"bang after a space", "SELECT /* ! */ a FROM t", "SELECT   a FROM t"},
		// A removed block comment still separates the tokens around it.
		{"block comment between words", "SELECT id/* pk */FROM users", "SELECT id FROM users"},
		{"block comment between dashes", "SELECT 1 -/**/- 1 AS n", "SELECT 1 - - 1 AS n"},
		{"empty block comment", "SELECT a/**/b", "SELECT a b"},
		// MariaDB rejects an unterminated block comment, so it stays.
		{"unterminated block comment", "SELECT a /* x\nFROM t", "SELECT a /* x\nFROM t"},
		{"only an unterminated block comment", "/* x", "/* x"},
		{"unterminated after a closed block comment", "SELECT /* a */ 1 /* b -- c", "SELECT   1 /* b -- c"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			if got := util.StripSQLComments(tc.input); got != tc.want {
				t.Fatalf("StripSQLComments(%q) = %q; want %q", tc.input, got, tc.want)
			}
		})
	}
}

func TestSQLSyntax(t *testing.T) {
	t.Parallel()
	for _, tc := range []sqlTextCase{
		{"no quoted text", "SELECT a FROM t WHERE b = ?", "SELECT a FROM t WHERE b = ?"},
		{"single quotes", "SELECT 'a?b' FROM t", "SELECT '' FROM t"},
		{"double quotes", `SELECT "a?b" FROM t`, `SELECT "" FROM t`},
		{"backticks", "SELECT `a?b` FROM t", "SELECT `` FROM t"},
		{"empty quoted text", "SELECT '', \"\", ``", "SELECT '', \"\", ``"},
		{"other quotes inside", "SELECT '\"?`', \"'?`\", `'?\"`", "SELECT '', \"\", ``"},
		{"doubled single quote", "SELECT 'it''s ?', ?", "SELECT '', ?"},
		{"doubled double quote", `SELECT "say ""?""", ?`, `SELECT "", ?`},
		{"doubled backtick", "SELECT `a``?` FROM t", "SELECT `` FROM t"},
		{"backslash-escaped single quote", `SELECT 'it\'s ?', ?`, `SELECT '', ?`},
		{"backslash-escaped double quote", `SELECT "say \"?\"", ?`, `SELECT "", ?`},
		{"backslash does not escape in backticks", "SELECT `a\\`, '?'", "SELECT ``, ''"},
		{"comment marks in quoted text", "SELECT '-- ?', \"/* ? */\", `# ?`, ?", "SELECT '', \"\", ``, ?"},
		{"comments removed", "SELECT ? -- ?\n# ?\n/* ? */ FROM t", "SELECT ? \n\n  FROM t"},
		{"block comment between words", "SELECT id/* ? */FROM t", "SELECT id FROM t"},
		{"dashes before DEL", "SELECT a FROM t --\x7f it's\nWHERE b = ?", "SELECT a FROM t \nWHERE b = ?"},
		{"kept comments stay", "SELECT /*! ? */ 1 /*M!100100 + ? */ /*+ ? */", "SELECT /*! ? */ 1 /*M!100100 + ? */ /*+ ? */"},
		{"quoted text in a kept comment", "SELECT 1 /*! + '?' */", "SELECT 1 /*! + '' */"},
		{"unterminated single quote", "SELECT ? 'a ? -- b\n/* c */", "SELECT ? ''"},
		{"unterminated backtick", "SELECT `a ?", "SELECT ``"},
		{"unterminated block comment", "SELECT ? /* ? 'x", "SELECT ? /*"},
		{"empty", "", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			if got := util.SQLSyntax(tc.input); got != tc.want {
				t.Fatalf("SQLSyntax(%q) = %q; want %q", tc.input, got, tc.want)
			}
		})
	}
}

func TestCountPlaceholders(t *testing.T) {
	t.Parallel()
	for _, tc := range []placeholderCountCase{
		{"", 0},
		{"SELECT 1", 0},
		{"?", 1},
		{"SELECT ??", 2},
		{"SELECT a FROM t WHERE a = ? AND b = ?", 2},
		{"INSERT INTO t (a, b) VALUES (?, ?)", 2},
		{"SELECT '?', \"?\", `?`", 0},
		{"SELECT 'it''s ?', ?", 1},
		{`SELECT 'a\'?', ?`, 1},
		{"SELECT ? -- ?\n, ? # ?\n/* ? */", 2},
		{"SELECT ? /*! + ? */ /*M!100100 + ? */ /*+ ? */", 4},
		{"SELECT a--? FROM t", 1},
		{"SELECT ? /* ?", 1},
		{"SELECT a FROM t --\x7f it's\nWHERE b = ?", 1},
		{"SELECT ?, 'unterminated ?", 1},
	} {
		if got := util.CountPlaceholders(tc.input); got != tc.want {
			t.Errorf("CountPlaceholders(%q) = %d; want %d", tc.input, got, tc.want)
		}
	}
}

func TestHasPlaceholder(t *testing.T) {
	t.Parallel()
	for _, tc := range []stringPredicateCase{
		{"", false},
		{"SELECT 1", false},
		{"?", true},
		{"SELECT id FROM t WHERE id = ?", true},
		{"INSERT INTO t (a, b) VALUES (?, ?)", true},
		{"SELECT '?' = ?", true},
		// A ? in quoted text or in a comment MariaDB ignores is not a placeholder.
		{"SELECT '?'", false},
		{`SELECT "?"`, false},
		{"SELECT `?`", false},
		{"SELECT 1 -- ?", false},
		{"SELECT 1 # ?", false},
		{"SELECT 1 /* ? */", false},
		// MariaDB reads these.
		{"SELECT 1 --?", true},
		{"SELECT 1 /*! + ? */", true},
		{"SELECT 1 /*M!100100 + ? */", true},
	} {
		if got := util.HasPlaceholder(tc.input); got != tc.want {
			t.Errorf("HasPlaceholder(%q) = %v; want %v", tc.input, got, tc.want)
		}
	}
}

func TestTrimSQLStatementEnd(t *testing.T) {
	t.Parallel()
	for _, tc := range []sqlTextCase{
		{name: "no terminator", input: "SELECT 1", want: "SELECT 1"},
		{name: "semicolon", input: "SELECT 1;", want: "SELECT 1"},
		{name: "semicolons and whitespace", input: "SELECT 1 ;; \t\r\n\f\v; ", want: "SELECT 1"},
		{name: "leading whitespace kept", input: " \nSELECT 1;", want: " \nSELECT 1"},
		{name: "inner semicolon kept", input: "SELECT ';' AS s;", want: "SELECT ';' AS s"},
		{name: "only terminators", input: "; ;\n", want: ""},
		{name: "empty", input: "", want: ""},
		{name: "non-ASCII space kept", input: "SELECT 1\u00a0", want: "SELECT 1\u00a0"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			if got := util.TrimSQLStatementEnd(tc.input); got != tc.want {
				t.Fatalf("TrimSQLStatementEnd(%q) = %q; want %q", tc.input, got, tc.want)
			}
		})
	}
}

func TestIsSQLFile(t *testing.T) {
	t.Parallel()
	for _, tc := range []stringPredicateCase{
		{"FindAlpha.sql", true},
		{"FindAlpha.SQL", true},
		{"FindAlpha.Sql", true},
		{"0001_init.sql", true},
		{"a.b.sql", true},
		{"dir/FindAlpha.sql", true},
		{".sql", true},
		{".SQL", true},
		{"x.sql.bak", false},
		{"x.sqlx", false},
		{"x.sq", false},
		{"x_sql", false},
		{"sql", false},
		{"x.ſql", false}, // long s folds to s only under Unicode folding
		{"README.md", false},
		{"", false},
	} {
		if got := util.IsSQLFile(tc.input); got != tc.want {
			t.Errorf("IsSQLFile(%q) = %v; want %v", tc.input, got, tc.want)
		}
	}
}
