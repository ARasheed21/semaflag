// Package store keeps projects, flags and their history in PostgreSQL.
package store

import (
	"context"
	"database/sql"
	"embed"
	"errors"
	"io/fs"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	_ "github.com/jackc/pgx/v5/stdlib" // lets goose open the database as "pgx"
	"github.com/pressly/goose/v3"
	"github.com/pressly/goose/v3/lock"

	"github.com/ARasheed21/semaflag/internal/store/queries"
)

// The SQL files are built into the program, so it can never run with the wrong
// ones.
//
//go:embed migrations/*.sql
var migrationFiles embed.FS

// Migrate brings the tables up to date and returns the version they are at.
// It needs a direct connection, because it takes a lock for the whole session
// so that two deployments cannot change the tables together.
func Migrate(ctx context.Context, databaseURL string) (version int64, err error) {
	files, err := fs.Sub(migrationFiles, "migrations")
	if err != nil {
		return 0, err
	}
	db, err := sql.Open("pgx", databaseURL)
	if err != nil {
		return 0, err
	}
	defer func() { err = errors.Join(err, db.Close()) }()

	locker, err := lock.NewPostgresSessionLocker()
	if err != nil {
		return 0, err
	}
	migrations, err := goose.NewProvider(goose.DialectPostgres, db, files, goose.WithSessionLocker(locker))
	if err != nil {
		return 0, err
	}
	if _, err := migrations.Up(ctx); err != nil {
		return 0, err
	}
	return migrations.GetDBVersion(ctx)
}

// Store reads and changes the saved data.
type Store struct {
	pool    *pgxpool.Pool
	queries *queries.Queries
}

// Open prepares connections and checks that the database answers.
func Open(ctx context.Context, databaseURL string) (*Store, error) {
	config, err := pgxpool.ParseConfig(databaseURL)
	if err != nil {
		return nil, err
	}
	config.MaxConns = 5
	config.MaxConnIdleTime = time.Minute // the service is idle most of the day

	pool, err := pgxpool.NewWithConfig(ctx, config)
	if err != nil {
		return nil, err
	}
	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		return nil, err
	}
	return &Store{pool: pool, queries: queries.New(pool)}, nil
}

// Close waits for running queries and closes every connection.
func (s *Store) Close() { s.pool.Close() }

// Environments lists every environment of every project.
func (s *Store) Environments(ctx context.Context) ([]queries.ListEnvironmentsRow, error) {
	return s.queries.ListEnvironments(ctx)
}
