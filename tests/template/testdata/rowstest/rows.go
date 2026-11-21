// Package rowstest checks the generated functions of one -- Rows query
// against fakesql: the statement they run, and transactions.
package rowstest

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"slices"
	"sync"
	"testing"

	"example.com/margo-template-test/output/errs"
	"example.com/margo-template-test/output/fakesql"
)

// ErrInjected is the exec failure the checks inject.
var ErrInjected = errors.New("rowstest: injected exec failure")

// Target adapts the generated functions of one rows query.
type Target[R any] struct {
	Row              func(i int) R     // the i-th input row
	Args             func(i int) []any // the values row i binds, in placeholder order
	SetDB            func(*sql.DB) error
	CachedStatements func() int // len(stmtCache) of the generated package
	Exec             func(rows []R) (sql.Result, error)
	ExecCtx          func(ctx context.Context, rows []R) (sql.Result, error)
	ExecTx           func(tx *sql.Tx, rows []R) (sql.Result, error)
	ExecCtxTx        func(ctx context.Context, tx *sql.Tx, rows []R) (sql.Result, error)
}

// Run checks the generated functions. Its subtests share the generated
// package's pool, so they run one at a time.
func (target Target[R]) Run(t *testing.T) {
	t.Run("one statement in input order", target.checkStatement)
	t.Run("statements not cached", target.checkNotCached)
	t.Run("failure", target.checkFailure)
	t.Run("nil row", target.checkNilRow)
	t.Run("caller transaction", target.checkCallerTransaction)
	t.Run("empty input", target.checkEmpty)
	t.Run("database not initialized", target.checkNotInitialized)
	t.Run("concurrent calls", target.checkConcurrent)
}

// open points the generated package at a new recording pool.
func (target Target[R]) open(t *testing.T) (*sql.DB, *fakesql.Recorder) {
	t.Helper()
	recorder := &fakesql.Recorder{}
	pool := fakesql.Open(recorder)
	if err := target.SetDB(pool); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := pool.Close(); err != nil {
			t.Error(err)
		}
	})
	return pool, recorder
}

func (target Target[R]) rows(n int) []R {
	rows := make([]R, n)
	for i := range rows {
		rows[i] = target.Row(i)
	}
	return rows
}

func (target Target[R]) width() int { return len(target.Args(0)) }

// variants returns the four generated functions bound to ctx and tx.
func (target Target[R]) variants(ctx context.Context, tx *sql.Tx) []func([]R) (sql.Result, error) {
	return []func([]R) (sql.Result, error){
		target.Exec,
		func(rows []R) (sql.Result, error) { return target.ExecCtx(ctx, rows) },
		func(rows []R) (sql.Result, error) { return target.ExecTx(tx, rows) },
		func(rows []R) (sql.Result, error) { return target.ExecCtxTx(ctx, tx, rows) },
	}
}

func (target Target[R]) checkStatement(t *testing.T) {
	_, recorder := target.open(t)
	const n = 5
	width := target.width()
	res, err := target.Exec(target.rows(n))
	if err != nil {
		t.Fatal(err)
	}

	all := fmt.Sprintf("(%d)", n*width)
	want := []string{"prepare" + all, "exec" + all, "close" + all}
	events := recorder.Events()
	if got := describe(events); !slices.Equal(got, want) {
		t.Fatalf("driver calls = %v, want %v", got, want)
	}
	var expected []any
	for i := range n {
		expected = append(expected, target.Args(i)...)
	}
	if !slices.Equal(events[1].Args, expected) {
		t.Fatalf("statement bound %v, want the rows' values in input order %v", events[1].Args, expected)
	}
	if affected, err := res.RowsAffected(); err != nil || affected != int64(n*width) {
		t.Fatalf("RowsAffected = %d, %v; want %d", affected, err, n*width)
	}
	if id, err := res.LastInsertId(); err != nil || id != 1 {
		t.Fatalf("LastInsertId = %d, %v; want 1", id, err)
	}
}

func (target Target[R]) checkNotCached(t *testing.T) {
	_, recorder := target.open(t)
	for _, n := range []int{1, 2, 7, 2} {
		if _, err := target.ExecCtx(t.Context(), target.rows(n)); err != nil {
			t.Fatal(err)
		}
	}
	if got := target.CachedStatements(); got != 0 {
		t.Fatalf("stmtCache holds %d statements, want none", got)
	}
	unclosed := make(map[string]int) // statement → prepares minus closes
	for _, event := range recorder.Events() {
		switch event.Kind {
		case fakesql.EventPrepare:
			unclosed[event.Query]++
		case fakesql.EventClose:
			unclosed[event.Query]--
		}
	}
	for query, n := range unclosed {
		if n != 0 {
			t.Errorf("statement %q left %d driver statements open", query, n)
		}
	}
}

func (target Target[R]) checkFailure(t *testing.T) {
	_, recorder := target.open(t)
	recorder.FailExec(1, ErrInjected)
	if res, err := target.Exec(target.rows(3)); res != nil || !errors.Is(err, ErrInjected) {
		t.Fatalf("Exec = %v, %v; want no result and the injected error", res, err)
	}
	assertNoTransaction(t, recorder)
}

func (target Target[R]) checkNilRow(t *testing.T) {
	_, recorder := target.open(t)
	rows := target.rows(3)
	var zero R
	rows[1] = zero
	func() {
		defer func() {
			if recover() == nil {
				t.Error("a nil row did not panic")
			}
		}()
		_, _ = target.Exec(rows)
	}()
	if events := recorder.Events(); len(events) != 0 {
		t.Fatalf("a nil row reached the driver: %v", describe(events))
	}
}

func (target Target[R]) checkCallerTransaction(t *testing.T) {
	pool, recorder := target.open(t)
	tx, err := pool.BeginTx(t.Context(), nil)
	if err != nil {
		t.Fatal(err)
	}
	recorder.Reset()
	if _, err := target.ExecTx(tx, target.rows(3)); err != nil {
		t.Fatal(err)
	}
	if _, err := target.ExecCtxTx(t.Context(), tx, target.rows(2)); err != nil {
		t.Fatal(err)
	}
	recorder.FailExec(1, ErrInjected)
	if res, err := target.ExecCtxTx(t.Context(), tx, target.rows(3)); res != nil || !errors.Is(err, ErrInjected) {
		t.Fatalf("ExecCtxTx = %v, %v; want the injected error", res, err)
	}
	assertNoTransaction(t, recorder)
	if err := tx.Rollback(); err != nil {
		t.Fatal(err)
	}
}

// assertNoTransaction fails when generated code began or ended a transaction.
func assertNoTransaction(t *testing.T, recorder *fakesql.Recorder) {
	t.Helper()
	for _, event := range recorder.Events() {
		switch event.Kind {
		case fakesql.EventBegin, fakesql.EventCommit, fakesql.EventRollback:
			t.Fatalf("generated code called %s", event.Kind)
		}
	}
}

func (target Target[R]) checkEmpty(t *testing.T) {
	_, recorder := target.open(t)
	for _, rows := range [][]R{nil, {}} {
		for _, call := range target.variants(t.Context(), nil) {
			assertEmptyResult(t, call, rows)
		}
	}
	if events := recorder.Events(); len(events) != 0 {
		t.Fatalf("empty input called the driver: %v", describe(events))
	}
}

func assertEmptyResult[R any](t *testing.T, call func([]R) (sql.Result, error), rows []R) {
	t.Helper()
	res, err := call(rows)
	if err != nil || res == nil {
		t.Fatalf("empty input = %v, %v; want an empty result", res, err)
	}
	affected, err := res.RowsAffected()
	if err != nil || affected != 0 {
		t.Fatalf("empty input RowsAffected = %d, %v", affected, err)
	}
	if id, err := res.LastInsertId(); err != nil || id != 0 {
		t.Fatalf("empty input LastInsertId = %d, %v", id, err)
	}
}

func (target Target[R]) checkNotInitialized(t *testing.T) {
	target.open(t)
	if err := target.SetDB(nil); err != nil {
		t.Fatal(err)
	}
	for _, call := range target.variants(t.Context(), nil) {
		assertEmptyResult(t, call, nil)
		if res, err := call(target.rows(1)); res != nil || !errors.Is(err, errs.ErrDatabaseNotInitialized) {
			t.Fatalf("call without a database = %v, %v; want ErrDatabaseNotInitialized", res, err)
		}
	}
}

func (target Target[R]) checkConcurrent(t *testing.T) {
	target.open(t)
	sizes := []int{1, 2, 3, 7}
	results := make(chan error, 8)
	var wg sync.WaitGroup
	for i := range cap(results) {
		wg.Go(func() {
			_, err := target.ExecCtx(t.Context(), target.rows(sizes[i%len(sizes)]))
			results <- err
		})
	}
	wg.Wait()
	close(results)
	for err := range results {
		if err != nil {
			t.Error(err)
		}
	}
}

func describe(events []fakesql.Event) []string {
	calls := make([]string, 0, len(events))
	for _, event := range events {
		calls = append(calls, event.String())
	}
	return calls
}
