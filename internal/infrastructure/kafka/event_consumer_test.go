//go:build integration

package kafka

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/twmb/franz-go/pkg/kgo"

	"github.com/UrielJaloto/quiet-analytics/internal/domain/event"
)

type wallClock struct{}

func (wallClock) Now() time.Time {
	return time.Now()
}

type batchSpy struct {
	mutex   sync.Mutex
	batches [][]event.Event
	err     error
	onCall  func()
	events  chan int
}

func newBatchSpy() *batchSpy {
	return &batchSpy{events: make(chan int, 100)}
}

func (s *batchSpy) Enrich(_ context.Context, batch []event.Event) error {
	s.mutex.Lock()
	s.batches = append(s.batches, batch)
	s.mutex.Unlock()
	if s.onCall != nil {
		s.onCall()
	}
	s.events <- len(batch)
	return s.err
}

func (s *batchSpy) sizes() []int {
	s.mutex.Lock()
	defer s.mutex.Unlock()
	sizes := make([]int, 0, len(s.batches))
	for _, batch := range s.batches {
		sizes = append(sizes, len(batch))
	}
	return sizes
}

func (s *batchSpy) waitFor(t *testing.T, total int, within time.Duration) {
	t.Helper()
	deadline := time.After(within)
	for received := 0; received < total; {
		select {
		case size := <-s.events:
			received += size
		case <-deadline:
			t.Fatalf("received %d events within %s, want %d", received, within, total)
		}
	}
}

type runningConsumer struct {
	consumer *EventConsumer
	cancel   context.CancelFunc
	done     chan error
}

func (r runningConsumer) stop(t *testing.T) error {
	t.Helper()
	r.cancel()
	select {
	case err := <-r.done:
		return err
	case <-time.After(20 * time.Second):
		t.Fatal("Run did not return after cancel")
		return nil
	}
}

func consumerConfig(topic, group string, size int, interval time.Duration) ConsumerConfig {
	return ConsumerConfig{
		Brokers: testBrokers(), Topic: topic, Group: group, BatchSize: size, FlushInterval: interval,
		BatchTimeout: 10 * time.Second, Clock: wallClock{},
		OnRevoked: func() {}, OnInvalid: func(error) {},
	}
}

func openConsumer(t *testing.T, settings ConsumerConfig) *EventConsumer {
	t.Helper()
	consumer, err := NewEventConsumer(settings, testTracer)
	if err != nil {
		t.Fatalf("NewEventConsumer = %v", err)
	}
	t.Cleanup(func() { consumer.Close() })
	if err := consumer.Open(context.Background()); err != nil {
		t.Fatalf("Open = %v", err)
	}
	return consumer
}

func startConsumer(t *testing.T, settings ConsumerConfig, handler BatchHandler) runningConsumer {
	t.Helper()
	consumer := openConsumer(t, settings)
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	done := make(chan error, 1)
	go func() { done <- consumer.Run(ctx, handler) }()
	return runningConsumer{consumer: consumer, cancel: cancel, done: done}
}

func produceRaw(t *testing.T, topic string, values ...[]byte) {
	t.Helper()
	client, err := kgo.NewClient(kgo.SeedBrokers(testBrokers()...), kgo.DefaultProduceTopic(topic))
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()
	for _, value := range values {
		if err := client.ProduceSync(context.Background(), &kgo.Record{Key: []byte("s1:v"), Value: value}).FirstErr(); err != nil {
			t.Fatal(err)
		}
	}
}

func produceEvents(t *testing.T, topic string, count int) {
	t.Helper()
	values := make([][]byte, 0, count)
	for range count {
		values = append(values, toRecord(completeEvent()).encode())
	}
	produceRaw(t, topic, values...)
}

func expectNothingRedelivered(t *testing.T, topic, group string) {
	t.Helper()
	spy := newBatchSpy()
	running := startConsumer(t, consumerConfig(topic, group, 10, 200*time.Millisecond), spy)
	time.Sleep(6 * time.Second)
	if err := running.stop(t); err != nil || len(spy.sizes()) != 0 {
		t.Errorf("second consumer got batches %v, %v; want none", spy.sizes(), err)
	}
}

func TestRun_BatchBySize(t *testing.T) {
	topic := newTestTopic(t, 1)
	produceEvents(t, topic, 5)
	spy := newBatchSpy()
	running := startConsumer(t, consumerConfig(topic, uniqueName(t), 2, time.Second), spy)

	spy.waitFor(t, 5, 20*time.Second)
	running.stop(t)

	for _, size := range spy.sizes() {
		if size > 2 {
			t.Errorf("batch sizes = %v, want none larger than 2", spy.sizes())
		}
	}
}

func TestRun_FlushByInterval(t *testing.T) {
	topic := newTestTopic(t, 1)
	spy := newBatchSpy()
	running := startConsumer(t, consumerConfig(topic, uniqueName(t), 1000, 200*time.Millisecond), spy)
	defer running.stop(t)
	time.Sleep(4 * time.Second)

	produceEvents(t, topic, 1)

	spy.waitFor(t, 1, 3*time.Second)
}

func TestRun_CommitsAfterSuccess(t *testing.T) {
	topic := newTestTopic(t, 1)
	group := uniqueName(t)
	produceEvents(t, topic, 3)
	spy := newBatchSpy()
	running := startConsumer(t, consumerConfig(topic, group, 3, time.Second), spy)

	spy.waitFor(t, 3, 20*time.Second)
	waitCommitted(t, topic, group, 3)
	if err := running.stop(t); err != nil {
		t.Fatalf("Run = %v", err)
	}

	expectNothingRedelivered(t, topic, group)
}

func TestRun_HandlerFails_NoCommit(t *testing.T) {
	topic := newTestTopic(t, 1)
	group := uniqueName(t)
	produceEvents(t, topic, 3)
	failing := newBatchSpy()
	failing.err = errors.New("x")
	running := startConsumer(t, consumerConfig(topic, group, 3, time.Second), failing)

	select {
	case err := <-running.done:
		if err == nil || err.Error() != "enrich batch: x" {
			t.Fatalf("Run = %v, want enrich batch: x", err)
		}
	case <-time.After(20 * time.Second):
		t.Fatal("Run did not fail")
	}
	running.consumer.Close()

	retry := newBatchSpy()
	second := startConsumer(t, consumerConfig(topic, group, 3, time.Second), retry)
	retry.waitFor(t, 3, 20*time.Second)
	second.stop(t)
}

func TestRun_InvalidRecord_Skipped(t *testing.T) {
	topic := newTestTopic(t, 1)
	produceRaw(t, topic, []byte("{"), toRecord(completeEvent()).encode())
	invalid := make(chan error, 10)
	settings := consumerConfig(topic, uniqueName(t), 2, time.Second)
	settings.OnInvalid = func(err error) { invalid <- err }
	spy := newBatchSpy()
	running := startConsumer(t, settings, spy)

	spy.waitFor(t, 1, 20*time.Second)
	running.stop(t)

	if len(invalid) != 1 {
		t.Errorf("OnInvalid calls = %d, want 1", len(invalid))
	}
	if err := <-invalid; !strings.HasPrefix(err.Error(), "decode event: ") {
		t.Errorf("OnInvalid error = %v, want a decode event error", err)
	}
}

func TestRun_ShutdownFlushes(t *testing.T) {
	topic := newTestTopic(t, 1)
	group := uniqueName(t)
	produceEvents(t, topic, 2)
	spy := newBatchSpy()
	running := startConsumer(t, consumerConfig(topic, group, 10, 30*time.Second), spy)
	time.Sleep(8 * time.Second)

	if err := running.stop(t); err != nil {
		t.Fatalf("Run = %v", err)
	}

	if sizes := spy.sizes(); len(sizes) != 1 || sizes[0] != 2 {
		t.Fatalf("batches = %v, want one batch of 2 on shutdown", sizes)
	}
	expectNothingRedelivered(t, topic, group)
}

func TestRun_CancelDuringBatch_CommitsIt(t *testing.T) {
	topic := newTestTopic(t, 1)
	group := uniqueName(t)
	produceEvents(t, topic, 1)
	spy := newBatchSpy()
	consumer := openConsumer(t, consumerConfig(topic, group, 1, time.Second))
	ctx, cancel := context.WithCancel(context.Background())
	spy.onCall = cancel

	if err := consumer.Run(ctx, spy); err != nil {
		t.Fatalf("Run = %v, want nil", err)
	}

	expectNothingRedelivered(t, topic, group)
}

func TestRun_CommitFails_ReturnsErr(t *testing.T) {
	topic := newTestTopic(t, 1)
	produceEvents(t, topic, 1)
	spy := newBatchSpy()
	settings := consumerConfig(topic, uniqueName(t), 1, time.Second)
	settings.BatchTimeout = 50 * time.Millisecond
	consumer := openConsumer(t, settings)
	spy.onCall = func() { time.Sleep(4 * settings.BatchTimeout) }

	err := consumer.Run(context.Background(), spy)

	if err == nil || !strings.HasPrefix(err.Error(), "commit offsets: ") {
		t.Errorf("Run = %v, want a commit offsets error", err)
	}
}

func TestRun_RevokeCallsOnRevoked(t *testing.T) {
	topic := newTestTopic(t, 2)
	group := uniqueName(t)
	revoked := make(chan struct{}, 10)
	first := consumerConfig(topic, group, 10, 200*time.Millisecond)
	first.OnRevoked = func() { revoked <- struct{}{} }
	running := startConsumer(t, first, newBatchSpy())
	time.Sleep(5 * time.Second)

	second := startConsumer(t, consumerConfig(topic, group, 10, 200*time.Millisecond), newBatchSpy())

	select {
	case <-revoked:
	case <-time.After(30 * time.Second):
		t.Error("OnRevoked was not called after a second member joined")
	}
	second.stop(t)
	running.stop(t)
}

func TestNewEventConsumer_NoBrokers(t *testing.T) {
	settings := consumerConfig("events", "quiet", 1, time.Second)
	settings.Brokers = nil

	if _, err := NewEventConsumer(settings, testTracer); !errors.Is(err, ErrNoBrokers) {
		t.Errorf("NewEventConsumer = %v, want ErrNoBrokers", err)
	}
}

func TestEventConsumer_Open_BadAddress(t *testing.T) {
	settings := consumerConfig("events", "quiet", 1, time.Second)
	settings.Brokers = []string{"localhost:notaport"}
	consumer, err := NewEventConsumer(settings, testTracer)
	if err != nil {
		t.Fatal(err)
	}

	if err := consumer.Open(context.Background()); err == nil || !strings.HasPrefix(err.Error(), "create consumer: ") || consumer.Close() != nil {
		t.Errorf("Open = %v, want a create consumer error", err)
	}
}

func waitCommitted(t *testing.T, topic, group string, offset int64) {
	t.Helper()
	admin := adminClient(t)
	deadline := time.Now().Add(20 * time.Second)
	for time.Now().Before(deadline) {
		offsets, err := admin.FetchOffsets(context.Background(), group)
		if committed, ok := offsets.Lookup(topic, 0); err == nil && ok && committed.At == offset {
			return
		}
		time.Sleep(100 * time.Millisecond)
	}
	t.Fatalf("group %s did not commit offset %d", group, offset)
}

func TestEventConsumer_OpenAndClose(t *testing.T) {
	consumer, err := NewEventConsumer(consumerConfig(newTestTopic(t, 1), uniqueName(t), 1, time.Second), testTracer)
	if err != nil {
		t.Fatal(err)
	}

	if err := consumer.Open(context.Background()); err != nil {
		t.Errorf("Open = %v, want nil", err)
	}
	if err := consumer.Close(); err != nil {
		t.Errorf("Close = %v, want nil", err)
	}
}

func TestEventConsumer_Open_Unreachable_ReturnsErr(t *testing.T) {
	config := consumerConfig("events", uniqueName(t), 1, time.Second)
	config.Brokers = []string{"127.0.0.1:1"}
	consumer, err := NewEventConsumer(config, testTracer)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { consumer.Close() })
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	if err := consumer.Open(ctx); err == nil || !strings.HasPrefix(err.Error(), "reach kafka: ") {
		t.Errorf("Open = %v, want a reach kafka error", err)
	}
}
