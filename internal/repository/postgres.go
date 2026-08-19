package repository

import (
	"context"
	"fmt"
	"github.com/jackc/pgx/v5/pgxpool"
)

// PostgresStore is intentionally small: the domain repository is interface based,
// while deployments can wire this pool to migrations without changing services.
type PostgresStore struct{ Pool *pgxpool.Pool }

func NewPostgresStore(ctx context.Context, dsn string) (*PostgresStore, error) {
	cfg, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		return nil, err
	}
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		return nil, err
	}
	return &PostgresStore{Pool: pool}, nil
}
func (p *PostgresStore) Close() {
	if p != nil && p.Pool != nil {
		p.Pool.Close()
	}
}
func (p *PostgresStore) Ping(ctx context.Context) error {
	if p == nil || p.Pool == nil {
		return fmt.Errorf("postgres pool is not configured")
	}
	return p.Pool.Ping(ctx)
}
