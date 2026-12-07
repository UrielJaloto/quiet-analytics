//go:build integration

package kafka

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/UrielJaloto/quiet-analytics/internal/domain/event"
	"github.com/UrielJaloto/quiet-analytics/internal/services/ingest"
)

var _ ingest.EventPublisher = (*EventPublisher)(nil)

type fixedID string

func (id fixedID) NewID() string {
	return string(id)
}

func newTestPublisher(t *testing.T, brokers []string, topic string) *EventPublisher {
	t.Helper()
	publisher, err := NewEventPublisher(brokers, topic, fixedID("0190a0b0-0000-7000-8000-00000000abcd"), testTracer)
	if err != nil {
		t.Fatalf("NewEventPublisher = %v", err)
	}
	t.Cleanup(func() { publisher.Close() })
	return publisher
}

func TestPublish_StampsIDAndKey(t *testing.T) {
	topic := newTestTopic(t, 1)
	publisher := newTestPublisher(t, testBrokers(), topic)
	published := completeEvent()
	published.ID = ""
	published.Timestamp = time.Date(2026, 11, 3, 12, 0, 0, 123456000, time.UTC)

	if err := publisher.Publish(context.Background(), published); err != nil {
		t.Fatalf("Publish = %v", err)
	}

	consumed := consumeRecords(t, topic, 1)[0]
	decoded, err := decode(consumed.Value)
	if string(consumed.Key) != "s1:"+string(published.Visitor) || err != nil {
		t.Errorf("key = %s, %v; want s1:<visitor>", consumed.Key, err)
	}
	if decoded.ID != "0190a0b0-0000-7000-8000-00000000abcd" || decoded.Timestamp.Nanosecond() != 123000000 {
		t.Errorf("decoded = %+v, want the stub id and milliseconds only", decoded)
	}
}

func TestPublish_SameVisitorSamePartition(t *testing.T) {
	topic := newTestTopic(t, 6)
	publisher := newTestPublisher(t, testBrokers(), topic)
	for range 20 {
		if err := publisher.Publish(context.Background(), completeEvent()); err != nil {
			t.Fatal(err)
		}
	}

	partitions := map[int32]bool{}
	for _, consumed := range consumeRecords(t, topic, 20) {
		partitions[consumed.Partition] = true
	}
	if len(partitions) != 1 {
		t.Errorf("partitions used = %v, want one", partitions)
	}
}

func TestPublish_Unreachable_ReturnsErr(t *testing.T) {
	publisher := newTestPublisher(t, []string{"127.0.0.1:1"}, uniqueName(t))
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	err := publisher.Publish(ctx, event.Event{SiteID: "s1"})

	if err == nil || !strings.HasPrefix(err.Error(), "produce event: ") {
		t.Errorf("Publish = %v, want a produce event error", err)
	}
}

func TestNewEventPublisher_BadBroker_ReturnsErr(t *testing.T) {
	_, err := NewEventPublisher([]string{"localhost:notaport"}, "events", fixedID("x"), testTracer)

	if err == nil || !strings.HasPrefix(err.Error(), "create producer: ") {
		t.Errorf("NewEventPublisher = %v, want a create producer error", err)
	}
}

func TestEventPublisher_OpenAndClose(t *testing.T) {
	publisher, err := NewEventPublisher(testBrokers(), newTestTopic(t, 1), fixedID("id"), testTracer)
	if err != nil {
		t.Fatal(err)
	}

	if err := publisher.Open(context.Background()); err != nil {
		t.Errorf("Open = %v, want nil", err)
	}
	if err := publisher.Close(); err != nil {
		t.Errorf("Close = %v, want nil", err)
	}
}

func TestEventPublisher_Open_Unreachable_ReturnsErr(t *testing.T) {
	publisher := newTestPublisher(t, []string{"127.0.0.1:1"}, "events")
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	if err := publisher.Open(ctx); err == nil || !strings.HasPrefix(err.Error(), "reach kafka: ") {
		t.Errorf("Open = %v, want a reach kafka error", err)
	}
}
