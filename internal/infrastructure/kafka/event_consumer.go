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
	OnRevoked     func()
	OnInvalid     func(error)
}

type EventConsumer struct {
	client *kgo.Client
	cfg    ConsumerConfig
	tracer trace.Tracer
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
	revoked := func(context.Context, *kgo.Client, map[string][]int32) { settings.OnRevoked() }
	client, err := kgo.NewClient(
		kgo.SeedBrokers(settings.Brokers...),
		kgo.ConsumerGroup(settings.Group),
		kgo.ConsumeTopics(settings.Topic),
		kgo.DisableAutoCommit(),
		kgo.BlockRebalanceOnPoll(),
		kgo.OnPartitionsRevoked(revoked),
		kgo.OnPartitionsLost(revoked),
		kgo.ConsumeResetOffset(kgo.NewOffset().AtStart()),
	)
	if err != nil {
		return nil, fmt.Errorf("create consumer: %w", err)
	}
	return &EventConsumer{client: client, cfg: settings, tracer: tracer}, nil
}

func (c *EventConsumer) Run(ctx context.Context, handler BatchHandler) error {
	defer c.client.AllowRebalance()
	var pending pendingBatch
	for ctx.Err() == nil {
		c.poll(ctx, &pending)
		if pending.due(c.cfg.BatchSize, time.Now()) {
			if err := c.process(ctx, handler, &pending); err != nil {
				return err
			}
		}
		c.client.AllowRebalance()
	}
	return c.flushOnShutdown(handler, &pending)
}

func (c *EventConsumer) Close() {
	c.client.Close()
}

func (c *EventConsumer) poll(ctx context.Context, pending *pendingBatch) {
	wait := c.cfg.FlushInterval
	if len(pending.records) > 0 {
		wait = time.Until(pending.flushAt)
	}
	pollCtx, cancel := context.WithTimeout(ctx, wait)
	defer cancel()
	fetches := c.client.PollRecords(pollCtx, c.cfg.BatchSize-len(pending.records))
	fetches.EachRecord(func(record *kgo.Record) { c.add(pending, record) })
}

func (c *EventConsumer) add(pending *pendingBatch, record *kgo.Record) {
	if len(pending.records) == 0 {
		pending.flushAt = time.Now().Add(c.cfg.FlushInterval)
	}
	pending.records = append(pending.records, record)
	decoded, err := decode(record.Value)
	if err != nil {
		c.cfg.OnInvalid(err)
		return
	}
	pending.events = append(pending.events, decoded)
}

func (c *EventConsumer) process(ctx context.Context, handler BatchHandler, pending *pendingBatch) error {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), c.cfg.BatchTimeout)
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
	return c.process(context.Background(), handler, pending)
}

func (p pendingBatch) due(size int, now time.Time) bool {
	return len(p.records) >= size || (len(p.records) > 0 && !now.Before(p.flushAt))
}
