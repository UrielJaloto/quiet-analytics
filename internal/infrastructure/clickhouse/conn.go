package clickhouse

import (
	"context"
	"fmt"
	"time"

	"github.com/ClickHouse/clickhouse-go/v2"
	"github.com/ClickHouse/clickhouse-go/v2/lib/driver"
)

const (
	maximumOpenConnections = 20
	dialTimeout            = 5 * time.Second
)

type Conn = driver.Conn

func NewConn(dsn string) (Conn, error) {
	options, err := clickhouse.ParseDSN(dsn)
	if err != nil {
		return nil, fmt.Errorf("parse clickhouse url: %w", err)
	}
	options.MaxOpenConns = maximumOpenConnections
	options.DialTimeout = dialTimeout
	return createConn(options)
}

func createConn(options *clickhouse.Options) (Conn, error) {
	connection, err := clickhouse.Open(options)
	if err != nil {
		return nil, fmt.Errorf("create clickhouse connection: %w", err)
	}
	return connection, nil
}

type Connection struct {
	connection Conn
}

func NewConnection(connection Conn) *Connection {
	return &Connection{connection: connection}
}

func (c *Connection) Open(ctx context.Context) error {
	if err := c.connection.Ping(ctx); err != nil {
		return fmt.Errorf("connect clickhouse: %w", err)
	}
	return nil
}

func (c *Connection) Close() error {
	return c.connection.Close()
}
