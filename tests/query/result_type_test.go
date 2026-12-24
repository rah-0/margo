package query_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/rah-0/margo/errs"
	"github.com/rah-0/margo/query"
	"github.com/rah-0/margo/structs"
)

type extractResultTypeCase struct {
	content string
	want    string
}

type resultTypeTableCase struct {
	resultType string
	want       string
}

// resultTypesCase is a set of queries that a check rejects with want, in an
// error whose whole text is message, or accepts when want is nil.
type resultTypesCase struct {
	name    string
	queries []structs.NamedQuery
	want    error
	message string
}

// resultTypeTables are the tables of the queries that resultTypeQuery makes.
var resultTypeTables = []string{"files", "playlist_files", "HTTPLogs"}

func resultTypeQuery(name, resultType, returns string) structs.NamedQuery {
	return query.ExtractNamedQuery("-- Returns: "+returns+"\n-- ResultType: "+resultType+"\nSELECT "+returns+" FROM files\n", name)
}

func assertResultTypes(t *testing.T, call string, err error, tc resultTypesCase) {
	t.Helper()
	if tc.want == nil {
		if err != nil {
			t.Fatalf("%s = %v, want nil", call, err)
		}
		return
	}
	if !errors.Is(err, tc.want) || err.Error() != tc.message {
		t.Fatalf("%s = %v, want %v with text %q", call, err, tc.want, tc.message)
	}
}

func TestExtractNamedQueryResultType(t *testing.T) {
	t.Parallel()
	for _, tc := range []extractResultTypeCase{
		{content: "SELECT 1 AS id", want: ""},
		{content: "-- ResultType:\nSELECT 1 AS id", want: ""},
		{content: "  -- ResultType:  CheckedFile \r\nSELECT 1 AS id", want: "CheckedFile"},
		{content: "-- resulttype: CheckedFile\nSELECT 1 AS id", want: ""},
	} {
		nq := query.ExtractNamedQuery(tc.content, "Find")
		if nq.ResultType != tc.want || nq.Query != "SELECT 1 AS id" {
			t.Errorf("ExtractNamedQuery(%q): ResultType = %q, Query = %q; want %q and the SQL alone", tc.content, nq.ResultType, nq.Query, tc.want)
		}
	}
}

func TestResultTypeTable(t *testing.T) {
	t.Parallel()
	for _, tc := range []resultTypeTableCase{
		{resultType: "Files", want: "files"},
		{resultType: "PlaylistFiles", want: "playlist_files"},
		{resultType: "HttpLogs", want: "HTTPLogs"},
		{resultType: "HTTPLogs"},
		{resultType: "files"},
		{resultType: "CheckedFile"},
	} {
		if got := query.ResultTypeTable(tc.resultType, resultTypeTables); got != tc.want {
			t.Errorf("ResultTypeTable(%q) = %q, want %q", tc.resultType, got, tc.want)
		}
	}
}

func TestCheckResultTypes(t *testing.T) {
	t.Parallel()
	const conflict = "query: -- ResultType conflicts with a name in the generated code: "
	one := query.ExtractNamedQuery("-- Returns: id checked\n-- ResultMode: one\n-- ResultType: CheckedFile\nSELECT id, 1 AS checked FROM files LIMIT 1\n", "FindChecked")
	for _, tc := range []resultTypesCase{
		{name: "none"},
		{name: "without ResultType", queries: []structs.NamedQuery{
			query.ExtractNamedQuery("-- Returns: id\nSELECT id FROM files\n", "Ids"),
			query.ExtractNamedQuery("-- Returns: name\nSELECT name FROM files\n", "Names"),
		}},
		{name: "shared in both modes", queries: []structs.NamedQuery{resultTypeQuery("Asc", "CheckedFile", "id checked"), resultTypeQuery("Desc", "CheckedFile", "id checked"), one}},
		{name: "two shared types", queries: []structs.NamedQuery{resultTypeQuery("A", "CheckedFile", "id checked"), resultTypeQuery("B", "RankedFile", "id file_rank")}},
		{name: "table with different columns", queries: []structs.NamedQuery{resultTypeQuery("All", "Files", "id name"), resultTypeQuery("Names", "Files", "name")}},
		{
			name:    "other columns",
			queries: []structs.NamedQuery{resultTypeQuery("Asc", "CheckedFile", "id checked"), resultTypeQuery("Desc", "CheckedFile", "id name")},
			want:    errs.ErrResultTypeReturns,
			message: `named query "Desc": query: queries that share a -- ResultType must have the same -- Returns: CheckedFile has "id name" here and "id checked" in named query "Asc"`,
		},
		{
			name:    "other columns in another mode",
			queries: []structs.NamedQuery{resultTypeQuery("Asc", "CheckedFile", "id"), one},
			want:    errs.ErrResultTypeReturns,
			message: `named query "FindChecked": query: queries that share a -- ResultType must have the same -- Returns: CheckedFile has "id checked" here and "id" in named query "Asc"`,
		},
		{
			name:    "other case",
			queries: []structs.NamedQuery{resultTypeQuery("Asc", "CheckedFile", "id fileSize"), resultTypeQuery("Desc", "CheckedFile", "id filesize")},
			want:    errs.ErrResultTypeReturns,
			message: `named query "Desc": query: queries that share a -- ResultType must have the same -- Returns: CheckedFile has "id filesize" here and "id fileSize" in named query "Asc"`,
		},
		{
			name:    "other order",
			queries: []structs.NamedQuery{resultTypeQuery("Asc", "CheckedFile", "id checked"), resultTypeQuery("Desc", "CheckedFile", "checked id")},
			want:    errs.ErrResultTypeReturns,
			message: `named query "Desc": query: queries that share a -- ResultType must have the same -- Returns: CheckedFile has "checked id" here and "id checked" in named query "Asc"`,
		},
		{
			name:    "other spelling of a field",
			queries: []structs.NamedQuery{resultTypeQuery("Asc", "CheckedFile", "added_at"), resultTypeQuery("Desc", "CheckedFile", "AddedAt")},
			want:    errs.ErrResultTypeReturns,
			message: `named query "Desc": query: queries that share a -- ResultType must have the same -- Returns: CheckedFile has "AddedAt" here and "added_at" in named query "Asc"`,
		},
		{
			name:    "separators of a table",
			queries: []structs.NamedQuery{resultTypeQuery("Find", "Playlist_files", "id_file")},
			want:    errs.ErrResultTypeConflict,
			message: `named query "Find": ` + conflict + `Playlist_files resembles table "playlist_files", whose Go name is PlaylistFiles`,
		},
		{
			name:    "case of a table",
			queries: []structs.NamedQuery{resultTypeQuery("Find", "Playlistfiles", "id_file")},
			want:    errs.ErrResultTypeConflict,
			message: `named query "Find": ` + conflict + `Playlistfiles resembles table "playlist_files", whose Go name is PlaylistFiles`,
		},
		{
			name:    "raw name of a table",
			queries: []structs.NamedQuery{resultTypeQuery("Find", "HTTPLogs", "id")},
			want:    errs.ErrResultTypeConflict,
			message: `named query "Find": ` + conflict + `HTTPLogs resembles table "HTTPLogs", whose Go name is HttpLogs`,
		},
		{
			name:    "entity",
			queries: []structs.NamedQuery{resultTypeQuery("Find", "Entity", "id")},
			want:    errs.ErrResultTypeConflict,
			message: `named query "Find": ` + conflict + `Entity, the type of every table's rows`,
		},
		{
			name:    "keyword",
			queries: []structs.NamedQuery{resultTypeQuery("Find", "type", "id")},
			want:    errs.ErrResultTypeName,
			message: `named query "Find": query: -- ResultType must be an exported Go identifier: "type" is a Go keyword`,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			assertResultTypes(t, "CheckResultTypes", query.CheckResultTypes(tc.queries, resultTypeTables), tc)
		})
	}
}

// TestCheckResultTypesTables checks a ResultType against schemas where the
// name it holds is also reserved for shared types, or belongs to two tables.
func TestCheckResultTypesTables(t *testing.T) {
	t.Parallel()
	if err := query.CheckResultTypes([]structs.NamedQuery{resultTypeQuery("Find", "Entity", "id")}, []string{"entity"}); err != nil {
		t.Errorf("CheckResultTypes = %v, want ResultType Entity to name table entity", err)
	}
	err := query.CheckResultTypes([]structs.NamedQuery{resultTypeQuery("Find", "UserFiles", "id")}, []string{"userFiles", "user_files"})
	const want = `: "userFiles" and "user_files" both become UserFiles`
	if !errors.Is(err, errs.ErrTableNameDuplicate) || !strings.HasSuffix(err.Error(), want) {
		t.Errorf("CheckResultTypes = %v, want ErrTableNameDuplicate ending with %q", err, want)
	}
}

// TestCheckResultTypeColumnsWithoutResultType checks that a table whose Go
// name is empty does not match queries without ResultType.
func TestCheckResultTypeColumnsWithoutResultType(t *testing.T) {
	t.Parallel()
	queries := []structs.NamedQuery{query.ExtractNamedQuery("-- Returns: total\nSELECT COUNT(*) AS total FROM files\n", "Count")}
	if err := query.CheckResultTypeColumns(queries, "_", []structs.TableField{{Name: "id"}}); err != nil {
		t.Errorf("CheckResultTypeColumns = %v, want nil", err)
	}
}

func TestCheckResultTypeColumns(t *testing.T) {
	t.Parallel()
	columns := []structs.TableField{{Name: "id"}, {Name: "name"}, {Name: "added_at"}}
	for _, tc := range []resultTypesCase{
		{name: "every column", queries: []structs.NamedQuery{resultTypeQuery("Find", "Files", "name id added_at")}},
		{name: "some columns", queries: []structs.NamedQuery{resultTypeQuery("Find", "Files", "added_at")}},
		{name: "other types", queries: []structs.NamedQuery{
			resultTypeQuery("Shared", "CheckedFile", "id checked"),
			resultTypeQuery("Other", "PlaylistFiles", "id_file"),
			query.ExtractNamedQuery("-- Returns: total\nSELECT COUNT(*) AS total FROM files\n", "Count"),
		}},
		{
			name:    "computed column",
			queries: []structs.NamedQuery{resultTypeQuery("Find", "Files", "id"), resultTypeQuery("FindChecked", "Files", "id checked")},
			want:    errs.ErrResultTypeColumn,
			message: `named query "FindChecked": query: -- Returns name is not a column of the -- ResultType table: "checked" is not in table "files"`,
		},
		{
			name:    "field name of a column",
			queries: []structs.NamedQuery{resultTypeQuery("Find", "Files", "AddedAt")},
			want:    errs.ErrResultTypeColumn,
			message: `named query "Find": query: -- Returns name is not a column of the -- ResultType table: "AddedAt" is not in table "files"`,
		},
		{
			name:    "other case in mode one",
			queries: []structs.NamedQuery{query.ExtractNamedQuery("-- Returns: ID\n-- ResultMode: one\n-- ResultType: Files\nSELECT ID FROM files LIMIT 1\n", "Find")},
			want:    errs.ErrResultTypeColumn,
			message: `named query "Find": query: -- Returns name is not a column of the -- ResultType table: "ID" is not in table "files"`,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			assertResultTypes(t, "CheckResultTypeColumns", query.CheckResultTypeColumns(tc.queries, "files", columns), tc)
		})
	}
}
