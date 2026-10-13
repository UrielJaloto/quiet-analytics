package clickhouse

import (
	"context"
	"fmt"

	"github.com/ClickHouse/clickhouse-go/v2/lib/driver"
)

const eraseSiteEventsSQL = `ALTER TABLE events DELETE WHERE site_id = ? SETTINGS mutations_sync = 1`

type EventEraser struct {
	connection driver.Conn
}

func NewEventEraser(connection driver.Conn) *EventEraser {
	return &EventEraser{connection: connection}
}

func (e *EventEraser) EraseSite(ctx context.Context, siteID string) error {
	if err := e.connection.Exec(ctx, eraseSiteEventsSQL, siteID); err != nil {
		return fmt.Errorf("erase site events: %w", err)
	}
	return nil
}
