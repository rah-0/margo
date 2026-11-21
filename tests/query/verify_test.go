package query_test

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/rah-0/margo/errs"
	"github.com/rah-0/margo/query"
	"github.com/rah-0/margo/structs"
	testerrs "github.com/rah-0/margo/tests/errs"
	"github.com/rah-0/margo/util"
)

type verifyErrorCase struct {
	name        string
	contents    []string         // query files, named Q0, Q1, ... in order
	prepareErrs map[string]error // prepare failures by SQL
	numInputs   map[string]int   // placeholder counts by SQL; default util.CountPlaceholders
	columns     map[string]int   // result columns by probe; other probes fail
	rejects     map[string]any   // by probe, an argument that fails it
	beginErr    error
	want        error  // sentinel, or nil when Verify passes
	cause       error  // driver error the result wraps
	detail      string // text the error must hold
	prepared    int    // prepare calls
	queried     int    // probe queries
}

// verifyServer answers the calls query.Verify makes through verifyConnector
// and records them as events.
type verifyServer struct {
	prepareContext bool             // connections implement driver.ConnPrepareContext
	prepareErrs    map[string]error // prepare failures by SQL
	numInputs      map[string]int   // placeholder counts by SQL; default util.CountPlaceholders
	columns        map[string]int   // result columns by probe; other probes fail
	rejects        map[string]any   // by probe, an argument that fails it
	beginErr       error
	afterPrepare   func() // runs inside each prepare call

	mu       sync.Mutex
	events   []string
	connects int
}

func (s *verifyServer) record(format string, args ...any) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.events = append(s.events, fmt.Sprintf(format, args...))
}

func (s *verifyServer) recorded() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.events)
}

func (s *verifyServer) connections() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.connects
}

func (s *verifyServer) count(prefix string) int {
	n := 0
	for _, event := range s.recorded() {
		if strings.HasPrefix(event, prefix) {
			n++
		}
	}
	return n
}

type verifyConnector struct{ server *verifyServer }

func (c verifyConnector) Connect(context.Context) (driver.Conn, error) {
	c.server.mu.Lock()
	c.server.connects++
	c.server.mu.Unlock()
	conn := &verifyConn{server: c.server}
	if c.server.prepareContext {
		return &verifyContextConn{verifyConn: conn}, nil
	}
	return conn, nil
}

func (verifyConnector) Driver() driver.Driver { return verifyDriver{} }

type verifyDriver struct{}

func (verifyDriver) Open(string) (driver.Conn, error) { return nil, testerrs.ErrConnectorRequired }

type verifyConn struct{ server *verifyServer }

func (c *verifyConn) Prepare(query string) (driver.Stmt, error) { return c.prepare("prepare", query) }
func (*verifyConn) Close() error                                { return nil }
func (*verifyConn) Begin() (driver.Tx, error)                   { return nil, testerrs.ErrUnexpectedTransaction }

func (c *verifyConn) prepare(kind, query string) (driver.Stmt, error) {
	s := c.server
	s.record("%s %q", kind, query)
	if s.afterPrepare != nil {
		s.afterPrepare()
	}
	if err := s.prepareErrs[query]; err != nil {
		s.record("rejected")
		return nil, err
	}
	n, ok := s.numInputs[query]
	if !ok {
		n = util.CountPlaceholders(query)
	}
	return &verifyStmt{server: s, placeholders: n}, nil
}

func (c *verifyConn) BeginTx(_ context.Context, opts driver.TxOptions) (driver.Tx, error) {
	if !opts.ReadOnly {
		return nil, testerrs.ErrUnexpectedTransaction
	}
	c.server.record("begin read-only")
	if c.server.beginErr != nil {
		return nil, c.server.beginErr
	}
	return verifyTx{server: c.server}, nil
}

func (c *verifyConn) QueryContext(_ context.Context, query string, args []driver.NamedValue) (driver.Rows, error) {
	values := make([]any, len(args))
	for i, arg := range args {
		values[i] = arg.Value
	}
	c.server.record("query %q %#v", query, values)
	n, ok := c.server.columns[query]
	if !ok {
		return nil, testerrs.ErrSchemaUnavailable
	}
	if bad, ok := c.server.rejects[query]; ok && slices.Contains(values, bad) {
		return nil, testerrs.ErrSchemaUnavailable
	}
	return &verifyRows{columns: n}, nil
}

// verifyContextConn adds PrepareContext, which Verify prefers to Prepare.
type verifyContextConn struct{ *verifyConn }

func (c *verifyContextConn) PrepareContext(_ context.Context, query string) (driver.Stmt, error) {
	return c.prepare("prepare context", query)
}

type verifyStmt struct {
	server       *verifyServer
	placeholders int
}

func (s *verifyStmt) Close() error  { s.server.record("close"); return nil }
func (s *verifyStmt) NumInput() int { return s.placeholders }
func (*verifyStmt) Exec([]driver.Value) (driver.Result, error) {
	return nil, testerrs.ErrUnexpectedPrepare
}
func (*verifyStmt) Query([]driver.Value) (driver.Rows, error) {
	return nil, testerrs.ErrUnexpectedPrepare
}

type verifyTx struct{ server *verifyServer }

func (verifyTx) Commit() error     { return testerrs.ErrUnexpectedTransaction }
func (t verifyTx) Rollback() error { t.server.record("rollback"); return nil }

type verifyRows struct{ columns int }

func (r *verifyRows) Columns() []string {
	names := make([]string, r.columns)
	for i := range names {
		names[i] = fmt.Sprintf("c%d", i)
	}
	return names
}
func (*verifyRows) Close() error              { return nil }
func (*verifyRows) Next([]driver.Value) error { return io.EOF }

func verifyPool(t *testing.T, server *verifyServer) *sql.DB {
	t.Helper()
	pool := sql.OpenDB(verifyConnector{server: server})
	t.Cleanup(func() { _ = pool.Close() })
	return pool
}

// verifyQueries parses contents as query.Load does, naming them Q0, Q1, ...
func verifyQueries(t *testing.T, contents ...string) []structs.NamedQuery {
	t.Helper()
	queries := make([]structs.NamedQuery, len(contents))
	for i, content := range contents {
		queries[i] = query.ExtractNamedQuery(content, fmt.Sprintf("Q%d", i))
		if err := query.CheckNamedQuery(queries[i]); err != nil {
			t.Fatalf("invalid test query %d: %v", i, err)
		}
	}
	return queries
}

// The probes Verify runs, as its documentation describes them.
func parenthesizedProbe(sql string) string { return "(" + sql + "\n) LIMIT 0" }
func derivedProbe(sql string) string {
	return "SELECT * FROM (" + sql + "\n) AS margo_returns LIMIT 0"
}

func prepareEvent(sql string) string { return fmt.Sprintf("prepare %q", sql) }
func probeEvents(probe string, args ...any) []string {
	if args == nil {
		args = []any{}
	}
	return []string{"begin read-only", fmt.Sprintf("query %q %#v", probe, args), "rollback"}
}

func TestVerifyChecksEveryQuery(t *testing.T) {
	t.Parallel()
	const (
		many    = "SELECT a, b FROM t WHERE c = ? AND d = ?"
		one     = "SELECT a FROM t;"
		exec    = "UPDATE t SET a = ?"
		rows    = "INSERT INTO t (a, b) VALUES (?, ?)"
		cte     = "WITH w AS (SELECT a FROM t) SELECT a FROM w"
		limited = "SELECT a FROM t LIMIT ?"
		locking = "SELECT a FROM t WHERE a = ? FOR UPDATE"
	)
	server := &verifyServer{
		columns: map[string]int{
			parenthesizedProbe(many):              2,
			parenthesizedProbe("SELECT a FROM t"): 1,
			derivedProbe(cte):                     1,
			parenthesizedProbe(limited):           1,
		},
		rejects: map[string]any{parenthesizedProbe(limited): nil},
	}
	queries := verifyQueries(t,
		"-- Returns: a b\n"+many,
		"-- MapAs: t\n-- Returns: a\n-- ResultMode: one\n"+one,
		"-- ResultMode: exec\n"+exec,
		"-- ResultMode: exec\n-- Rows: a b\n"+rows,
		"-- Returns: a\n"+cte,
		"-- Returns: a\n"+limited,
		// Every attempt fails, so a wrong count passes.
		"-- Returns: a b c\n-- ResultMode: one\n"+locking,
	)
	if err := query.Verify(t.Context(), verifyPool(t, server), queries); err != nil {
		t.Fatalf("Verify() = %v", err)
	}

	var want []string
	want = append(want, prepareEvent(many), "close")
	// NULL arguments come first, and a probe they pass runs once.
	want = append(want, probeEvents(parenthesizedProbe(many), nil, nil)...)
	want = append(want, prepareEvent(one), "close")
	want = append(want, probeEvents(parenthesizedProbe("SELECT a FROM t"))...)
	want = append(want, prepareEvent(exec), "close")
	want = append(want, prepareEvent(rows), "close")
	want = append(want, prepareEvent(cte), "close")
	want = append(want, probeEvents(parenthesizedProbe(cte))...)
	want = append(want, probeEvents(derivedProbe(cte))...)
	// LIMIT ? fails with NULL, so the probe runs again with int64(0).
	want = append(want, prepareEvent(limited), "close")
	want = append(want, probeEvents(parenthesizedProbe(limited), nil)...)
	want = append(want, probeEvents(parenthesizedProbe(limited), int64(0))...)
	// Each form runs with NULL, then with int64(0), each in its own transaction.
	want = append(want, prepareEvent(locking), "close")
	want = append(want, probeEvents(parenthesizedProbe(locking), nil)...)
	want = append(want, probeEvents(parenthesizedProbe(locking), int64(0))...)
	want = append(want, probeEvents(derivedProbe(locking), nil)...)
	want = append(want, probeEvents(derivedProbe(locking), int64(0))...)
	if got := server.recorded(); !slices.Equal(got, want) {
		t.Fatalf("events:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	if got := server.connections(); got != 1 {
		t.Fatalf("Verify opened %d connections, want 1", got)
	}
}

func TestVerifyPrefersPrepareContext(t *testing.T) {
	t.Parallel()
	server := &verifyServer{prepareContext: true}
	queries := verifyQueries(t, "-- ResultMode: exec\nDELETE FROM t")
	if err := query.Verify(t.Context(), verifyPool(t, server), queries); err != nil {
		t.Fatalf("Verify() = %v", err)
	}
	want := []string{fmt.Sprintf("prepare context %q", "DELETE FROM t"), "close"}
	if got := server.recorded(); !slices.Equal(got, want) {
		t.Fatalf("events = %q, want %q", got, want)
	}
}

func TestVerifyErrors(t *testing.T) {
	t.Parallel()
	const (
		pair     = "SELECT a, b FROM t"
		filtered = "SELECT a FROM t WHERE a = ?"
		quoted   = "SELECT a FROM t WHERE a = '?'"
		exec     = "UPDATE t SET a = ? /*!100100 , b = ? */"
		rows     = "INSERT INTO t (a) VALUES (?)"
		agreeing = "SELECT a FROM t WHERE a = ? AND b = '?'"
		// Cases fail these through rejects as MariaDB does: LIMIT ? with NULL,
		// and a comparison with id, a UUID column, with int64(0).
		limited    = "SELECT a FROM t LIMIT ?"
		byUUID     = "SELECT a, b FROM t WHERE id = ?"
		limitedCTE = "WITH w AS (SELECT a FROM t) SELECT a FROM w LIMIT ?"
	)
	for _, tc := range []verifyErrorCase{
		{
			name:        "prepare failure",
			contents:    []string{"-- Returns: a\nSELEC a FROM t"},
			prepareErrs: map[string]error{"SELEC a FROM t": testerrs.ErrSchemaUnavailable},
			want:        errs.ErrQueryPrepare,
			cause:       testerrs.ErrSchemaUnavailable,
			detail:      `named query "Q0": ` + errs.ErrQueryPrepare.Error(),
			prepared:    1,
		},
		{
			name:        "exec prepare failure",
			contents:    []string{"-- ResultMode: exec\nDELETE FROM missing"},
			prepareErrs: map[string]error{"DELETE FROM missing": testerrs.ErrSchemaUnavailable},
			want:        errs.ErrQueryPrepare,
			cause:       testerrs.ErrSchemaUnavailable,
			prepared:    1,
		},
		{
			name:     "Returns too short",
			contents: []string{"-- Returns: a\n" + pair},
			columns:  map[string]int{parenthesizedProbe(pair): 2},
			want:     errs.ErrReturnsCount,
			detail:   `named query "Q0": ` + errs.ErrReturnsCount.Error() + ": 1 names for 2 result columns",
			prepared: 1,
			queried:  1,
		},
		{
			name:     "Returns too long",
			contents: []string{"-- Returns: a b c\n-- ResultMode: one\n" + pair},
			columns:  map[string]int{parenthesizedProbe(pair): 2},
			want:     errs.ErrReturnsCount,
			detail:   "3 names for 2 result columns",
			prepared: 1,
			queried:  1,
		},
		{
			name:     "derived probe counts",
			contents: []string{"-- Returns: a b\nWITH w AS (SELECT a FROM t) SELECT a FROM w"},
			columns:  map[string]int{derivedProbe("WITH w AS (SELECT a FROM t) SELECT a FROM w"): 1},
			want:     errs.ErrReturnsCount,
			detail:   "2 names for 1 result columns",
			prepared: 1,
			queried:  2,
		},
		{
			name:     "probes fail",
			contents: []string{"-- Returns: a\n" + pair + " FOR UPDATE"},
			prepared: 1,
			queried:  2,
		},
		{
			name:     "probes fail with either argument",
			contents: []string{"-- Returns: a\n" + filtered + " FOR UPDATE"},
			prepared: 1,
			queried:  4,
		},
		{
			name:     "NULL argument fails",
			contents: []string{"-- Params: limit\n-- Returns: a b\n" + limited},
			columns:  map[string]int{parenthesizedProbe(limited): 1},
			rejects:  map[string]any{parenthesizedProbe(limited): nil},
			want:     errs.ErrReturnsCount,
			detail:   "2 names for 1 result columns",
			prepared: 1,
			queried:  2,
		},
		{
			name:     "zero argument fails",
			contents: []string{"-- Params: id\n-- Returns: a\n-- ResultMode: one\n" + byUUID},
			columns:  map[string]int{parenthesizedProbe(byUUID): 2},
			rejects:  map[string]any{parenthesizedProbe(byUUID): int64(0)},
			want:     errs.ErrReturnsCount,
			detail:   "1 names for 2 result columns",
			prepared: 1,
			queried:  1,
		},
		{
			name:     "derived probe with NULL argument fails",
			contents: []string{"-- Params: limit\n-- Returns: a b\n" + limitedCTE},
			columns:  map[string]int{derivedProbe(limitedCTE): 1},
			rejects:  map[string]any{derivedProbe(limitedCTE): nil},
			want:     errs.ErrReturnsCount,
			detail:   "2 names for 1 result columns",
			prepared: 1,
			queried:  4,
		},
		{
			name:      "negative placeholder count",
			contents:  []string{"-- Returns: a\n" + pair},
			numInputs: map[string]int{pair: -1},
			columns:   map[string]int{parenthesizedProbe(pair): 2},
			prepared:  1,
		},
		{
			name:      "database counts fewer placeholders",
			contents:  []string{"-- Returns: a\n" + filtered, "-- Returns: a\n" + pair},
			numInputs: map[string]int{filtered: 0},
			columns:   map[string]int{parenthesizedProbe(filtered): 1},
			want:      errs.ErrQueryPlaceholders,
			detail:    `named query "Q0": ` + errs.ErrQueryPlaceholders.Error() + ": MarGO counts 1, the database 0",
			prepared:  1,
		},
		{
			name:      "database counts more placeholders",
			contents:  []string{"-- Returns: a\n-- ResultMode: one\n" + quoted},
			numInputs: map[string]int{quoted: 1},
			columns:   map[string]int{parenthesizedProbe(quoted): 1},
			want:      errs.ErrQueryPlaceholders,
			detail:    "MarGO counts 0, the database 1",
			prepared:  1,
		},
		{
			name:      "exec placeholder count",
			contents:  []string{"-- ResultMode: exec\n" + exec},
			numInputs: map[string]int{exec: 1},
			want:      errs.ErrQueryPlaceholders,
			detail:    "MarGO counts 2, the database 1",
			prepared:  1,
		},
		{
			name:      "Rows placeholder count",
			contents:  []string{"-- ResultMode: exec\n-- Rows: a\n" + rows},
			numInputs: map[string]int{rows: 2},
			want:      errs.ErrQueryPlaceholders,
			detail:    "MarGO counts 1, the database 2",
			prepared:  1,
		},
		{
			name:      "placeholder counts agree",
			contents:  []string{"-- Returns: a\n" + agreeing + " # ?"},
			numInputs: map[string]int{agreeing: 1},
			columns:   map[string]int{parenthesizedProbe(agreeing): 1},
			prepared:  1,
			queried:   1,
		},
		{
			name:      "negative placeholder count skips the placeholder check",
			contents:  []string{"-- Returns: a\n" + filtered},
			numInputs: map[string]int{filtered: -1},
			columns:   map[string]int{parenthesizedProbe(filtered): 1},
			prepared:  1,
		},
		{
			name:        "first failure wins",
			contents:    []string{"-- Returns: a\n" + pair, "-- Returns: a\nSELEC a FROM t"},
			prepareErrs: map[string]error{"SELEC a FROM t": testerrs.ErrSchemaUnavailable},
			columns:     map[string]int{parenthesizedProbe(pair): 2},
			want:        errs.ErrReturnsCount,
			detail:      `named query "Q0"`,
			prepared:    1,
			queried:     1,
		},
		{
			name:     "transaction failure",
			contents: []string{"-- Returns: a\n" + pair},
			beginErr: testerrs.ErrUnexpectedTransaction,
			cause:    testerrs.ErrUnexpectedTransaction,
			detail:   `named query "Q0": begin read-only transaction`,
			prepared: 1,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			server := &verifyServer{prepareErrs: tc.prepareErrs, numInputs: tc.numInputs, columns: tc.columns, rejects: tc.rejects, beginErr: tc.beginErr}
			err := query.Verify(t.Context(), verifyPool(t, server), verifyQueries(t, tc.contents...))
			if tc.want == nil && tc.cause == nil {
				if err != nil {
					t.Fatalf("Verify() = %v, want nil", err)
				}
			} else {
				if tc.want != nil && !errors.Is(err, tc.want) {
					t.Fatalf("Verify() = %v, want %v", err, tc.want)
				}
				if tc.want == nil && errors.Is(err, errs.ErrQueryPrepare) {
					t.Fatalf("Verify() = %v, want no prepare failure", err)
				}
				if tc.cause != nil && !errors.Is(err, tc.cause) {
					t.Fatalf("Verify() = %v, want cause %v", err, tc.cause)
				}
				if !strings.Contains(err.Error(), tc.detail) {
					t.Fatalf("Verify() = %q, want detail %q", err, tc.detail)
				}
			}
			if got := server.count("prepare"); got != tc.prepared {
				t.Errorf("prepared %d queries, want %d", got, tc.prepared)
			}
			if closed, prepared := server.count("close"), server.count("prepare")-server.count("rejected"); closed != prepared {
				t.Errorf("closed %d of %d prepared statements", closed, prepared)
			}
			if got := server.count("query"); got != tc.queried {
				t.Errorf("ran %d probes, want %d", got, tc.queried)
			}
			if begun, rolledBack := server.count("begin"), server.count("rollback"); tc.beginErr == nil && begun != rolledBack {
				t.Errorf("began %d read-only transactions, rolled back %d", begun, rolledBack)
			}
		})
	}
}

func TestVerifyPlaceholdersBeforeProbe(t *testing.T) {
	t.Parallel()
	const statement = "SELECT a FROM t WHERE a = ?"
	server := &verifyServer{
		numInputs: map[string]int{statement: 2},
		columns:   map[string]int{parenthesizedProbe(statement): 1},
	}
	err := query.Verify(t.Context(), verifyPool(t, server), verifyQueries(t, "-- Returns: a\n"+statement))
	want := `named query "Q0": ` + errs.ErrQueryPlaceholders.Error() + ": MarGO counts 1, the database 2"
	if !errors.Is(err, errs.ErrQueryPlaceholders) || err.Error() != want {
		t.Fatalf("Verify() = %v, want %q", err, want)
	}
	if events := []string{prepareEvent(statement), "close"}; !slices.Equal(server.recorded(), events) {
		t.Fatalf("events = %q, want %q", server.recorded(), events)
	}
}

func TestVerifyCancellation(t *testing.T) {
	t.Parallel()
	t.Run("before connection", func(t *testing.T) {
		t.Parallel()
		ctx, cancel := context.WithCancel(t.Context())
		cancel()
		server := &verifyServer{}
		err := query.Verify(ctx, verifyPool(t, server), verifyQueries(t, "-- ResultMode: exec\nDELETE FROM t"))
		if got := server.connections(); !errors.Is(err, context.Canceled) || got != 0 {
			t.Fatalf("Verify() = %v after %d connections, want cancellation without a connection", err, got)
		}
	})
	t.Run("between queries", func(t *testing.T) {
		t.Parallel()
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		server := &verifyServer{afterPrepare: cancel}
		err := query.Verify(ctx, verifyPool(t, server), verifyQueries(t, "-- ResultMode: exec\nDELETE FROM t", "-- ResultMode: exec\nDELETE FROM u"))
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("Verify() = %v, want context.Canceled", err)
		}
		if want := []string{prepareEvent("DELETE FROM t"), "close"}; !slices.Equal(server.recorded(), want) {
			t.Fatalf("events = %q, want %q", server.recorded(), want)
		}
	})
	t.Run("during prepare", func(t *testing.T) {
		t.Parallel()
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		server := &verifyServer{afterPrepare: cancel, prepareErrs: map[string]error{"DELETE FROM t": context.Canceled}}
		err := query.Verify(ctx, verifyPool(t, server), verifyQueries(t, "-- ResultMode: exec\nDELETE FROM t"))
		if !errors.Is(err, context.Canceled) || errors.Is(err, errs.ErrQueryPrepare) {
			t.Fatalf("Verify() = %v, want cancellation, not a prepare failure", err)
		}
	})
}

func TestVerifyWithoutQueries(t *testing.T) {
	t.Parallel()
	for _, queries := range [][]structs.NamedQuery{nil, {}} {
		if err := query.Verify(t.Context(), nil, queries); err != nil {
			t.Fatalf("Verify(%v) = %v, want nil without a database", queries, err)
		}
	}
}
