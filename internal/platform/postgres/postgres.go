package postgres

import (
	"context"
	"database/sql"
	"errors"
	"io/fs"

	"github.com/jackc/pgx/v5/pgxpool"
	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"
)

// Open builds a PostgreSQL pool. Readiness checks whether it can reach the database.
func Open(ctx context.Context, url string) (*pgxpool.Pool, error) {
	cfg, err := pgxpool.ParseConfig(url)
	if err != nil {
		return nil, errors.New("invalid DATABASE_URL")
	}
	return pgxpool.NewWithConfig(ctx, cfg)
}

// Migrate applies pending Goose migrations using pgx's database/sql adapter.
func Migrate(ctx context.Context, url string, files fs.FS) (int, error) {
	conn, err := sql.Open("pgx", url)
	if err != nil {
		return 0, errors.New("invalid migration database configuration")
	}
	defer conn.Close()

	provider, err := goose.NewProvider(goose.DialectPostgres, conn, files)
	if err != nil {
		return 0, err
	}
	applied, err := provider.Up(ctx)
	return len(applied), err
}
