package db

import (
	"context"
	"database/sql"
	"fmt"

	"github.com/rah-0/margo/errs"
	"github.com/rah-0/margo/migrate"
	"github.com/rah-0/margo/structs"
)

// GetDbTablesContext lists application tables, excluding migration metadata.
func GetDbTablesContext(ctx context.Context, c *sql.DB, schema string) ([]string, error) {
	var tables []string

	rows, err := c.QueryContext(ctx, `
	SELECT table_name AS tableName
	FROM information_schema.tables
	WHERE table_schema = ?
	  AND table_type = 'BASE TABLE'
	  AND BINARY table_name <> ?
	ORDER BY table_name`,
		schema,
		migrate.TableName,
	)
	if err != nil {
		return tables, fmt.Errorf(errs.FmtQueryDatabaseTables, err)
	}
	defer rows.Close()

	for rows.Next() {
		var tableName string
		if err = rows.Scan(&tableName); err != nil {
			return tables, fmt.Errorf(errs.FmtScanDatabaseTableName, err)
		}
		tables = append(tables, tableName)
	}
	if err := rows.Err(); err != nil {
		return tables, fmt.Errorf(errs.FmtReadDatabaseTables, err)
	}

	return tables, nil
}

// GetDbTableFieldsContext reads the columns of a table with cancellation support.
func GetDbTableFieldsContext(ctx context.Context, c *sql.DB, schema, tableName string) ([]structs.TableField, error) {
	var tfs []structs.TableField
	rows, err := c.QueryContext(ctx, `
		SELECT 
			COLUMN_NAME as columnName,
			DATA_TYPE as dataType,
			COLUMN_TYPE as columnType
		FROM 
			INFORMATION_SCHEMA.COLUMNS
		WHERE 
			table_name = ?
				AND 
					table_schema = ?
		ORDER BY 
			ORDINAL_POSITION
	`, tableName, schema)
	if err != nil {
		return tfs, fmt.Errorf(errs.FmtQueryTableFields, tableName, err)
	}
	defer rows.Close()

	for rows.Next() {
		var columnName string
		var dataType string
		var columnType string

		if err = rows.Scan(&columnName, &dataType, &columnType); err != nil {
			return tfs, fmt.Errorf(errs.FmtScanTableFields, tableName, err)
		}

		tfs = append(tfs, structs.TableField{
			Name:       columnName,
			DataType:   dataType,
			ColumnType: columnType,
		})
	}
	if err := rows.Err(); err != nil {
		return tfs, fmt.Errorf(errs.FmtReadTableFields, tableName, err)
	}

	return tfs, nil
}
