package runtime

import (
	"context"
	"fmt"
	"sync"
	"time"
)

type journal struct {
	mutex   sync.Mutex
	entries []string
}

func (j *journal) add(entry string) {
	j.mutex.Lock()
	defer j.mutex.Unlock()
	j.entries = append(j.entries, entry)
}

func (j *journal) list() []string {
	j.mutex.Lock()
	defer j.mutex.Unlock()
	return append([]string(nil), j.entries...)
}

type resourceSpy struct {
	name     string
	journal  *journal
	openErr  error
	closeErr error
}

func (r *resourceSpy) Open(context.Context) error {
	r.journal.add("open " + r.name)
	return r.openErr
}

func (r *resourceSpy) Close() error {
	r.journal.add("close " + r.name)
	return r.closeErr
}

type manualClock struct {
	ticks chan time.Time
}

func newManualClock() *manualClock {
	return &manualClock{ticks: make(chan time.Time)}
}

func (c *manualClock) Tick(context.Context, time.Duration) <-chan time.Time {
	return c.ticks
}

type loggerSpy struct {
	journal *journal
}

func (l loggerSpy) Error(message string, arguments ...any) {
	l.journal.add(fmt.Sprint(append([]any{message}, arguments...)...))
}

type migratorStub struct {
	count int
	err   error
}

func (m migratorStub) Migrate(context.Context) (int, error) {
	return m.count, m.err
}

type topicStub struct {
	created bool
	err     error
}

func (t topicStub) CreateTopic(context.Context) (bool, error) {
	return t.created, t.err
}

func waitForCancel(ctx context.Context) error {
	<-ctx.Done()
	return nil
}
