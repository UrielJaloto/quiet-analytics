package kafka

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/twmb/franz-go/pkg/kgo"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/trace"

	"github.com/UrielJaloto/quiet-analytics/internal/domain/event"
)

var ErrNoBrokers = errors.New("no kafka brokers configured")

type Clock interface {
	Now() time.Time
}

type BatchHandler interface {
	Enrich(ctx context.Context, batch []event.Event) error
}

type ConsumerConfig struct {
	Brokers       []string
	Topic         string
	Group         string
	BatchSize     int
	FlushInterval time.Duration
	BatchTimeout  time.Duration
	Clock         Clock
	OnRevoked     func()
	OnInvalid     func(error)
}

type EventConsumer struct {
	client   *kgo.Client
	settings ConsumerConfig
	tracer   trace.Tracer
}

type pendingBatch struct {
	records []*kgo.Record
	events  []event.Event
	flushAt time.Time
}

func NewEventConsumer(settings ConsumerConfig, tracer trace.Tracer) (*EventConsumer, error) {
	if len(settings.Brokers) == 0 {
		return nil, fmt.Errorf("create consumer: %w", ErrNoBrokers)
	}
	return &EventConsumer{settings: settings, tracer: tracer}, nil
}

func (c *EventConsumer) Open(ctx context.Context) error {
	client, err := kgo.NewClient(c.clientOptions()...)
	if err != nil {
		return fmt.Errorf("create consumer: %w", err)
	}
	if err := client.Ping(ctx); err != nil {
		client.Close()
		return fmt.Errorf("reach kafka: %w", err)
	}
	c.client = client
	return nil
}

func (c *EventConsumer) Close() error {
	if c.client != nil {
		c.client.Close()
	}
	return nil
}

func (c *EventConsumer) clientOptions() []kgo.Opt {
	revoked := func(context.Context, *kgo.Client, map[string][]int32) { c.settings.OnRevoked() }
	return []kgo.Opt{
		kgo.SeedBrokers(c.settings.Brokers...),
		kgo.ConsumerGroup(c.settings.Group),
		kgo.ConsumeTopics(c.settings.Topic),
		kgo.DisableAutoCommit(),
		kgo.BlockRebalanceOnPoll(),
		kgo.OnPartitionsRevoked(revoked),
		kgo.OnPartitionsLost(revoked),
		kgo.ConsumeResetOffset(kgo.NewOffset().AtStart()),
	}
}

func (c *EventConsumer) Run(ctx context.Context, handler BatchHandler) error {
	defer c.client.AllowRebalance()
	var pending pendingBatch
	for ctx.Err() == nil {
		c.poll(ctx, &pending)
		if err := c.processDueBatch(ctx, handler, &pending); err != nil {
			return err
		}
		c.client.AllowRebalance()
	}
	return c.flushOnShutdown(handler, &pending)
}

func (c *EventConsumer) processDueBatch(ctx context.Context, handler BatchHandler, pending *pendingBatch) error {
	if !pending.due(c.settings.BatchSize, c.settings.Clock.Now()) {
		return nil
	}
	return c.processBatch(ctx, handler, pending)
}

func (c *EventConsumer) poll(ctx context.Context, pending *pendingBatch) {
	wait := c.settings.FlushInterval
	if len(pending.records) > 0 {
		wait = pending.flushAt.Sub(c.settings.Clock.Now())
	}
	pollCtx, cancel := context.WithTimeout(ctx, wait)
	defer cancel()
	fetches := c.client.PollRecords(pollCtx, c.settings.BatchSize-len(pending.records))
	fetches.EachRecord(func(record *kgo.Record) { c.add(pending, record) })
}

func (c *EventConsumer) add(pending *pendingBatch, record *kgo.Record) {
	if len(pending.records) == 0 {
		pending.flushAt = c.settings.Clock.Now().Add(c.settings.FlushInterval)
	}
	pending.records = append(pending.records, record)
	decoded, err := decode(record.Value)
	if err != nil {
		c.settings.OnInvalid(err)
		return
	}
	pending.events = append(pending.events, decoded)
}

func (c *EventConsumer) processBatch(ctx context.Context, handler BatchHandler, pending *pendingBatch) error {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), c.settings.BatchTimeout)
	defer cancel()
	ctx, span := c.tracer.Start(ctx, "kafka.process_batch", trace.WithAttributes(attribute.Int("batch.size", len(pending.events))))
	defer span.End()
	if err := handler.Enrich(ctx, pending.events); err != nil {
		return fmt.Errorf("enrich batch: %w", err)
	}
	if err := c.client.CommitRecords(ctx, pending.records...); err != nil {
		return fmt.Errorf("commit offsets: %w", err)
	}
	*pending = pendingBatch{}
	return nil
}

func (c *EventConsumer) flushOnShutdown(handler BatchHandler, pending *pendingBatch) error {
	if len(pending.records) == 0 {
		return nil
	}
	return c.processBatch(context.Background(), handler, pending)
}

func (p pendingBatch) due(size int, now time.Time) bool {
	return len(p.records) >= size || (len(p.records) > 0 && !now.Before(p.flushAt))
}
