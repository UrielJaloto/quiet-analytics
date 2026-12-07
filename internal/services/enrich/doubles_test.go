package enrich

import (
	"context"
	"strconv"
	"time"

	"github.com/UrielJaloto/quiet-analytics/internal/domain/event"
	"github.com/UrielJaloto/quiet-analytics/internal/domain/session"
)

type storeFake map[string]session.Session

func (s storeFake) Find(key string) (session.Session, bool) {
	found, isFound := s[key]
	return found, isFound
}

func (s storeFake) Put(key string, value session.Session) {
	s[key] = value
}

func (s storeFake) Sweep(idleBefore time.Time) int {
	removed := 0
	for key, value := range s {
		if value.LastSeen.Before(idleBefore) {
			delete(s, key)
			removed++
		}
	}
	return removed
}

func (s storeFake) Len() int {
	return len(s)
}

type writerSpy struct {
	err     error
	batches [][]event.EnrichedEvent
}

func (w *writerSpy) Write(_ context.Context, batch []event.EnrichedEvent) error {
	w.batches = append(w.batches, batch)
	return w.err
}

type idSequence struct {
	index int
}

func (s *idSequence) NewID() string {
	s.index++
	return "s-" + strconv.Itoa(s.index)
}
