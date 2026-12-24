// Package app connects the examples to their database.
package app

import (
	"context"
	"database/sql"
	"errors"

	"github.com/go-sql-driver/mysql"

	appdb "github.com/rah-0/margo/examples/app/generated/App"
	"github.com/rah-0/margo/examples/app/migrations"
	"github.com/rah-0/margo/migrate"
)

// DefaultPort is the port of the MariaDB container that examples/README.md
// starts.
const DefaultPort = "3307"

// Open connects to that container's app database, applies the migrations, and
// passes the pool to the generated packages. The caller closes the pool.
func Open(ctx context.Context, port string) (*sql.DB, error) {
	config := mysql.NewConfig()
	config.User = "root"
	config.Passwd = "margo"
	config.Net = "tcp"
	config.Addr = "127.0.0.1:" + port
	config.DBName = "app"
	config.MultiStatements = true // Migrations need it.
	connector, err := mysql.NewConnector(config)
	if err != nil {
		return nil, err
	}
	database := sql.OpenDB(connector)
	if err := migrate.Run(ctx, migrate.Options{DB: database, FS: migrations.Files}); err != nil {
		return nil, errors.Join(err, database.Close())
	}
	if err := appdb.SetDB(database); err != nil {
		return nil, errors.Join(err, database.Close())
	}
	return database, nil
}
