package kafka

import (
	"context"
	"fmt"
	"time"

	"github.com/twmb/franz-go/pkg/kgo"
	"go.opentelemetry.io/otel/trace"

	"github.com/UrielJaloto/quiet-analytics/internal/domain/event"
)

const (
	producerLinger = 5 * time.Millisecond
	flushTimeout   = 10 * time.Second
)

type IDGenerator interface {
	NewID() string
}

type EventPublisher struct {
	client *kgo.Client
	ids    IDGenerator
	tracer trace.Tracer
}

func NewEventPublisher(brokers []string, topic string, ids IDGenerator, tracer trace.Tracer) (*EventPublisher, error) {
	client, err := kgo.NewClient(
		kgo.SeedBrokers(brokers...),
		kgo.DefaultProduceTopic(topic),
		kgo.ProducerLinger(producerLinger),
		kgo.RequiredAcks(kgo.AllISRAcks()),
		kgo.RecordPartitioner(kgo.StickyKeyPartitioner(nil)),
	)
	if err != nil {
		return nil, fmt.Errorf("create producer: %w", err)
	}
	return &EventPublisher{client: client, ids: ids, tracer: tracer}, nil
}

func (p *EventPublisher) Publish(ctx context.Context, incoming event.Event) error {
	ctx, span := p.tracer.Start(ctx, "kafka.produce")
	defer span.End()
	incoming.ID = p.ids.NewID()
	incoming.Timestamp = incoming.Timestamp.UTC().Truncate(time.Millisecond)
	message := &kgo.Record{Key: []byte(incoming.Key()), Value: toRecord(incoming).encode()}
	if err := p.client.ProduceSync(ctx, message).FirstErr(); err != nil {
		return fmt.Errorf("produce event: %w", err)
	}
	return nil
}

func (p *EventPublisher) Open(ctx context.Context) error {
	if err := p.client.Ping(ctx); err != nil {
		return fmt.Errorf("reach kafka: %w", err)
	}
	return nil
}

func (p *EventPublisher) Close() error {
	ctx, cancel := context.WithTimeout(context.Background(), flushTimeout)
	defer cancel()
	flushed := p.client.Flush(ctx)
	p.client.Close()
	return flushed
}
