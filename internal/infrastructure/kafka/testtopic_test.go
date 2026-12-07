//go:build integration

package kafka

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/twmb/franz-go/pkg/kadm"
	"github.com/twmb/franz-go/pkg/kgo"
	"go.opentelemetry.io/otel/trace/noop"
)

const defaultTestBrokers = "localhost:9092"

var testTracer = noop.NewTracerProvider().Tracer("")

func testBrokers() []string {
	if value := os.Getenv("QUIET_TEST_KAFKA_BROKERS"); value != "" {
		return strings.Split(value, ",")
	}
	return []string{defaultTestBrokers}
}

func uniqueName(t *testing.T) string {
	t.Helper()
	raw := make([]byte, 8)
	if _, err := rand.Read(raw); err != nil {
		t.Fatal(err)
	}
	return "quiet_test_" + hex.EncodeToString(raw)
}

func adminClient(t *testing.T) *kadm.Client {
	t.Helper()
	client, err := kgo.NewClient(kgo.SeedBrokers(testBrokers()...))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(client.Close)
	return kadm.NewClient(client)
}

func newTestTopic(t *testing.T, partitions int32) string {
	t.Helper()
	topic := uniqueName(t)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if _, err := NewTopicCreator(testBrokers(), topic, partitions).CreateTopic(ctx); err != nil {
		t.Fatalf("CreateTopic = %v", err)
	}
	admin := adminClient(t)
	t.Cleanup(func() { admin.DeleteTopics(context.Background(), topic) })
	return topic
}

func consumeRecords(t *testing.T, topic string, count int) []*kgo.Record {
	t.Helper()
	client, err := kgo.NewClient(kgo.SeedBrokers(testBrokers()...), kgo.ConsumeTopics(topic), kgo.ConsumeResetOffset(kgo.NewOffset().AtStart()))
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	var records []*kgo.Record
	for len(records) < count && ctx.Err() == nil {
		records = append(records, client.PollFetches(ctx).Records()...)
	}
	if len(records) < count {
		t.Fatalf("consumed %d records, want %d", len(records), count)
	}
	return records
}
