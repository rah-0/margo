//go:build margo_generated_runtime

package MargoTest_test

import (
	"bytes"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"slices"
	"strconv"
	"sync/atomic"
	"testing"

	"github.com/go-sql-driver/mysql"

	generated "github.com/rah-0/margo/tests/integration/generatedtest/MargoTest"
	"github.com/rah-0/margo/tests/integration/generatedtest/MargoTest/AllTypes"
	"github.com/rah-0/margo/tests/integration/generatedtest/MargoTest/Alpha"
	"github.com/rah-0/margo/tests/integration/generatedtest/MargoTest/Beta"
	"github.com/rah-0/margo/tests/integration/generatedtest/errs"
)

var (
	database       *sql.DB
	identifierSeed atomic.Uint64
)

// mariaDBIncorrectValue is ER_TRUNCATED_WRONG_VALUE_FOR_FIELD, a value its
// column type cannot hold.
const mariaDBIncorrectValue = 1366

type rowsTxEndCase struct {
	name string
	end  func(*sql.Tx) error
	want int // committed rows afterwards
}

func TestMain(m *testing.M) {
	dsn := os.Getenv("MARGO_INTEGRATION_DSN")
	if dsn == "" {
		fmt.Fprintln(os.Stderr, "MARGO_INTEGRATION_DSN is required")
		os.Exit(2)
	}

	var err error
	database, err = sql.Open("mysql", dsn)
	if err == nil {
		err = database.Ping()
	}
	if err == nil {
		err = generated.SetDB(database)
	}
	if err != nil {
		fmt.Fprintf(os.Stderr, "initialize generated runtime tests: %v\n", err)
		os.Exit(2)
	}

	exitCode := m.Run()
	if err := database.Close(); err != nil && exitCode == 0 {
		fmt.Fprintf(os.Stderr, "close generated runtime database: %v\n", err)
		exitCode = 1
	}
	os.Exit(exitCode)
}

func TestGeneratedDatabaseNotInitialized(t *testing.T) {
	if err := generated.SetDB(nil); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := generated.SetDB(database); err != nil {
			t.Fatal(err)
		}
	})
	for _, begin := range []func() (*sql.Tx, error){
		generated.NewTx,
		func() (*sql.Tx, error) { return generated.NewCtxTx(t.Context()) },
		func() (*sql.Tx, error) { return generated.NewTxOpts(nil) },
		func() (*sql.Tx, error) { return generated.NewCtxTxOpts(t.Context(), nil) },
	} {
		tx, err := begin()
		if tx != nil || !errors.Is(err, errs.ErrDatabaseNotInitialized) {
			t.Fatalf("uninitialized transaction: tx=%v err=%v", tx, err)
		}
	}
	if result := Alpha.ExecMergeAlphaRows([]*Alpha.Entity{{Uuid: testUUID()}}); result.Result != nil || !errors.Is(result.Error, errs.ErrDatabaseNotInitialized) {
		t.Fatalf("uninitialized mapped rows: result=%v err=%v", result.Result, result.Error)
	}
	if result := generated.ExecInsertBetaNames([]*generated.QueryInsertBetaNamesRow{{Uuid: testUUID()}}); result.Result != nil || !errors.Is(result.Error, errs.ErrDatabaseNotInitialized) {
		t.Fatalf("uninitialized general rows: result=%v err=%v", result.Result, result.Error)
	}
}

func TestGeneratedParameterErrors(t *testing.T) {
	var entity Alpha.Entity
	for _, result := range []*Alpha.QueryResult{
		entity.DBUpdate(nil),
		entity.DBUpdateCtx(t.Context(), nil),
		entity.DBUpdateTx(nil, nil),
		entity.DBUpdateCtxTx(t.Context(), nil, nil),
		entity.DBUpdate(Alpha.NewQueryParams().WithWhere(Alpha.FieldUuid)),
		entity.DBUpdate(Alpha.NewQueryParams().WithUpdate(Alpha.FieldAnimal)),
	} {
		if !errors.Is(result.Error, errs.ErrUpdateParamsRequired) {
			t.Fatalf("missing update fields: %v", result.Error)
		}
	}
	for _, result := range []*Alpha.QueryResult{
		entity.DBExists(nil),
		entity.DBExistsCtx(t.Context(), nil),
		entity.DBExistsTx(nil, nil),
		entity.DBExistsCtxTx(t.Context(), nil, nil),
	} {
		if result.Exists || !errors.Is(result.Error, errs.ErrExistsParamsRequired) {
			t.Fatalf("missing existence-query params: exists=%t err=%v", result.Exists, result.Error)
		}
	}
}

func TestGeneratedMultipleRows(t *testing.T) {
	resetTables(t)
	for _, animal := range []string{"cat", "dog"} {
		entity := Alpha.Entity{Uuid: testUUID(), Animal: animal}
		if result := entity.DBInsert(Alpha.NewQueryParams().WithInsert(Alpha.FieldUuid, Alpha.FieldAnimal)); result.Error != nil {
			t.Fatal(result.Error)
		}
	}
	for _, result := range []*Alpha.QueryResult{
		Alpha.QuerySingleAnimal(),
		Alpha.QuerySingleAnimalCtx(t.Context()),
		Alpha.QuerySingleAnimalTx(nil),
		Alpha.QuerySingleAnimalCtxTx(t.Context(), nil),
	} {
		if result.Exists || !errors.Is(result.Error, errs.ErrMultipleRows) {
			t.Fatalf("single-row query: exists=%t err=%v", result.Exists, result.Error)
		}
	}
}

func TestEntityDBInsertWithUuid(t *testing.T) {
	resetTables(t)

	e := Alpha.Entity{
		Uuid:   testUUID(),
		Animal: "Cat",
	}

	result := e.DBInsert(Alpha.NewQueryParams().WithInsert(Alpha.FieldUuid, Alpha.FieldAnimal))
	if result.Error != nil {
		t.Fatal(result.Error)
	}
}

func TestEntityDBInsertWithUuidAndDelete(t *testing.T) {
	resetTables(t)

	e := Alpha.Entity{
		Uuid:   testUUID(),
		Animal: "Dog",
	}

	result := e.DBInsert(Alpha.NewQueryParams().WithInsert(Alpha.FieldUuid, Alpha.FieldAnimal))
	if result.Error != nil {
		t.Fatal(result.Error)
	}

	result = e.DBDelete(Alpha.NewQueryParams().WithWhere(Alpha.FieldUuid))
	if result.Error != nil {
		t.Fatal(result.Error)
	}
}

func TestEntityDBSelectAll(t *testing.T) {
	resetTables(t)

	uuid := testUUID()
	entity := Alpha.Entity{
		Uuid:   uuid,
		Animal: "Fox",
	}

	result := entity.DBInsert(Alpha.NewQueryParams().WithInsert(Alpha.FieldUuid, Alpha.FieldAnimal))
	if result.Error != nil {
		t.Fatal(result.Error)
	}

	result = Alpha.DBSelectAll()
	if result.Error != nil {
		t.Fatal(result.Error)
	}

	for _, entity := range result.Entities {
		if entity.Uuid == uuid && entity.Animal == "Fox" {
			return
		}
	}
	t.Fatal("inserted entity not found in DBSelectAll results")
}

func TestEntityLastUpdateManualOverride(t *testing.T) {
	resetTables(t)

	e := Beta.Entity{
		Uuid: testUUID(),
		Name: "manual-update-test",
	}

	result := e.DBInsert(Beta.NewQueryParams().WithInsert(Beta.FieldUuid, Beta.FieldName))
	if result.Error != nil {
		t.Fatal("insert failed:", result.Error)
	}

	const expected = "2000-01-01 00:00:00.123456"
	e.LastUpdate = expected

	result = e.DBUpdate(Beta.NewQueryParams().WithUpdate(Beta.FieldLastUpdate).WithWhere(Beta.FieldUuid))
	if result.Error != nil {
		t.Fatal("update failed:", result.Error)
	}

	check := Beta.Entity{Uuid: e.Uuid}
	result = check.DBExists(Beta.NewQueryParams().WithWhere(Beta.FieldUuid))
	if result.Error != nil {
		t.Fatal("DBExists failed:", result.Error)
	}
	if !result.Exists {
		t.Fatal("entity not found after update")
	}
	if check.LastUpdate != expected {
		t.Fatalf("expected last_update %s, got %s", expected, check.LastUpdate)
	}
}

func TestAllFieldsRoundtrip(t *testing.T) {
	resetTables(t)

	uuid := testUUID()
	e := AllTypes.Entity{
		Id:              strconv.FormatUint(identifierSeed.Add(1), 10),
		TinySigned:      "42",
		TinyUnsigned:    "42",
		SmallSigned:     "42",
		SmallUnsigned:   "42",
		MediumSigned:    "42",
		MediumUnsigned:  "42",
		IntSigned:       "42",
		IntUnsigned:     "42",
		BigSigned:       "42",
		BigUnsigned:     "42",
		FloatField:      "1.23",
		DoubleField:     "3.14159",
		RealField:       "2.71828",
		DecimalField:    "1234567890.1234567890",
		DecField:        "12345.12345",
		NumericField:    "999.9999999",
		FixedField:      "9999.999999",
		Bit1:            "\x01",
		Bit8:            "\x7F",
		Bit64:           "\x00\x00\x00\x00\x00\x00\x00\x01",
		BoolField:       "1",
		BooleanField:    "0",
		CharField:       "char10___",
		VarcharField:    "varchar test",
		TextField:       "some long text",
		TinytextField:   "tinytext",
		MediumtextField: "mediumtext content",
		LongtextField:   "longtext content",
		EnumField:       "two",
		SetField:        "a,b",
		BinaryField:     string(append([]byte{0x01, 0x02, 0x03}, make([]byte, 13)...)),
		VarbinaryField:  string([]byte{0x04, 0x05, 0x06}),
		BlobField:       "blob_data",
		TinyblobField:   "tinyblob",
		MediumblobField: string(bytes.Repeat([]byte("M"), 128)),
		LongblobField:   string(bytes.Repeat([]byte("L"), 256)),
		DateField:       "2025-06-29",
		TimeField:       "12:34:56",
		YearField:       "2025",
		DatetimeField:   "2025-06-29 12:34:56.000000",
		TimestampField:  "2025-06-29 12:34:56",
		UuidField:       uuid,
	}

	result := e.DBInsert(AllTypes.NewQueryParams().WithInsert(AllTypes.Fields...))
	if result.Error != nil {
		t.Fatal(result.Error)
	}

	result = AllTypes.DBSelectAll()
	if result.Error != nil {
		t.Fatal(result.Error)
	}

	var found *AllTypes.Entity
	for _, entity := range result.Entities {
		if entity.UuidField == uuid {
			found = entity
			break
		}
	}
	if found == nil {
		t.Fatal("inserted entity not found")
	}

	assertField(t, "Id", found.Id, e.Id)
	assertField(t, "TinySigned", found.TinySigned, e.TinySigned)
	assertField(t, "TinyUnsigned", found.TinyUnsigned, e.TinyUnsigned)
	assertField(t, "SmallSigned", found.SmallSigned, e.SmallSigned)
	assertField(t, "SmallUnsigned", found.SmallUnsigned, e.SmallUnsigned)
	assertField(t, "MediumSigned", found.MediumSigned, e.MediumSigned)
	assertField(t, "MediumUnsigned", found.MediumUnsigned, e.MediumUnsigned)
	assertField(t, "IntSigned", found.IntSigned, e.IntSigned)
	assertField(t, "IntUnsigned", found.IntUnsigned, e.IntUnsigned)
	assertField(t, "BigSigned", found.BigSigned, e.BigSigned)
	assertField(t, "BigUnsigned", found.BigUnsigned, e.BigUnsigned)
	assertField(t, "FloatField", found.FloatField, e.FloatField)
	assertField(t, "DoubleField", found.DoubleField, e.DoubleField)
	assertField(t, "RealField", found.RealField, e.RealField)
	assertField(t, "DecimalField", found.DecimalField, e.DecimalField)
	assertField(t, "DecField", found.DecField, e.DecField)
	assertField(t, "NumericField", found.NumericField, e.NumericField)
	assertField(t, "FixedField", found.FixedField, e.FixedField)
	assertField(t, "Bit1", found.Bit1, e.Bit1)
	assertField(t, "Bit8", found.Bit8, e.Bit8)
	assertField(t, "Bit64", found.Bit64, e.Bit64)
	assertField(t, "BoolField", found.BoolField, e.BoolField)
	assertField(t, "BooleanField", found.BooleanField, e.BooleanField)
	assertField(t, "CharField", found.CharField, e.CharField)
	assertField(t, "VarcharField", found.VarcharField, e.VarcharField)
	assertField(t, "TextField", found.TextField, e.TextField)
	assertField(t, "TinytextField", found.TinytextField, e.TinytextField)
	assertField(t, "MediumtextField", found.MediumtextField, e.MediumtextField)
	assertField(t, "LongtextField", found.LongtextField, e.LongtextField)
	assertField(t, "EnumField", found.EnumField, e.EnumField)
	assertField(t, "SetField", found.SetField, e.SetField)
	assertField(t, "BinaryField", found.BinaryField, e.BinaryField)
	assertField(t, "VarbinaryField", found.VarbinaryField, e.VarbinaryField)
	assertField(t, "BlobField", found.BlobField, e.BlobField)
	assertField(t, "TinyblobField", found.TinyblobField, e.TinyblobField)
	assertField(t, "MediumblobField", found.MediumblobField, e.MediumblobField)
	assertField(t, "LongblobField", found.LongblobField, e.LongblobField)
	assertField(t, "DateField", found.DateField, e.DateField)
	assertField(t, "TimeField", found.TimeField, e.TimeField)
	assertField(t, "YearField", found.YearField, e.YearField)
	assertField(t, "DatetimeField", found.DatetimeField, e.DatetimeField)
	assertField(t, "TimestampField", found.TimestampField, e.TimestampField)
	assertField(t, "UuidField", found.UuidField, e.UuidField)
}

func TestQueryGetAllAnimals(t *testing.T) {
	resetTables(t)

	row := &Alpha.Entity{
		Uuid:        testUUID(),
		FirstInsert: "2025-06-30 12:00:00",
		LastUpdate:  "2025-06-30 12:00:00",
		Animal:      "cat",
		BigNumber:   "9000",
		TestField:   "test",
	}
	result := row.DBInsert(Alpha.NewQueryParams().WithInsert(Alpha.Fields...))
	if result.Error != nil {
		t.Fatal("insert failed:", result.Error)
	}

	queryResult := Alpha.QueryGetAllAnimals()
	if queryResult.Error != nil {
		t.Fatal("query failed:", queryResult.Error)
	}
	for _, entity := range queryResult.Entities {
		if entity.Animal == "cat" && entity.BigNumber == "9000" {
			return
		}
	}
	t.Fatalf("expected row with Animal=cat and BigNumber=9000 not found: %+v", queryResult.Entities)
}

func TestQueryGetRecentCats(t *testing.T) {
	resetTables(t)

	uuid := testUUID()
	row := &Alpha.Entity{
		Uuid:        uuid,
		FirstInsert: "2025-06-30 12:00:00",
		LastUpdate:  "2025-06-30 13:00:00",
		Animal:      "cat",
		BigNumber:   "12345",
		TestField:   "recent",
	}
	result := row.DBInsert(Alpha.NewQueryParams().WithInsert(Alpha.Fields...))
	if result.Error != nil {
		t.Fatal("insert failed:", result.Error)
	}

	queryResult := generated.QueryGetRecentCats()
	if queryResult.Error != nil {
		t.Fatal("query failed:", queryResult.Error)
	}
	for _, entity := range queryResult.Entities {
		if entity.Uuid == uuid {
			return
		}
	}
	t.Fatalf("expected row with uuid %s not found: %+v", uuid, queryResult.Entities)
}

func TestQueryGetByUuid(t *testing.T) {
	resetTables(t)

	uuid := testUUID()
	row := &Alpha.Entity{
		Uuid:        uuid,
		FirstInsert: "2025-06-30 15:00:00",
		LastUpdate:  "2025-06-30 15:00:00",
		Animal:      "dog",
		BigNumber:   "5555",
		TestField:   "unique",
	}
	result := row.DBInsert(Alpha.NewQueryParams().WithInsert(Alpha.Fields...))
	if result.Error != nil {
		t.Fatal("insert failed:", result.Error)
	}

	queryResult := generated.QueryGetByUuid(generated.NewQueryParams().WithParams(uuid))
	if queryResult.Error != nil {
		t.Fatal("query failed:", queryResult.Error)
	}
	if queryResult.Entity == nil || queryResult.Entity.Animal != "dog" || queryResult.Entity.TestField != "unique" {
		t.Fatalf("expected row with Animal=dog and TestField=unique, got: %+v", queryResult.Entity)
	}
}

func TestQueryCountBigNumbers(t *testing.T) {
	resetTables(t)

	row := &Alpha.Entity{
		Uuid:        testUUID(),
		FirstInsert: "2025-06-30 16:00:00",
		LastUpdate:  "2025-06-30 16:00:00",
		Animal:      "nulltest",
		TestField:   "checknull",
	}
	result := row.DBInsert(Alpha.NewQueryParams().WithInsert(
		Alpha.FieldUuid,
		Alpha.FieldFirstInsert,
		Alpha.FieldLastUpdate,
		Alpha.FieldAnimal,
		Alpha.FieldTestField,
	))
	if result.Error != nil {
		t.Fatal("insert failed:", result.Error)
	}

	queryResult := generated.QueryCountBigNumbers()
	if queryResult.Error != nil {
		t.Fatal("query failed:", queryResult.Error)
	}
	if queryResult.Entity == nil {
		t.Fatal("no result returned")
	}

	count, err := strconv.Atoi(queryResult.Entity.Count)
	if err != nil {
		t.Fatalf("invalid count returned: %v", queryResult.Entity.Count)
	}
	if count != 1 {
		t.Errorf("expected 1 row with NULL BigNumber, got: %d", count)
	}
}

// animalNames reads the rows of every query whose -- ResultType is
// AnimalLength.
func animalNames(rows []*generated.AnimalLength) []string {
	names := make([]string, 0, len(rows))
	for _, row := range rows {
		names = append(names, row.AnimalLength+" "+row.Animal)
	}
	return names
}

func TestQueryResultTypeShared(t *testing.T) {
	resetTables(t)
	uuid := testUUID()
	for _, row := range []*Alpha.Entity{{Uuid: uuid, Animal: "fox"}, {Uuid: testUUID(), Animal: "ape"}, {Uuid: testUUID(), Animal: "tiger"}} {
		if result := row.DBInsert(Alpha.NewQueryParams().WithInsert(Alpha.FieldUuid, Alpha.FieldAnimal)); result.Error != nil {
			t.Fatal(result.Error)
		}
	}
	params := generated.NewQueryParams().WithParams("none")
	ascending := generated.QueryAnimalLengthsByAnimalAsc(params)
	descending := generated.QueryAnimalLengthsByAnimalDescCtx(t.Context(), params)
	if ascending.Error != nil || descending.Error != nil {
		t.Fatalf("shared type queries: %v, %v", ascending.Error, descending.Error)
	}
	if got, want := animalNames(ascending.Entities), []string{"3 ape", "3 fox", "5 tiger"}; !slices.Equal(got, want) {
		t.Errorf("ascending rows = %q, want %q", got, want)
	}
	if got, want := animalNames(descending.Entities), []string{"5 tiger", "3 fox", "3 ape"}; !slices.Equal(got, want) {
		t.Errorf("descending rows = %q, want %q", got, want)
	}

	one := generated.QueryAnimalLengthByUuid(generated.NewQueryParams().WithParams(uuid))
	if one.Error != nil || !one.Exists {
		t.Fatalf("shared type one query: exists=%t err=%v", one.Exists, one.Error)
	}
	// NULL reads as "", as in every generated struct.
	if want := (generated.AnimalLength{AnimalLength: "3", Animal: "fox"}); *one.Entity != want {
		t.Errorf("one row = %+v, want %+v", *one.Entity, want)
	}
	none := generated.QueryAnimalLengthByUuid(generated.NewQueryParams().WithParams(testUUID()))
	if none.Error != nil || none.Exists || none.Entity != nil {
		t.Errorf("one query without a row: %+v", none)
	}
	for got, want := range map[string]string{
		generated.NameAnimalLength: "AnimalLength",
		generated.NameAnimal:       "Animal",
		generated.NameTestField:    "TestField",
	} {
		assertField(t, "Name constant", got, want)
	}
}

func TestQueryResultTypeTable(t *testing.T) {
	resetTables(t)
	row := &Alpha.Entity{
		Uuid:        testUUID(),
		FirstInsert: "2025-06-30 12:00:00",
		LastUpdate:  "2025-06-30 13:00:00",
		Animal:      "cat",
		BigNumber:   "12345",
		TestField:   "recent",
	}
	if result := row.DBInsert(Alpha.NewQueryParams().WithInsert(Alpha.Fields...)); result.Error != nil {
		t.Fatal(result.Error)
	}
	stored := Alpha.DBSelectAll()
	if stored.Error != nil || len(stored.Entities) != 1 {
		t.Fatalf("read inserted row: %d rows, err=%v", len(stored.Entities), stored.Error)
	}

	full := generated.QueryAlphaByAnimalAsc()
	if full.Error != nil || len(full.Entities) != 1 {
		t.Fatalf("query returning every column: %d rows, err=%v", len(full.Entities), full.Error)
	}
	if got, want := full.Entities[0], stored.Entities[0]; *got != *want {
		t.Errorf("row of every column = %+v, want %+v", *got, *want)
	}
	partial := generated.QueryAlphaAnimalByUuid(generated.NewQueryParams().WithParams(row.Uuid))
	if partial.Error != nil || !partial.Exists {
		t.Fatalf("query returning some columns: exists=%t err=%v", partial.Exists, partial.Error)
	}
	if want := (Alpha.Entity{Animal: "cat", TestField: "recent"}); *partial.Entity != want {
		t.Errorf("row of some columns = %+v, want %+v with the other fields empty", *partial.Entity, want)
	}
}

func TestExecInsertOne(t *testing.T) {
	resetTables(t)

	uuid := testUUID()
	queryResult := generated.ExecInsertOne(generated.NewQueryParams().WithParams(uuid, "hedgehog", "tf"))
	if queryResult.Error != nil {
		t.Fatal("insert failed:", queryResult.Error)
	}

	result := generated.QueryGetByUuid(generated.NewQueryParams().WithParams(uuid))
	if result.Error != nil {
		t.Fatal("query failed:", result.Error)
	}
	if result.Entity == nil || result.Entity.Animal != "hedgehog" || result.Entity.TestField != "tf" {
		t.Fatalf("row not inserted as expected: %+v", result.Entity)
	}
}

func TestExecInsertHardcoded(t *testing.T) {
	resetTables(t)

	const uuid = "11111111-1111-4111-8111-111111111111"
	queryResult := generated.ExecInsertHardcoded()
	if queryResult.Error != nil {
		t.Fatal("insert hardcoded failed:", queryResult.Error)
	}

	result := generated.QueryGetByUuid(generated.NewQueryParams().WithParams(uuid))
	if result.Error != nil {
		t.Fatal("query failed:", result.Error)
	}
	if result.Entity == nil || result.Entity.Animal != "dog" {
		t.Fatalf("expected Animal=dog for hardcoded uuid, got: %+v", result.Entity)
	}
}

func TestExecUpdateAnimalName(t *testing.T) {
	resetTables(t)

	uuid := testUUID()
	row := &Alpha.Entity{
		Uuid:        uuid,
		FirstInsert: "2025-06-30 10:00:00",
		LastUpdate:  "2025-06-30 10:00:00",
		Animal:      "cat",
		TestField:   "x",
	}
	result := row.DBInsert(Alpha.NewQueryParams().WithInsert(
		Alpha.FieldUuid,
		Alpha.FieldFirstInsert,
		Alpha.FieldLastUpdate,
		Alpha.FieldAnimal,
		Alpha.FieldTestField,
	))
	if result.Error != nil {
		t.Fatal("seed insert failed:", result.Error)
	}

	queryResult := generated.ExecUpdateAnimalName(generated.NewQueryParams().WithParams("otter", uuid))
	if queryResult.Error != nil {
		t.Fatal("update failed:", queryResult.Error)
	}

	lookup := generated.QueryGetByUuid(generated.NewQueryParams().WithParams(uuid))
	if lookup.Error != nil {
		t.Fatal("query failed:", lookup.Error)
	}
	if lookup.Entity == nil || lookup.Entity.Animal != "otter" {
		t.Fatalf("expected Animal=otter after update, got: %+v", lookup.Entity)
	}
}

func TestExecUpdateTestField(t *testing.T) {
	resetTables(t)

	uuid := testUUID()
	row := &Alpha.Entity{
		Uuid:        uuid,
		FirstInsert: "2025-06-30 11:00:00",
		LastUpdate:  "2025-06-30 11:00:00",
		Animal:      "fox",
		TestField:   "old",
	}
	result := row.DBInsert(Alpha.NewQueryParams().WithInsert(
		Alpha.FieldUuid,
		Alpha.FieldFirstInsert,
		Alpha.FieldLastUpdate,
		Alpha.FieldAnimal,
		Alpha.FieldTestField,
	))
	if result.Error != nil {
		t.Fatal("seed insert failed:", result.Error)
	}

	queryResult := generated.ExecUpdateTestField()
	if queryResult.Error != nil {
		t.Fatal("update failed:", queryResult.Error)
	}

	lookup := generated.QueryGetByUuid(generated.NewQueryParams().WithParams(uuid))
	if lookup.Error != nil {
		t.Fatal("query failed:", lookup.Error)
	}
	if lookup.Entity == nil || lookup.Entity.TestField != "updated" {
		t.Fatalf("expected test_field=updated after bulk update, got: %+v", lookup.Entity)
	}
}

func TestExecDeleteByUuid(t *testing.T) {
	resetTables(t)

	uuid := testUUID()
	row := &Alpha.Entity{
		Uuid:        uuid,
		FirstInsert: "2025-06-30 12:00:00",
		LastUpdate:  "2025-06-30 12:00:00",
		Animal:      "toad",
		TestField:   "y",
	}
	result := row.DBInsert(Alpha.NewQueryParams().WithInsert(
		Alpha.FieldUuid,
		Alpha.FieldFirstInsert,
		Alpha.FieldLastUpdate,
		Alpha.FieldAnimal,
		Alpha.FieldTestField,
	))
	if result.Error != nil {
		t.Fatal("seed insert failed:", result.Error)
	}

	queryResult := generated.ExecDeleteByUuid(generated.NewQueryParams().WithParams(uuid))
	if queryResult.Error != nil {
		t.Fatal("delete failed:", queryResult.Error)
	}

	lookup := generated.QueryGetByUuid(generated.NewQueryParams().WithParams(uuid))
	if lookup.Error != nil {
		t.Fatal("query failed:", lookup.Error)
	}
	if lookup.Entity != nil {
		t.Fatalf("expected no row after delete, got: %+v", lookup.Entity)
	}
}

func TestExecDeleteOldRows(t *testing.T) {
	resetTables(t)

	oldUUID := testUUID()
	newUUID := testUUID()
	oldRow := &Alpha.Entity{
		Uuid:        oldUUID,
		FirstInsert: "2022-12-31 23:59:59",
		LastUpdate:  "2022-12-31 23:59:59",
		Animal:      "ant",
		TestField:   "old",
	}
	newRow := &Alpha.Entity{
		Uuid:        newUUID,
		FirstInsert: "2025-01-01 00:00:01",
		LastUpdate:  "2025-01-01 00:00:01",
		Animal:      "bee",
		TestField:   "new",
	}
	fields := Alpha.NewQueryParams().WithInsert(
		Alpha.FieldUuid,
		Alpha.FieldFirstInsert,
		Alpha.FieldLastUpdate,
		Alpha.FieldAnimal,
		Alpha.FieldTestField,
	)
	if result := oldRow.DBInsert(fields); result.Error != nil {
		t.Fatal("seed old insert failed:", result.Error)
	}
	if result := newRow.DBInsert(fields); result.Error != nil {
		t.Fatal("seed new insert failed:", result.Error)
	}

	queryResult := generated.ExecDeleteOldRows()
	if queryResult.Error != nil {
		t.Fatal("delete old rows failed:", queryResult.Error)
	}

	oldLookup := generated.QueryGetByUuid(generated.NewQueryParams().WithParams(oldUUID))
	if oldLookup.Error != nil {
		t.Fatal("query old failed:", oldLookup.Error)
	}
	if oldLookup.Entity != nil {
		t.Fatalf("expected old row to be deleted, got: %+v", oldLookup.Entity)
	}

	newLookup := generated.QueryGetByUuid(generated.NewQueryParams().WithParams(newUUID))
	if newLookup.Error != nil {
		t.Fatal("query new failed:", newLookup.Error)
	}
	if newLookup.Entity == nil || newLookup.Entity.Animal != "bee" {
		t.Fatalf("expected new row to remain, got: %+v", newLookup.Entity)
	}
}

func TestExecRowsEmpty(t *testing.T) {
	resetTables(t)
	for _, rows := range [][]*Alpha.Entity{nil, {}} {
		for _, result := range []*Alpha.QueryResult{
			Alpha.ExecMergeAlphaRows(rows),
			Alpha.ExecMergeAlphaRowsCtx(t.Context(), rows),
			Alpha.ExecMergeAlphaRowsTx(nil, rows),
			Alpha.ExecMergeAlphaRowsCtxTx(t.Context(), nil, rows),
		} {
			assertRowsAffected(t, result.Result, result.Error, 0)
		}
	}
	for _, rows := range [][]*generated.QueryInsertBetaNamesRow{nil, {}} {
		for _, result := range []*generated.QueryInsertBetaNamesResult{
			generated.ExecInsertBetaNames(rows),
			generated.ExecInsertBetaNamesCtx(t.Context(), rows),
			generated.ExecInsertBetaNamesTx(nil, rows),
			generated.ExecInsertBetaNamesCtxTx(t.Context(), nil, rows),
		} {
			assertRowsAffected(t, result.Result, result.Error, 0)
		}
	}
}

// TestExecRowsManyRows binds 65,532 placeholders in one statement, close to
// the 65,535 that MariaDB prepares.
func TestExecRowsManyRows(t *testing.T) {
	resetTables(t)
	rows := alphaRows(16383)
	result := Alpha.ExecMergeAlphaRows(rows)
	assertRowsAffected(t, result.Result, result.Error, int64(len(rows)))
	assertTableCount(t, "alpha", len(rows))
	for _, row := range []*Alpha.Entity{rows[0], rows[len(rows)-1]} {
		stored := storedAlpha(t, row.Uuid)
		if stored.animal != row.Animal || stored.bigNumber.String != row.BigNumber || stored.testField.String != row.TestField {
			t.Fatalf("stored %+v, want %+v", stored, row)
		}
	}
	count := generated.QueryCountBigNumbers()
	if want := strconv.Itoa(len(rows) / 2); count.Error != nil || count.Entity == nil || count.Entity.Count != want {
		t.Fatalf("rows with a NULL BigNumber: %+v, %v; want the %s rows sent with an empty one", count.Entity, count.Error, want)
	}
}

func TestExecRowsUpsert(t *testing.T) {
	resetTables(t)
	uuids := []string{testUUID(), testUUID(), testUUID()}
	rows := func(animal, bigNumber, testField string) []*Alpha.Entity {
		out := make([]*Alpha.Entity, 0, len(uuids))
		for _, uuid := range uuids {
			out = append(out, &Alpha.Entity{Uuid: uuid, Animal: animal, BigNumber: bigNumber, TestField: testField})
		}
		return out
	}

	// ON DUPLICATE KEY UPDATE counts a new row once, a changed row twice, and
	// an unchanged row not at all.
	result := Alpha.ExecMergeAlphaRowsCtx(t.Context(), rows("cat", "1", "first"))
	assertRowsAffected(t, result.Result, result.Error, 3)
	result = Alpha.ExecMergeAlphaRowsCtx(t.Context(), rows("dog", "2", "second"))
	assertRowsAffected(t, result.Result, result.Error, 6)
	result = Alpha.ExecMergeAlphaRowsCtx(t.Context(), rows("dog", "2", "second"))
	assertRowsAffected(t, result.Result, result.Error, 0)

	// NULLIF turns an empty BigNumber into NULL, which COALESCE ignores, and an
	// empty test_field into a stored NULL.
	result = Alpha.ExecMergeAlphaRowsCtx(t.Context(), rows("dog", "", ""))
	assertRowsAffected(t, result.Result, result.Error, 6)
	if stored := storedAlpha(t, uuids[0]); stored.bigNumber.String != "2" || stored.testField.Valid {
		t.Fatalf("stored %+v, want BigNumber 2 kept and a NULL test_field", stored)
	}

	repeated := []*Alpha.Entity{
		{Uuid: uuids[1], Animal: "ant", TestField: "a"},
		{Uuid: uuids[1], Animal: "bee", TestField: "b"},
		{Uuid: uuids[1], Animal: "cow", TestField: "c"},
	}
	result = Alpha.ExecMergeAlphaRowsCtx(t.Context(), repeated)
	if result.Error != nil {
		t.Fatal(result.Error)
	}
	if stored := storedAlpha(t, uuids[1]); stored.animal != "cow" || stored.testField.String != "c" {
		t.Fatalf("a key repeated in one call stored %+v, want its last row", stored)
	}
}

func TestExecRowsGeneral(t *testing.T) {
	resetTables(t)
	uuids := []string{testUUID(), testUUID(), testUUID(), testUUID()}
	rows := func(i int) []*generated.QueryInsertBetaNamesRow {
		return []*generated.QueryInsertBetaNamesRow{{Uuid: uuids[i], Name: "n"}}
	}
	tx, err := generated.NewCtxTx(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	for _, result := range []*generated.QueryInsertBetaNamesResult{
		generated.ExecInsertBetaNames(rows(0)),
		generated.ExecInsertBetaNamesCtx(t.Context(), rows(1)),
		generated.ExecInsertBetaNamesTx(tx, rows(2)),
		generated.ExecInsertBetaNamesCtxTx(t.Context(), tx, rows(3)),
	} {
		assertRowsAffected(t, result.Result, result.Error, 1)
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	for _, uuid := range uuids {
		stored := Beta.Entity{Uuid: uuid}
		result := stored.DBExists(Beta.NewQueryParams().WithWhere(Beta.FieldUuid))
		if result.Error != nil || !result.Exists || stored.Name != "n/n" {
			t.Fatalf("beta %s: exists=%t name=%q err=%v; want n/n", uuid, result.Exists, stored.Name, result.Error)
		}
	}
}

// TestExecRowsFailure fails the last row, so the call writes no row.
func TestExecRowsFailure(t *testing.T) {
	resetTables(t)
	rows := alphaRows(3000)
	rows[len(rows)-1].BigNumber = "abc"
	result := Alpha.ExecMergeAlphaRows(rows)
	sqlErr, ok := errors.AsType[*mysql.MySQLError](result.Error)
	if result.Result != nil || !ok || sqlErr.Number != mariaDBIncorrectValue {
		t.Fatalf("result=%v err=%v; want MariaDB error %d", result.Result, result.Error, mariaDBIncorrectValue)
	}
	assertTableCount(t, "alpha", 0)
}

func TestExecRowsTx(t *testing.T) {
	for _, tc := range []rowsTxEndCase{
		{name: "rollback", end: (*sql.Tx).Rollback, want: 0},
		{name: "commit", end: (*sql.Tx).Commit, want: 3000},
	} {
		resetTables(t)
		tx, err := generated.NewCtxTx(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		result := Alpha.ExecMergeAlphaRowsCtxTx(t.Context(), tx, alphaRows(3000))
		assertRowsAffected(t, result.Result, result.Error, 3000)
		assertTableCount(t, "alpha", 0)
		if err := tc.end(tx); err != nil {
			t.Fatalf("%s: %v", tc.name, err)
		}
		assertTableCount(t, "alpha", tc.want)
	}

	resetTables(t)
	tx, err := generated.NewCtxTx(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	rows := alphaRows(3000)
	rows[len(rows)-1].BigNumber = "abc"
	if result := Alpha.ExecMergeAlphaRowsTx(tx, rows); result.Result != nil || result.Error == nil {
		t.Fatalf("result=%v err=%v; want the last row to fail", result.Result, result.Error)
	}
	var written int
	if err := tx.QueryRowContext(t.Context(), "SELECT COUNT(*) FROM `alpha`").Scan(&written); err != nil {
		t.Fatal(err)
	}
	if written != 0 {
		t.Fatalf("caller's transaction holds %d rows after the failed statement, want 0", written)
	}
	if err := tx.Rollback(); err != nil {
		t.Fatal(err)
	}
	assertTableCount(t, "alpha", 0)
}

// TestExecRowsStatementsNotKept checks that calls of any size leave no
// statement prepared, on the pool or on the transaction's connection.
func TestExecRowsStatementsNotKept(t *testing.T) {
	resetTables(t)
	before := preparedStatements(t)
	tx, err := generated.NewCtxTx(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	for _, n := range []int{1, 7, 5000, 5003, 16383} {
		result := Alpha.ExecMergeAlphaRowsCtxTx(t.Context(), tx, alphaRows(n))
		assertRowsAffected(t, result.Result, result.Error, int64(n))
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	if after := preparedStatements(t); after > before {
		t.Fatalf("prepared statements grew from %d to %d", before, after)
	}
}

func TestExecRowsCanceledContext(t *testing.T) {
	resetTables(t)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	for _, n := range []int{3, 3000} {
		if result := Alpha.ExecMergeAlphaRowsCtx(ctx, alphaRows(n)); result.Result != nil || !errors.Is(result.Error, context.Canceled) {
			t.Fatalf("%d rows with a canceled context: result=%v err=%v", n, result.Result, result.Error)
		}
	}
	assertTableCount(t, "alpha", 0)
}

// alphaRows returns n new alpha rows; odd rows have an empty BigNumber.
func alphaRows(n int) []*Alpha.Entity {
	rows := make([]*Alpha.Entity, n)
	for i := range rows {
		rows[i] = &Alpha.Entity{Uuid: testUUID(), Animal: "animal-" + strconv.Itoa(i), TestField: "t" + strconv.Itoa(i)}
		if i%2 == 0 {
			rows[i].BigNumber = strconv.Itoa(i)
		}
	}
	return rows
}

func assertRowsAffected(t *testing.T, result sql.Result, err error, want int64) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
	affected, err := result.RowsAffected()
	if err != nil || affected != want {
		t.Fatalf("RowsAffected = %d, %v; want %d", affected, err, want)
	}
}

func assertTableCount(t *testing.T, table string, want int) {
	t.Helper()
	var count int
	if err := database.QueryRowContext(t.Context(), "SELECT COUNT(*) FROM `"+table+"`").Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != want {
		t.Fatalf("%s holds %d committed rows, want %d", table, count, want)
	}
}

// alphaRecord is an alpha row read with its NULLs.
type alphaRecord struct {
	animal    string
	bigNumber sql.NullString
	testField sql.NullString
}

func storedAlpha(t *testing.T, uuid string) alphaRecord {
	t.Helper()
	var record alphaRecord
	err := database.QueryRowContext(t.Context(), "SELECT `Animal`, `BigNumber`, `test_field` FROM `alpha` WHERE `Uuid` = ?", uuid).
		Scan(&record.animal, &record.bigNumber, &record.testField)
	if err != nil {
		t.Fatalf("read alpha %s: %v", uuid, err)
	}
	return record
}

func preparedStatements(t *testing.T) int {
	t.Helper()
	var name string
	var count int
	if err := database.QueryRowContext(t.Context(), "SHOW GLOBAL STATUS LIKE 'Prepared_stmt_count'").Scan(&name, &count); err != nil {
		t.Fatal(err)
	}
	return count
}

func resetTables(t *testing.T) {
	t.Helper()

	checkTruncate(t, "all_types", AllTypes.DBTruncate().Error)
	checkTruncate(t, "alpha", Alpha.DBTruncate().Error)
	checkTruncate(t, "beta", Beta.DBTruncate().Error)
}

func checkTruncate(t *testing.T, table string, err error) {
	t.Helper()
	if err != nil {
		t.Fatalf("truncate %s: %v", table, err)
	}
}

func testUUID() string {
	return fmt.Sprintf("00000000-0000-4000-8000-%012x", identifierSeed.Add(1))
}

func assertField(t *testing.T, name, got, want string) {
	t.Helper()
	if got != want {
		t.Errorf("%s mismatch: got %q, want %q", name, got, want)
	}
}
