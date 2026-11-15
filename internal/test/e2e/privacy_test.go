//go:build integration

package e2e

import (
	"context"
	"fmt"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/twmb/franz-go/pkg/kgo"

	"github.com/UrielJaloto/quiet-analytics/internal/infrastructure/clickhouse"
)

const (
	probeIP        = "198.51.100.77"
	probeAgentName = "ProbeAgent"
	probeUserAgent = "Mozilla/5.0 ProbeAgent/9.9 Chrome/142.0.0.0"
)

func TestE2E_Privacy_NoIPOrUserAgentStored(t *testing.T) {
	t.Parallel()
	stack, owner := startWithOwner(t)
	for _, path := range []string{"/", "/private"} {
		if answer := sendHit(t, stack, probeIP, probeUserAgent, hitBody(owner.domain, "https://"+owner.domain+path, "")); answer.status != 202 {
			t.Fatalf("hit = %d", answer.status)
		}
	}
	waitForPageviews(t, stack, owner.key, owner.domain, 2)

	for _, probe := range []string{probeIP, probeAgentName} {
		for _, place := range postgresTextColumnsContaining(t, probe) {
			t.Errorf("postgres %s holds %q", place, probe)
		}
		for _, place := range eventColumnsContaining(t, probe) {
			t.Errorf("clickhouse events.%s holds %q", place, probe)
		}
		if records := topicRecords(t, valueOf(stack.env, "QUIET_KAFKA_TOPIC"), 2); strings.Contains(records, probe) {
			t.Errorf("topic records hold %q", probe)
		}
		if strings.Contains(stack.stdout.String(), probe) {
			t.Errorf("stdout holds %q", probe)
		}
	}
}

func TestE2E_RedeliveryIsDeduplicated(t *testing.T) {
	t.Parallel()
	environment := migratedEnvironment(t, "QUIET_ENRICH_BATCH_SIZE=1")
	setup := startProcess(t, environment, "api")
	owner := newOwner(t, setup)
	setup.stop(t)
	stack := startProcess(t, environment, "collector", "api")
	enricherEnvironment := append(append([]string{}, environment...), "QUIET_METRICS_ADDR="+freeAddr(t))
	enricher := startProcess(t, enricherEnvironment, "enricher")
	for index := 1; index <= 5; index++ {
		pageview(t, stack, fmt.Sprintf("203.0.113.%d", 40+index), owner.domain, "/")
	}
	siteID := siteIDOf(t, owner.domain)
	eventually(t, startTimeout, func() bool { return storedEvents(t, siteID) == 5 })
	before := aggregate(t, stack, owner.key, owner.domain, "")

	enricher.kill(t)
	restarted := startProcess(t, append(enricherEnvironment, "QUIET_KAFKA_GROUP="+uniqueName()), "enricher")

	eventually(t, startTimeout, func() bool { return metricValue(t, restarted, "quiet_events_enriched_total") == 5 })
	after := aggregate(t, stack, owner.key, owner.domain, "")
	if after["pageviews"] != 5 || after["visitors"] != before["visitors"] {
		t.Errorf("after redelivery %v, before %v; want 5 pageviews and the same visitors", after, before)
	}
}

func TestE2E_DeleteSiteErasesEvents(t *testing.T) {
	t.Parallel()
	stack, owner := startWithOwner(t)
	pageview(t, stack, "203.0.113.60", owner.domain, "/")
	waitForPageviews(t, stack, owner.key, owner.domain, 1)
	siteID := siteIDOf(t, owner.domain)

	owner.browser.get("/" + owner.domain + "/settings")
	if answer := owner.browser.postForm("/"+owner.domain+"/delete", url.Values{}); answer.status != 303 {
		t.Fatalf("delete = %d %s", answer.status, answer.body)
	}

	eventually(t, startTimeout, func() bool { return storedEvents(t, siteID) == 0 })
	dropped := `quiet_events_received_total{outcome="unknown_site"}`
	baseline := metricValue(t, stack, dropped)
	eventually(t, 35*time.Second, func() bool {
		sendHit(t, stack, "203.0.113.61", chromeDesktop, hitBody(owner.domain, "https://"+owner.domain+"/", ""))
		return metricValue(t, stack, dropped) > baseline
	})
}

func siteIDOf(t *testing.T, domain string) string {
	t.Helper()
	connection, err := pgx.Connect(context.Background(), databaseURL)
	if err != nil {
		t.Fatal(err)
	}
	defer connection.Close(context.Background())
	var id string
	if err := connection.QueryRow(context.Background(), "SELECT id::text FROM sites WHERE domain = $1", domain).Scan(&id); err != nil {
		t.Fatal(err)
	}
	return id
}

func storedEvents(t *testing.T, siteID string) uint64 {
	t.Helper()
	connection, err := clickhouse.Open(context.Background(), clickHouseURL)
	if err != nil {
		t.Fatal(err)
	}
	defer connection.Close()
	var count uint64
	if err := connection.QueryRow(context.Background(), "SELECT count() FROM events WHERE site_id = toUUID(?)", siteID).Scan(&count); err != nil {
		t.Fatal(err)
	}
	return count
}

func postgresTextColumnsContaining(t *testing.T, probe string) []string {
	t.Helper()
	ctx := context.Background()
	connection, err := pgx.Connect(ctx, databaseURL)
	if err != nil {
		t.Fatal(err)
	}
	defer connection.Close(ctx)
	rows, _ := connection.Query(ctx, `SELECT table_name, column_name FROM information_schema.columns
		WHERE table_schema = 'public' AND data_type IN ('text', 'character varying', 'character')`)
	columns, err := pgx.CollectRows(rows, pgx.RowToStructByPos[struct{ Table, Column string }])
	if err != nil || len(columns) == 0 {
		t.Fatalf("text columns = %v, %v", columns, err)
	}
	var found []string
	for _, column := range columns {
		var matches int
		query := fmt.Sprintf(`SELECT count(*) FROM %s WHERE position($1 in %s) > 0`, pgx.Identifier{column.Table}.Sanitize(), pgx.Identifier{column.Column}.Sanitize())
		if err := connection.QueryRow(ctx, query, probe).Scan(&matches); err != nil {
			t.Fatal(err)
		}
		if matches > 0 {
			found = append(found, column.Table+"."+column.Column)
		}
	}
	return found
}

func eventColumnsContaining(t *testing.T, probe string) []string {
	t.Helper()
	ctx := context.Background()
	connection, err := clickhouse.Open(ctx, clickHouseURL)
	if err != nil {
		t.Fatal(err)
	}
	defer connection.Close()
	rows, err := connection.Query(ctx, "SELECT name FROM system.columns WHERE database = currentDatabase() AND table = 'events' AND type LIKE '%String%'")
	if err != nil {
		t.Fatal(err)
	}
	var columns []string
	for rows.Next() {
		var name string
		rows.Scan(&name)
		columns = append(columns, name)
	}
	rows.Close()
	if len(columns) == 0 {
		t.Fatal("events has no String column")
	}
	var found []string
	for _, column := range columns {
		var matches uint64
		if err := connection.QueryRow(ctx, fmt.Sprintf("SELECT count() FROM events WHERE position(toString(`%s`), ?) > 0", column), probe).Scan(&matches); err != nil {
			t.Fatal(err)
		}
		if matches > 0 {
			found = append(found, column)
		}
	}
	return found
}

func topicRecords(t *testing.T, topic string, want int) string {
	t.Helper()
	client, err := kgo.NewClient(kgo.SeedBrokers(kafkaBrokers()...), kgo.ConsumerGroup(uniqueName()), kgo.ConsumeTopics(topic), kgo.ConsumeResetOffset(kgo.NewOffset().AtStart()))
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()
	ctx, cancel := context.WithTimeout(context.Background(), startTimeout)
	defer cancel()
	var records strings.Builder
	for seen := 0; seen < want; {
		fetches := client.PollFetches(ctx)
		if ctx.Err() != nil {
			t.Fatalf("read %d of %d records from %s", seen, want, topic)
		}
		fetches.EachRecord(func(record *kgo.Record) {
			seen++
			records.Write(record.Key)
			records.Write(record.Value)
		})
	}
	return records.String()
}
