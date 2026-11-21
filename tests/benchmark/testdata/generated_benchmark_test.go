//go:build margo_generated_benchmark

package MargoTest_test

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/uptrace/bun"
	"github.com/uptrace/bun/dialect/mysqldialect"
	gormysql "gorm.io/driver/mysql"
	"gorm.io/gorm"

	_ "github.com/go-sql-driver/mysql"

	generated "github.com/rah-0/margo/tests/benchmark/generatedtest/MargoTest"
	margoalpha "github.com/rah-0/margo/tests/benchmark/generatedtest/MargoTest/Alpha"
	"github.com/rah-0/margo/tests/benchmark/generatedtest/ent"
	entalpha "github.com/rah-0/margo/tests/benchmark/generatedtest/ent/alpha"
)

const (
	insertAlphaSQL = "INSERT INTO `alpha` (`Uuid`, `FirstInsert`, `LastUpdate`, `Animal`, `BigNumber`, `test_field`) VALUES (?, ?, ?, ?, ?, ?)"
	deleteAlphaSQL = "DELETE FROM `alpha` WHERE `Uuid` = ?"
	selectAlphaSQL = "SELECT `Uuid`, `FirstInsert`, `LastUpdate`, `Animal`, `BigNumber`, `test_field` FROM `alpha` WHERE `Uuid` = ?"

	insertRowsCount = 100 // rows written by each InsertRows operation

	benchmarkTimestamp = "2024-01-01 15:04:05.000000"
	benchmarkAnimal    = "Animal"
	benchmarkBigNumber = "1234567890"
	benchmarkTestField = "Test"
)

var (
	benchmarkDB        *sql.DB
	benchmarkBunDB     *bun.DB
	benchmarkGORMDB    *gorm.DB
	benchmarkEntClient *ent.Client
	benchmarkUUIDSink  string
)

type alphaData struct {
	UUID        string
	FirstInsert string
	LastUpdate  string
	Animal      string
	BigNumber   string
	TestField   string
}

type bunAlpha struct {
	bun.BaseModel `bun:"table:alpha"`
	UUID          string `bun:"Uuid,pk"`
	FirstInsert   string `bun:"FirstInsert"`
	LastUpdate    string `bun:"LastUpdate"`
	Animal        string `bun:"Animal"`
	BigNumber     string `bun:"BigNumber"`
	TestField     string `bun:"test_field"`
}

type gormAlpha struct {
	UUID        string `gorm:"column:Uuid;primaryKey"`
	FirstInsert string `gorm:"column:FirstInsert"`
	LastUpdate  string `gorm:"column:LastUpdate"`
	Animal      string `gorm:"column:Animal"`
	BigNumber   string `gorm:"column:BigNumber"`
	TestField   string `gorm:"column:test_field"`
}

func (gormAlpha) TableName() string {
	return "alpha"
}

func TestMain(m *testing.M) {
	os.Exit(runBenchmarks(m))
}

func runBenchmarks(m *testing.M) int {
	dsn := os.Getenv("MARGO_BENCHMARK_DSN")
	if dsn == "" {
		fmt.Fprintln(os.Stderr, "MARGO_BENCHMARK_DSN is required")
		return 2
	}

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	var err error
	benchmarkDB, err = sql.Open("mysql", dsn)
	if err != nil {
		fmt.Fprintf(os.Stderr, "open benchmark database: %v\n", err)
		return 2
	}
	if err := benchmarkDB.PingContext(ctx); err != nil {
		fmt.Fprintf(os.Stderr, "ping benchmark database: %v\n", err)
		_ = benchmarkDB.Close()
		return 2
	}
	if err := warmRedoLog(benchmarkDB); err != nil {
		fmt.Fprintf(os.Stderr, "warm InnoDB redo log: %v\n", err)
		_ = benchmarkDB.Close()
		return 2
	}
	if err := generated.SetDB(benchmarkDB); err != nil {
		fmt.Fprintf(os.Stderr, "initialize generated MarGO packages: %v\n", err)
		_ = benchmarkDB.Close()
		return 2
	}

	benchmarkBunDB = bun.NewDB(benchmarkDB, mysqldialect.New())
	benchmarkGORMDB, err = gorm.Open(gormysql.New(gormysql.Config{
		Conn:                      benchmarkDB,
		SkipInitializeWithVersion: true,
	}), &gorm.Config{
		DisableAutomaticPing:   true,
		SkipDefaultTransaction: true,
	})
	if err != nil {
		fmt.Fprintf(os.Stderr, "initialize GORM: %v\n", err)
		_ = benchmarkDB.Close()
		return 2
	}

	benchmarkEntClient, err = ent.Open("mysql", dsn)
	if err != nil {
		fmt.Fprintf(os.Stderr, "initialize Ent: %v\n", err)
		_ = benchmarkDB.Close()
		return 2
	}

	exitCode := m.Run()
	if err := benchmarkEntClient.Close(); err != nil && exitCode == 0 {
		fmt.Fprintf(os.Stderr, "close Ent benchmark client: %v\n", err)
		exitCode = 1
	}
	if err := benchmarkDB.Close(); err != nil && exitCode == 0 {
		fmt.Fprintf(os.Stderr, "close benchmark database: %v\n", err)
		exitCode = 1
	}
	return exitCode
}

func BenchmarkEntityDBInsertRawSQL(b *testing.B) {
	prepareBenchmark(b)
	ctx := b.Context()
	statement := prepareStatement(b, insertAlphaSQL)

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		row := newAlphaData()
		result, err := statement.ExecContext(
			ctx,
			row.UUID,
			row.FirstInsert,
			row.LastUpdate,
			row.Animal,
			row.BigNumber,
			row.TestField,
		)
		if err != nil {
			b.Fatal(err)
		}
		requireOneRow(b, result)
		benchmarkUUIDSink = row.UUID
	}
}

func BenchmarkEntityDBInsertMarGO(b *testing.B) {
	prepareBenchmark(b)
	ctx := b.Context()

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		row := newAlphaData()
		entity := margoEntity(row)
		result := entity.DBInsertCtx(ctx, margoalpha.NewQueryParams().WithInsert(margoalpha.Fields...))
		if result.Error != nil {
			b.Fatal(result.Error)
		}
		requireOneRow(b, result.Result)
		benchmarkUUIDSink = entity.Uuid
	}
}

func BenchmarkEntityDBInsertBun(b *testing.B) {
	prepareBenchmark(b)
	ctx := b.Context()

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		row := newAlphaData()
		entity := bunEntity(row)
		result, err := benchmarkBunDB.NewInsert().Model(&entity).Exec(ctx)
		if err != nil {
			b.Fatal(err)
		}
		requireOneRow(b, result)
		benchmarkUUIDSink = entity.UUID
	}
}

func BenchmarkEntityDBInsertGorm(b *testing.B) {
	prepareBenchmark(b)
	ctx := b.Context()

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		row := newAlphaData()
		entity := gormEntity(row)
		result := benchmarkGORMDB.WithContext(ctx).Create(&entity)
		if result.Error != nil {
			b.Fatal(result.Error)
		}
		if result.RowsAffected != 1 {
			b.Fatalf("insert affected %d rows, expected 1", result.RowsAffected)
		}
		benchmarkUUIDSink = entity.UUID
	}
}

func BenchmarkEntityDBInsertEnt(b *testing.B) {
	prepareBenchmark(b)
	ctx := b.Context()

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		row := newAlphaData()
		entity, err := benchmarkEntClient.Alpha.Create().
			SetID(row.UUID).
			SetFirstInsert(row.FirstInsert).
			SetLastUpdate(row.LastUpdate).
			SetAnimal(row.Animal).
			SetBigNumber(row.BigNumber).
			SetTestField(row.TestField).
			Save(ctx)
		if err != nil {
			b.Fatal(err)
		}
		benchmarkUUIDSink = entity.ID
	}
}

func BenchmarkEntityDBInsertRowsRawSQL(b *testing.B) {
	prepareBenchmark(b)
	ctx := b.Context()
	statement := prepareStatement(b, insertAlphaSQL+strings.Repeat(", (?, ?, ?, ?, ?, ?)", insertRowsCount-1))
	before := readStatementCounts(b)

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		args := make([]any, 0, 6*insertRowsCount)
		var row alphaData
		for range insertRowsCount {
			row = newAlphaData()
			args = append(args, row.UUID, row.FirstInsert, row.LastUpdate, row.Animal, row.BigNumber, row.TestField)
		}
		result, err := statement.ExecContext(ctx, args...)
		if err != nil {
			b.Fatal(err)
		}
		requireRows(b, result, insertRowsCount)
		benchmarkUUIDSink = row.UUID
	}
	b.StopTimer()
	requireAlphaRows(b, b.N*insertRowsCount)
	requireStatements(b, before, b.N, 0)
}

func BenchmarkEntityDBInsertRowsMarGO(b *testing.B) {
	prepareBenchmark(b)
	ctx := b.Context()
	before := readStatementCounts(b)

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		rows := make([]margoalpha.Entity, insertRowsCount)
		entities := make([]*margoalpha.Entity, insertRowsCount)
		for j := range rows {
			rows[j] = margoEntity(newAlphaData())
			entities[j] = &rows[j]
		}
		result := margoalpha.ExecInsertAlphaRowsCtx(ctx, entities)
		if result.Error != nil {
			b.Fatal(result.Error)
		}
		requireRows(b, result.Result, insertRowsCount)
		benchmarkUUIDSink = rows[insertRowsCount-1].Uuid
	}
	b.StopTimer()
	requireAlphaRows(b, b.N*insertRowsCount)
	requireStatements(b, before, b.N, 0)
}

func BenchmarkEntityDBInsertRowsBun(b *testing.B) {
	prepareBenchmark(b)
	ctx := b.Context()
	before := readStatementCounts(b)

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		entities := make([]bunAlpha, insertRowsCount)
		for j := range entities {
			entities[j] = bunEntity(newAlphaData())
		}
		result, err := benchmarkBunDB.NewInsert().Model(&entities).Exec(ctx)
		if err != nil {
			b.Fatal(err)
		}
		requireRows(b, result, insertRowsCount)
		benchmarkUUIDSink = entities[insertRowsCount-1].UUID
	}
	b.StopTimer()
	requireAlphaRows(b, b.N*insertRowsCount)
	requireStatements(b, before, b.N, 0)
}

func BenchmarkEntityDBInsertRowsGorm(b *testing.B) {
	prepareBenchmark(b)
	ctx := b.Context()
	before := readStatementCounts(b)

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		entities := make([]gormAlpha, insertRowsCount)
		for j := range entities {
			entities[j] = gormEntity(newAlphaData())
		}
		result := benchmarkGORMDB.WithContext(ctx).Create(&entities)
		if result.Error != nil {
			b.Fatal(result.Error)
		}
		if result.RowsAffected != insertRowsCount {
			b.Fatalf("insert affected %d rows, expected %d", result.RowsAffected, insertRowsCount)
		}
		benchmarkUUIDSink = entities[insertRowsCount-1].UUID
	}
	b.StopTimer()
	requireAlphaRows(b, b.N*insertRowsCount)
	requireStatements(b, before, b.N, 0)
}

func BenchmarkEntityDBInsertRowsEnt(b *testing.B) {
	prepareBenchmark(b)
	ctx := b.Context()
	before := readStatementCounts(b)

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		builders := make([]*ent.AlphaCreate, insertRowsCount)
		for j := range builders {
			row := newAlphaData()
			builders[j] = benchmarkEntClient.Alpha.Create().
				SetID(row.UUID).
				SetFirstInsert(row.FirstInsert).
				SetLastUpdate(row.LastUpdate).
				SetAnimal(row.Animal).
				SetBigNumber(row.BigNumber).
				SetTestField(row.TestField)
		}
		entities, err := benchmarkEntClient.Alpha.CreateBulk(builders...).Save(ctx)
		if err != nil {
			b.Fatal(err)
		}
		if len(entities) != insertRowsCount {
			b.Fatalf("insert returned %d rows, expected %d", len(entities), insertRowsCount)
		}
		benchmarkUUIDSink = entities[insertRowsCount-1].ID
	}
	b.StopTimer()
	requireAlphaRows(b, b.N*insertRowsCount)
	requireStatements(b, before, b.N, 0)
}

// The InsertRowsTx benchmarks write the same rows as the InsertRows ones, but
// each operation runs BEGIN, insertRowsCount single-row INSERTs, and COMMIT
// through the implementation's own transaction and single-row insert APIs.

func BenchmarkEntityDBInsertRowsTxRawSQL(b *testing.B) {
	prepareBenchmark(b)
	statement := prepareStatement(b, insertAlphaSQL)
	before := readStatementCounts(b)

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		insertRawSQLRowsInTx(b, statement)
	}
	b.StopTimer()
	requireAlphaRows(b, b.N*insertRowsCount)
	requireStatements(b, before, b.N*insertRowsCount, b.N)
}

func BenchmarkEntityDBInsertRowsTxMarGO(b *testing.B) {
	prepareBenchmark(b)
	before := readStatementCounts(b)

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		insertMarGORowsInTx(b)
	}
	b.StopTimer()
	requireAlphaRows(b, b.N*insertRowsCount)
	requireStatements(b, before, b.N*insertRowsCount, b.N)
}

func BenchmarkEntityDBInsertRowsTxBun(b *testing.B) {
	prepareBenchmark(b)
	before := readStatementCounts(b)

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		insertBunRowsInTx(b)
	}
	b.StopTimer()
	requireAlphaRows(b, b.N*insertRowsCount)
	requireStatements(b, before, b.N*insertRowsCount, b.N)
}

func BenchmarkEntityDBInsertRowsTxGorm(b *testing.B) {
	prepareBenchmark(b)
	before := readStatementCounts(b)

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		insertGormRowsInTx(b)
	}
	b.StopTimer()
	requireAlphaRows(b, b.N*insertRowsCount)
	requireStatements(b, before, b.N*insertRowsCount, b.N)
}

func BenchmarkEntityDBInsertRowsTxEnt(b *testing.B) {
	prepareBenchmark(b)
	before := readStatementCounts(b)

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		insertEntRowsInTx(b)
	}
	b.StopTimer()
	requireAlphaRows(b, b.N*insertRowsCount)
	requireStatements(b, before, b.N*insertRowsCount, b.N)
}

func BenchmarkEntityDBDeleteRawSQL(b *testing.B) {
	prepareBenchmark(b)
	rows := seedAlphaRows(b, b.N)
	ctx := b.Context()
	statement := prepareStatement(b, deleteAlphaSQL)

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		result, err := statement.ExecContext(ctx, rows[i].UUID)
		if err != nil {
			b.Fatal(err)
		}
		requireOneRow(b, result)
		benchmarkUUIDSink = rows[i].UUID
	}
}

func BenchmarkEntityDBDeleteMarGO(b *testing.B) {
	prepareBenchmark(b)
	rows := seedAlphaRows(b, b.N)
	ctx := b.Context()

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		entity := margoalpha.Entity{Uuid: rows[i].UUID}
		result := entity.DBDeleteCtx(ctx, margoalpha.NewQueryParams().WithWhere(margoalpha.FieldUuid))
		if result.Error != nil {
			b.Fatal(result.Error)
		}
		requireOneRow(b, result.Result)
		benchmarkUUIDSink = entity.Uuid
	}
}

func BenchmarkEntityDBDeleteBun(b *testing.B) {
	prepareBenchmark(b)
	rows := seedAlphaRows(b, b.N)
	ctx := b.Context()

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		entity := bunAlpha{UUID: rows[i].UUID}
		result, err := benchmarkBunDB.NewDelete().
			Model(&entity).
			Where("`Uuid` = ?", entity.UUID).
			Exec(ctx)
		if err != nil {
			b.Fatal(err)
		}
		requireOneRow(b, result)
		benchmarkUUIDSink = entity.UUID
	}
}

func BenchmarkEntityDBDeleteGorm(b *testing.B) {
	prepareBenchmark(b)
	rows := seedAlphaRows(b, b.N)
	ctx := b.Context()

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		entity := gormAlpha{UUID: rows[i].UUID}
		result := benchmarkGORMDB.WithContext(ctx).Delete(&entity)
		if result.Error != nil {
			b.Fatal(result.Error)
		}
		if result.RowsAffected != 1 {
			b.Fatalf("delete affected %d rows, expected 1", result.RowsAffected)
		}
		benchmarkUUIDSink = entity.UUID
	}
}

func BenchmarkEntityDBDeleteEnt(b *testing.B) {
	prepareBenchmark(b)
	rows := seedAlphaRows(b, b.N)
	ctx := b.Context()

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		count, err := benchmarkEntClient.Alpha.Delete().
			Where(entalpha.IDEQ(rows[i].UUID)).
			Exec(ctx)
		if err != nil {
			b.Fatal(err)
		}
		if count != 1 {
			b.Fatalf("delete affected %d rows, expected 1", count)
		}
		benchmarkUUIDSink = rows[i].UUID
	}
}

func BenchmarkEntityDBSelectRawSQL(b *testing.B) {
	prepareBenchmark(b)
	want := seedAlphaRows(b, 1)[0]
	ctx := b.Context()
	statement := prepareStatement(b, selectAlphaSQL)

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		var entity alphaData
		if err := statement.QueryRowContext(ctx, want.UUID).Scan(
			&entity.UUID,
			&entity.FirstInsert,
			&entity.LastUpdate,
			&entity.Animal,
			&entity.BigNumber,
			&entity.TestField,
		); err != nil {
			b.Fatal(err)
		}
		benchmarkUUIDSink = entity.UUID
	}
}

func BenchmarkEntityDBSelectMarGO(b *testing.B) {
	prepareBenchmark(b)
	want := seedAlphaRows(b, 1)[0]
	ctx := b.Context()

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		entity := margoalpha.Entity{Uuid: want.UUID}
		result := entity.DBSelectCtx(ctx, margoalpha.NewQueryParams().
			WithSelect(margoalpha.Fields...).
			WithWhere(margoalpha.FieldUuid))
		if result.Error != nil {
			b.Fatal(result.Error)
		}
		if len(result.Entities) != 1 {
			b.Fatalf("select returned %d rows, expected 1", len(result.Entities))
		}
		benchmarkUUIDSink = result.Entities[0].Uuid
	}
}

func BenchmarkEntityDBSelectBun(b *testing.B) {
	prepareBenchmark(b)
	want := seedAlphaRows(b, 1)[0]
	ctx := b.Context()

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		var entity bunAlpha
		if err := benchmarkBunDB.NewSelect().
			Model(&entity).
			Where("`Uuid` = ?", want.UUID).
			Limit(1).
			Scan(ctx); err != nil {
			b.Fatal(err)
		}
		benchmarkUUIDSink = entity.UUID
	}
}

func BenchmarkEntityDBSelectGorm(b *testing.B) {
	prepareBenchmark(b)
	want := seedAlphaRows(b, 1)[0]
	ctx := b.Context()

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		var entity gormAlpha
		if err := benchmarkGORMDB.WithContext(ctx).
			Where("`Uuid` = ?", want.UUID).
			First(&entity).Error; err != nil {
			b.Fatal(err)
		}
		benchmarkUUIDSink = entity.UUID
	}
}

func BenchmarkEntityDBSelectEnt(b *testing.B) {
	prepareBenchmark(b)
	want := seedAlphaRows(b, 1)[0]
	ctx := b.Context()

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		entity, err := benchmarkEntClient.Alpha.Query().
			Where(entalpha.IDEQ(want.UUID)).
			Only(ctx)
		if err != nil {
			b.Fatal(err)
		}
		benchmarkUUIDSink = entity.ID
	}
}

func prepareBenchmark(b *testing.B) {
	b.Helper()
	b.ReportAllocs()

	if _, err := benchmarkDB.ExecContext(b.Context(), "TRUNCATE TABLE `alpha`"); err != nil {
		b.Fatalf("truncate alpha before benchmark: %v", err)
	}
	b.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if _, err := benchmarkDB.ExecContext(ctx, "TRUNCATE TABLE `alpha`"); err != nil {
			b.Errorf("truncate alpha after benchmark: %v", err)
		}
	})
}

// warmRedoLog writes at least one full InnoDB redo log and leaves alpha empty.
// A new data directory allocates the redo log without writing it, so until the
// log wraps once, each commit that reaches new log blocks also waits for the
// filesystem to mark them written. That slowed 100-row inserts about threefold
// for whichever benchmarks ran first.
func warmRedoLog(db *sql.DB) error {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()

	var logSize int64
	if err := db.QueryRowContext(ctx, "SELECT @@innodb_log_file_size").Scan(&logSize); err != nil {
		return fmt.Errorf("read innodb_log_file_size: %w", err)
	}
	start, err := redoLSN(ctx, db)
	if err != nil {
		return err
	}
	for lsn := start; lsn-start < logSize; {
		if _, err := db.ExecContext(ctx, "INSERT INTO `alpha` (`Uuid`, `Animal`) SELECT UUID(), REPEAT('x', 255) FROM seq_1_to_50000"); err != nil {
			return fmt.Errorf("write redo: %w", err)
		}
		if _, err := db.ExecContext(ctx, "TRUNCATE TABLE `alpha`"); err != nil {
			return fmt.Errorf("truncate alpha after writing redo: %w", err)
		}
		if lsn, err = redoLSN(ctx, db); err != nil {
			return err
		}
	}
	return nil
}

func redoLSN(ctx context.Context, db *sql.DB) (int64, error) {
	var name string
	var lsn int64
	if err := db.QueryRowContext(ctx, "SHOW GLOBAL STATUS LIKE 'Innodb_lsn_current'").Scan(&name, &lsn); err != nil {
		return 0, fmt.Errorf("read Innodb_lsn_current: %w", err)
	}
	return lsn, nil
}

func prepareStatement(b *testing.B, query string) *sql.Stmt {
	b.Helper()

	statement, err := benchmarkDB.PrepareContext(b.Context(), query)
	if err != nil {
		b.Fatal(err)
	}
	b.Cleanup(func() {
		if err := statement.Close(); err != nil {
			b.Errorf("close prepared statement: %v", err)
		}
	})
	return statement
}

func seedAlphaRows(b *testing.B, count int) []alphaData {
	b.Helper()

	statement := prepareStatement(b, insertAlphaSQL)
	rows := make([]alphaData, count)
	for i := range rows {
		row := newAlphaData()
		if _, err := statement.ExecContext(
			b.Context(),
			row.UUID,
			row.FirstInsert,
			row.LastUpdate,
			row.Animal,
			row.BigNumber,
			row.TestField,
		); err != nil {
			b.Fatalf("seed alpha row %d: %v", i, err)
		}
		rows[i] = row
	}
	return rows
}

// The insert<Implementation>RowsInTx helpers each insert insertRowsCount new
// rows, one single-row INSERT at a time, in one transaction, which they roll
// back unless it commits.

// insertRawSQLRowsInTx binds statement, a single-row INSERT prepared on
// benchmarkDB, to the transaction and executes it once per row.
func insertRawSQLRowsInTx(b *testing.B, statement *sql.Stmt) {
	ctx := b.Context()
	tx, err := benchmarkDB.BeginTx(ctx, nil)
	if err != nil {
		b.Fatal(err)
	}
	committed := false
	defer func() {
		if !committed {
			_ = tx.Rollback()
		}
	}()

	txStatement := tx.StmtContext(ctx, statement)
	for range insertRowsCount {
		row := newAlphaData()
		result, err := txStatement.ExecContext(
			ctx,
			row.UUID,
			row.FirstInsert,
			row.LastUpdate,
			row.Animal,
			row.BigNumber,
			row.TestField,
		)
		if err != nil {
			b.Fatal(err)
		}
		requireOneRow(b, result)
		benchmarkUUIDSink = row.UUID
	}
	if err := tx.Commit(); err != nil {
		b.Fatal(err)
	}
	committed = true
}

// insertMarGORowsInTx runs one generated DBInsertCtxTx per row.
func insertMarGORowsInTx(b *testing.B) {
	ctx := b.Context()
	tx, err := benchmarkDB.BeginTx(ctx, nil)
	if err != nil {
		b.Fatal(err)
	}
	committed := false
	defer func() {
		if !committed {
			_ = tx.Rollback()
		}
	}()

	for range insertRowsCount {
		entity := margoEntity(newAlphaData())
		result := entity.DBInsertCtxTx(ctx, tx, margoalpha.NewQueryParams().WithInsert(margoalpha.Fields...))
		if result.Error != nil {
			b.Fatal(result.Error)
		}
		requireOneRow(b, result.Result)
		benchmarkUUIDSink = entity.Uuid
	}
	if err := tx.Commit(); err != nil {
		b.Fatal(err)
	}
	committed = true
}

// insertBunRowsInTx runs one NewInsert().Model(&row) per row.
func insertBunRowsInTx(b *testing.B) {
	ctx := b.Context()
	tx, err := benchmarkBunDB.BeginTx(ctx, nil)
	if err != nil {
		b.Fatal(err)
	}
	committed := false
	defer func() {
		if !committed {
			_ = tx.Rollback()
		}
	}()

	for range insertRowsCount {
		entity := bunEntity(newAlphaData())
		result, err := tx.NewInsert().Model(&entity).Exec(ctx)
		if err != nil {
			b.Fatal(err)
		}
		requireOneRow(b, result)
		benchmarkUUIDSink = entity.UUID
	}
	if err := tx.Commit(); err != nil {
		b.Fatal(err)
	}
	committed = true
}

// insertGormRowsInTx runs one Create(&row) per row on the transaction handle.
// benchmarkGORMDB skips GORM's default per-write transaction.
func insertGormRowsInTx(b *testing.B) {
	tx := benchmarkGORMDB.WithContext(b.Context()).Begin()
	if tx.Error != nil {
		b.Fatal(tx.Error)
	}
	committed := false
	defer func() {
		if !committed {
			tx.Rollback()
		}
	}()

	for range insertRowsCount {
		entity := gormEntity(newAlphaData())
		result := tx.Create(&entity)
		if result.Error != nil {
			b.Fatal(result.Error)
		}
		if result.RowsAffected != 1 {
			b.Fatalf("insert affected %d rows, expected 1", result.RowsAffected)
		}
		benchmarkUUIDSink = entity.UUID
	}
	if err := tx.Commit().Error; err != nil {
		b.Fatal(err)
	}
	committed = true
}

// insertEntRowsInTx runs one Create()...Save per row on an Ent transaction
// client.
func insertEntRowsInTx(b *testing.B) {
	ctx := b.Context()
	tx, err := benchmarkEntClient.Tx(ctx)
	if err != nil {
		b.Fatal(err)
	}
	committed := false
	defer func() {
		if !committed {
			_ = tx.Rollback()
		}
	}()

	for range insertRowsCount {
		row := newAlphaData()
		entity, err := tx.Alpha.Create().
			SetID(row.UUID).
			SetFirstInsert(row.FirstInsert).
			SetLastUpdate(row.LastUpdate).
			SetAnimal(row.Animal).
			SetBigNumber(row.BigNumber).
			SetTestField(row.TestField).
			Save(ctx)
		if err != nil {
			b.Fatal(err)
		}
		benchmarkUUIDSink = entity.ID
	}
	if err := tx.Commit(); err != nil {
		b.Fatal(err)
	}
	committed = true
}

// statementCounters are the server status counters that requireStatements
// compares.
var statementCounters = []string{"Com_insert", "Com_begin", "Com_commit", "Com_rollback", "Com_savepoint"}

// readStatementCounts returns the server-wide value of each statementCounters
// entry. Benchmarks read it outside the timed loop.
func readStatementCounts(b *testing.B) map[string]int64 {
	b.Helper()

	rows, err := benchmarkDB.QueryContext(
		b.Context(),
		"SHOW GLOBAL STATUS WHERE `Variable_name` IN ('"+strings.Join(statementCounters, "', '")+"')",
	)
	if err != nil {
		b.Fatalf("read statement counters: %v", err)
	}
	defer func() { _ = rows.Close() }()

	counts := make(map[string]int64, len(statementCounters))
	for rows.Next() {
		var name string
		var value int64
		if err := rows.Scan(&name, &value); err != nil {
			b.Fatalf("scan statement counter: %v", err)
		}
		counts[name] = value
	}
	if err := rows.Err(); err != nil {
		b.Fatalf("read statement counters: %v", err)
	}
	for _, name := range statementCounters {
		if _, ok := counts[name]; !ok {
			b.Fatalf("server reported no %s counter", name)
		}
	}
	return counts
}

// requireStatements fails b unless, since before, the server ran exactly
// inserts INSERT statements and transactions BEGIN and COMMIT statements, and
// no ROLLBACK or SAVEPOINT. Nothing else writes to the server while a
// benchmark runs.
func requireStatements(b *testing.B, before map[string]int64, inserts, transactions int) {
	b.Helper()

	after := readStatementCounts(b)
	want := map[string]int64{
		"Com_insert":    int64(inserts),
		"Com_begin":     int64(transactions),
		"Com_commit":    int64(transactions),
		"Com_rollback":  0,
		"Com_savepoint": 0,
	}
	for _, name := range statementCounters {
		if got := after[name] - before[name]; got != want[name] {
			b.Fatalf("%s rose by %d, expected %d", name, got, want[name])
		}
	}
}

// requireAlphaRows fails b unless alpha holds want rows.
func requireAlphaRows(b *testing.B, want int) {
	b.Helper()

	var count int
	if err := benchmarkDB.QueryRowContext(b.Context(), "SELECT COUNT(*) FROM `alpha`").Scan(&count); err != nil {
		b.Fatalf("count alpha rows: %v", err)
	}
	if count != want {
		b.Fatalf("alpha holds %d rows, expected %d", count, want)
	}
}

func newAlphaData() alphaData {
	return alphaData{
		UUID:        uuid.NewString(),
		FirstInsert: benchmarkTimestamp,
		LastUpdate:  benchmarkTimestamp,
		Animal:      benchmarkAnimal,
		BigNumber:   benchmarkBigNumber,
		TestField:   benchmarkTestField,
	}
}

func margoEntity(row alphaData) margoalpha.Entity {
	return margoalpha.Entity{
		Uuid:        row.UUID,
		FirstInsert: row.FirstInsert,
		LastUpdate:  row.LastUpdate,
		Animal:      row.Animal,
		BigNumber:   row.BigNumber,
		TestField:   row.TestField,
	}
}

func bunEntity(row alphaData) bunAlpha {
	return bunAlpha{
		UUID:        row.UUID,
		FirstInsert: row.FirstInsert,
		LastUpdate:  row.LastUpdate,
		Animal:      row.Animal,
		BigNumber:   row.BigNumber,
		TestField:   row.TestField,
	}
}

func gormEntity(row alphaData) gormAlpha {
	return gormAlpha{
		UUID:        row.UUID,
		FirstInsert: row.FirstInsert,
		LastUpdate:  row.LastUpdate,
		Animal:      row.Animal,
		BigNumber:   row.BigNumber,
		TestField:   row.TestField,
	}
}

func requireOneRow(b *testing.B, result sql.Result) {
	b.Helper()

	requireRows(b, result, 1)
}

func requireRows(b *testing.B, result sql.Result, want int64) {
	b.Helper()

	rowsAffected, err := result.RowsAffected()
	if err != nil {
		b.Fatal(err)
	}
	if rowsAffected != want {
		b.Fatalf("operation affected %d rows, expected %d", rowsAffected, want)
	}
}
