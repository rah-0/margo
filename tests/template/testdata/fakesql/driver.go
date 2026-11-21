// Package fakesql is a database/sql driver that records the calls generated
// code makes. It stores nothing: an exec affects one row per argument and
// reports its exec number as LastInsertId.
package fakesql

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
)

// Event kinds.
const (
	EventPrepare  = "prepare"
	EventExec     = "exec"
	EventClose    = "close"
	EventBegin    = "begin"
	EventCommit   = "commit"
	EventRollback = "rollback"
)

var (
	// ErrConnectorOnly reports a pool opened by driver name instead of Open.
	ErrConnectorOnly = errors.New("fakesql: open pools with Open")
	// ErrQueryUnsupported reports a statement read, which generated writes never do.
	ErrQueryUnsupported = errors.New("fakesql: queries are not supported")
)

// Event is one recorded driver call.
type Event struct {
	Kind  string
	Query string // statement of a prepare, exec, or close
	Args  []any  // arguments of an exec
}

// String formats e with its placeholder or argument count, such as "prepare(4)".
func (e Event) String() string {
	switch e.Kind {
	case EventPrepare, EventClose:
		return fmt.Sprintf("%s(%d)", e.Kind, strings.Count(e.Query, "?"))
	case EventExec:
		return fmt.Sprintf("%s(%d)", e.Kind, len(e.Args))
	default:
		return e.Kind
	}
}

// Recorder records the calls of the pools opened with it and can fail an exec.
type Recorder struct {
	mu      sync.Mutex
	events  []Event
	execs   int
	failAt  int
	failErr error
}

// Open returns a pool whose connections record into r.
func Open(r *Recorder) *sql.DB {
	return sql.OpenDB(connector{recorder: r})
}

// Events returns the calls recorded since the last Reset.
func (r *Recorder) Events() []Event {
	r.mu.Lock()
	defer r.mu.Unlock()
	return slices.Clone(r.events)
}

// Reset forgets the recorded calls, restarts exec numbering, and cancels a
// pending failure.
func (r *Recorder) Reset() {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.events, r.execs, r.failAt, r.failErr = nil, 0, 0, nil
}

// FailExec makes the nth exec from now return err.
func (r *Recorder) FailExec(n int, err error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.failAt, r.failErr = r.execs+n, err
}

// record appends e. For an exec it returns the exec number and the error the
// exec must report.
func (r *Recorder) record(e Event) (int, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.events = append(r.events, e)
	if e.Kind != EventExec {
		return 0, nil
	}
	r.execs++
	if r.execs == r.failAt {
		return r.execs, r.failErr
	}
	return r.execs, nil
}

type connector struct {
	recorder *Recorder
}

func (c connector) Connect(context.Context) (driver.Conn, error) {
	return conn{recorder: c.recorder}, nil
}

func (connector) Driver() driver.Driver { return fakeDriver{} }

type fakeDriver struct{}

func (fakeDriver) Open(string) (driver.Conn, error) { return nil, ErrConnectorOnly }

type conn struct {
	recorder *Recorder
}

func (c conn) Prepare(query string) (driver.Stmt, error) {
	_, err := c.recorder.record(Event{Kind: EventPrepare, Query: query})
	return stmt{recorder: c.recorder, query: query}, err
}

func (conn) Close() error { return nil }

func (c conn) Begin() (driver.Tx, error) {
	_, err := c.recorder.record(Event{Kind: EventBegin})
	return tx{recorder: c.recorder}, err
}

type stmt struct {
	recorder *Recorder
	query    string
}

func (s stmt) Close() error {
	_, err := s.recorder.record(Event{Kind: EventClose, Query: s.query})
	return err
}

func (s stmt) NumInput() int { return strings.Count(s.query, "?") }

func (s stmt) Exec(args []driver.Value) (driver.Result, error) {
	values := make([]any, 0, len(args))
	for _, arg := range args {
		values = append(values, arg)
	}
	n, err := s.recorder.record(Event{Kind: EventExec, Query: s.query, Args: values})
	if err != nil {
		return nil, err
	}
	return result{lastInsertID: int64(n), rowsAffected: int64(len(args))}, nil
}

func (stmt) Query([]driver.Value) (driver.Rows, error) { return nil, ErrQueryUnsupported }

type tx struct {
	recorder *Recorder
}

func (t tx) Commit() error {
	_, err := t.recorder.record(Event{Kind: EventCommit})
	return err
}

func (t tx) Rollback() error {
	_, err := t.recorder.record(Event{Kind: EventRollback})
	return err
}

type result struct {
	lastInsertID int64
	rowsAffected int64
}

func (r result) LastInsertId() (int64, error) { return r.lastInsertID, nil }

func (r result) RowsAffected() (int64, error) { return r.rowsAffected, nil }
