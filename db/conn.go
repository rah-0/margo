package db

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net"
	"runtime"
	"time"

	"github.com/go-sql-driver/mysql"

	"github.com/rah-0/margo/errs"
	"github.com/rah-0/margo/structs"
	"github.com/rah-0/margo/util"
)

// ConnectContext opens the configured database with cancellation support.
// When migrations are enabled, it creates the database if missing and enables
// whole-file SQL execution on the returned pool.
func ConnectContext(ctx context.Context, opts structs.ConnectionOptions, migrations bool) (*sql.DB, error) {
	cfg := mysql.NewConfig()
	// Return connection errors without the driver's default stderr logging.
	// This applies only to owned pools; borrowed pools keep caller configuration.
	cfg.Logger = &mysql.NopLogger{}
	cfg.User = opts.User
	cfg.Passwd = opts.Password
	cfg.Net = "tcp"
	cfg.Addr = net.JoinHostPort(opts.Host, opts.Port)

	if migrations {
		server, err := openConnection(ctx, cfg)
		if err != nil {
			return nil, fmt.Errorf(errs.FmtConnectDatabaseServer, err)
		}
		_, createErr := server.ExecContext(ctx, "CREATE DATABASE IF NOT EXISTS "+util.QuoteIdent(opts.Database))
		closeErr := server.Close()
		if createErr != nil {
			createErr = fmt.Errorf(errs.FmtCreateDatabase, opts.Database, createErr)
		}
		if closeErr != nil {
			closeErr = fmt.Errorf(errs.FmtCloseDatabaseServer, closeErr)
		}
		if err := errors.Join(createErr, closeErr); err != nil {
			return nil, err
		}
		cfg.MultiStatements = true
	}

	cfg.DBName = opts.Database
	return openConnection(ctx, cfg)
}

func openConnection(ctx context.Context, cfg *mysql.Config) (*sql.DB, error) {
	connector, err := mysql.NewConnector(cfg)
	if err != nil {
		return nil, fmt.Errorf(errs.FmtConfigureDatabaseConnection, err)
	}
	conn := sql.OpenDB(connector)

	conn.SetMaxIdleConns(runtime.NumCPU())
	conn.SetConnMaxLifetime(time.Minute * 5)
	conn.SetConnMaxIdleTime(time.Minute * 1)

	if err = conn.PingContext(ctx); err != nil {
		if closeErr := conn.Close(); closeErr != nil {
			err = errors.Join(err, fmt.Errorf(errs.FmtCloseDatabase, closeErr))
		}
		return nil, fmt.Errorf(errs.FmtPingDatabase, err)
	}

	return conn, nil
}
