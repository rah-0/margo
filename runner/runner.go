// Package runner applies MariaDB migrations and generates Go database bindings.
package runner

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"path/filepath"

	"github.com/rah-0/margo/conf"
	"github.com/rah-0/margo/db"
	"github.com/rah-0/margo/errs"
	"github.com/rah-0/margo/migrate"
	"github.com/rah-0/margo/query"
	"github.com/rah-0/margo/structs"
	"github.com/rah-0/margo/template"
)

// Run validates input roots and the output path, acquires a connection, applies
// migrations, loads queries, reads the tables and their columns, checks the
// queries against them with query.CheckMapAsTables, query.CheckResultTypes,
// and query.CheckResultTypeColumns and against the database with
// query.Verify, and generates bindings. A query that fails to load or to pass
// these checks stops Run before it writes any output. With no inputs or
// output it succeeds without any work.
// It never closes a caller-supplied DB or changes process configuration.
func Run(ctx context.Context, opts Options) (err error) {
	migrationsEnabled := opts.Inputs.Migrations != nil
	if opts.OutputPath == "" && opts.Inputs.Queries == nil && !migrationsEnabled {
		return nil
	}
	if err := opts.validate(ctx); err != nil {
		return fmt.Errorf(errs.FmtValidateOptions, err)
	}
	if err := ctx.Err(); err != nil {
		return err
	}

	conn := opts.DB
	var database string
	if opts.Connection != nil {
		// Defaults apply to a copy; callers may reuse their connection settings.
		settings := *opts.Connection
		if settings.Port == "" {
			settings.Port = conf.DefaultPort
		}
		database = settings.Database
		conn, err = db.ConnectContext(ctx, settings, migrationsEnabled)
		if err != nil {
			return fmt.Errorf(errs.FmtConnectDatabase, err)
		}
		defer func() {
			if closeErr := conn.Close(); closeErr != nil {
				err = errors.Join(err, fmt.Errorf(errs.FmtCloseDatabase, closeErr))
			}
		}()
	} else {
		var selected sql.NullString
		if err := conn.QueryRowContext(ctx, "SELECT DATABASE()").Scan(&selected); err != nil {
			return fmt.Errorf(errs.FmtReadSelectedDatabase, err)
		}
		if !selected.Valid || selected.String == "" {
			return errs.ErrDatabaseNotSelected
		}
		database = selected.String
	}

	if migrationsEnabled {
		if err := migrate.Run(ctx, migrate.Options{DB: conn, FS: opts.Inputs.Migrations}); err != nil {
			return fmt.Errorf(errs.FmtMigrateDatabase, err)
		}
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if opts.OutputPath == "" {
		return nil
	}

	var queries []structs.NamedQuery
	if opts.Inputs.Queries != nil {
		queries, err = query.Load(ctx, opts.Inputs.Queries)
		if err != nil {
			return fmt.Errorf(errs.FmtLoadQueries, err)
		}
	}
	// Reading the tables and their columns creates nothing, so the queries can
	// be checked against them before any output is written.
	tableNames, err := db.GetDbTablesContext(ctx, conn, database)
	if err != nil {
		return fmt.Errorf(errs.FmtReadDatabaseTables, err)
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	// Check MapAs first: a query that reads its missing MapAs table would
	// otherwise fail in Verify with the less precise errs.ErrQueryPrepare.
	if err := query.CheckMapAsTables(queries, tableNames); err != nil {
		return fmt.Errorf(errs.FmtVerifyQueries, err)
	}
	if err := query.CheckResultTypes(queries, tableNames); err != nil {
		return fmt.Errorf(errs.FmtVerifyQueries, err)
	}
	fields := make(map[string][]structs.TableField, len(tableNames)) // by table
	for _, tn := range tableNames {
		tfs, err := db.GetDbTableFieldsContext(ctx, conn, database, tn)
		if err != nil {
			return fmt.Errorf(errs.FmtReadTableFields, tn, err)
		}
		if err := query.CheckResultTypeColumns(queries, tn, tfs); err != nil {
			return fmt.Errorf(errs.FmtVerifyQueries, err)
		}
		fields[tn] = tfs
	}
	// Fail on SQL the database rejects before any output is written.
	if err := query.Verify(ctx, conn, queries); err != nil {
		return fmt.Errorf(errs.FmtVerifyQueries, err)
	}
	if err := ctx.Err(); err != nil {
		return err
	}

	renderer := template.Renderer{DBName: database, OutputPath: opts.OutputPath}
	if err = renderer.PathCreateOutputDir(); err != nil {
		return fmt.Errorf(errs.FmtCreateOutputDirectory, err)
	}
	// Resolve symlinks before joining child paths, which otherwise cleans away
	// parent components such as link/.. and can change the output destination.
	outputPath, err := filepath.EvalSymlinks(opts.OutputPath)
	if err != nil {
		return fmt.Errorf(errs.FmtResolveOutputDirectory, err)
	}
	renderer.OutputPath = outputPath

	if err = renderer.PathCreateDBDir(); err != nil {
		return fmt.Errorf(errs.FmtCreateDatabaseOutputDirectory, err)
	}

	if err = renderer.PathCreateTableDirs(tableNames); err != nil {
		return fmt.Errorf(errs.FmtCreateTableOutputDirectories, err)
	}
	if err := ctx.Err(); err != nil {
		return err
	}

	nqs, err := renderer.CreateGoFileQueries(tableNames, queries)
	if err != nil {
		return fmt.Errorf(errs.FmtCreateQueriesFile, err)
	}

	for _, tn := range tableNames {
		var tnqs []structs.NamedQuery
		for _, nq := range nqs {
			if nq.MapAs == tn {
				tnqs = append(tnqs, nq)
			}
		}

		if err := ctx.Err(); err != nil {
			return err
		}
		if err := renderer.CreateGoFileEntity(tn, fields[tn], tnqs); err != nil {
			return fmt.Errorf(errs.FmtCreateEntityFile, tn, err)
		}
	}

	return nil
}
