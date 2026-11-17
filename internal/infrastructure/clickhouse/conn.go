package clickhouse

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/ClickHouse/clickhouse-go/v2"
	"github.com/ClickHouse/clickhouse-go/v2/lib/driver"
)

const (
	maximumOpenConnections = 20
	dialTimeout  = 5 * time.Second
)

type Conn = driver.Conn

func Open(ctx context.Context, dsn string) (Conn, error) {
	options, err := clickhouse.ParseDSN(dsn)
	if err != nil {
		return nil, fmt.Errorf("parse clickhouse url: %w", err)
	}
	options.MaxOpenConns = maximumOpenConnections
	options.DialTimeout = dialTimeout
	connection, err := clickhouse.Open(options)
	if err == nil {
		err = ping(ctx, connection)
	}
	if err != nil {
		return nil, fmt.Errorf("connect clickhouse: %w", err)
	}
	return connection, nil
}

func ping(ctx context.Context, connection driver.Conn) error {
	if err := connection.Ping(ctx); err != nil {
		return errors.Join(err, connection.Close())
	}
	return nil
}
