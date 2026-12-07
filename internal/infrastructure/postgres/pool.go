package postgres

import (
	"cmp"
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

const (
	maximumConnections = 20
	connectTimeout     = 10 * time.Second
	pingTimeout        = 5 * time.Second
)

func NewPool(databaseURL string, tracer pgx.QueryTracer) (*pgxpool.Pool, error) {
	poolConfig, err := pgxpool.ParseConfig(databaseURL)
	if err != nil {
		return nil, fmt.Errorf("parse database url: %w", err)
	}
	poolConfig.MaxConns = maximumConnections
	poolConfig.ConnConfig.ConnectTimeout = cmp.Or(poolConfig.ConnConfig.ConnectTimeout, connectTimeout)
	if tracer != nil {
		poolConfig.ConnConfig.Tracer = tracer
	}
	return createPool(poolConfig)
}

func createPool(poolConfig *pgxpool.Config) (*pgxpool.Pool, error) {
	pool, err := pgxpool.NewWithConfig(context.Background(), poolConfig)
	if err != nil {
		return nil, fmt.Errorf("create postgres pool: %w", err)
	}
	return pool, nil
}

type Connection struct {
	pool *pgxpool.Pool
}

func NewConnection(pool *pgxpool.Pool) *Connection {
	return &Connection{pool: pool}
}

func (c *Connection) Open(ctx context.Context) error {
	pingContext, cancel := context.WithTimeout(ctx, pingTimeout)
	defer cancel()
	if err := c.pool.Ping(pingContext); err != nil {
		return fmt.Errorf("connect postgres: %w", err)
	}
	return nil
}

func (c *Connection) Close() error {
	c.pool.Close()
	return nil
}
