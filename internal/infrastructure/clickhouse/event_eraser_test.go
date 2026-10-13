//go:build integration

package clickhouse

import (
	"context"
	"strings"
	"testing"
	"time"

	siteservice "github.com/UrielJaloto/quiet-analytics/internal/services/site"
)

var _ siteservice.EventEraser = (*EventEraser)(nil)

func TestEraseSite_RemovesOnlyThatSite(t *testing.T) {
	connection := newTestConn(t)
	now := time.Now()
	writeFixtures(t, connection,
		fixture{id: 1, visitor: "a", at: now},
		fixture{id: 2, visitor: "b", at: now},
		fixture{id: 3, site: siteTwo, visitor: "c", at: now},
	)

	if err := NewEventEraser(connection).EraseSite(context.Background(), siteOne); err != nil {
		t.Fatalf("EraseSite = %v", err)
	}

	if one, two := countEvents(t, connection, siteOne), countEvents(t, connection, siteTwo); one != 0 || two != 1 {
		t.Errorf("rows after erase: site one %d, site two %d; want 0 and 1", one, two)
	}
}

func TestEraseSite_ClosedConn_ReturnsErr(t *testing.T) {
	err := NewEventEraser(closedConn(t)).EraseSite(context.Background(), siteOne)

	if err == nil || !strings.HasPrefix(err.Error(), "erase site events: ") {
		t.Errorf("EraseSite = %v, want an erase site events error", err)
	}
}
