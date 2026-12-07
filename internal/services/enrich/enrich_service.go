package enrich

import (
	"context"
	"fmt"
	"time"

	"github.com/UrielJaloto/quiet-analytics/internal/domain/event"
	"github.com/UrielJaloto/quiet-analytics/internal/domain/session"
)

type SessionStore interface {
	Find(key string) (session.Session, bool)
	Put(key string, s session.Session)
	Sweep(idleBefore time.Time) int
	Len() int
}

type EventWriter interface {
	Write(ctx context.Context, batch []event.EnrichedEvent) error
}

type IDGenerator interface {
	NewID() string
}

type EnrichService struct {
	sessions SessionStore
	events   EventWriter
	ids      IDGenerator
}

func NewEnrichService(sessions SessionStore, events EventWriter, ids IDGenerator) *EnrichService {
	return &EnrichService{sessions: sessions, events: events, ids: ids}
}

func (s *EnrichService) Enrich(ctx context.Context, batch []event.Event) error {
	if len(batch) == 0 {
		return nil
	}
	enriched := make([]event.EnrichedEvent, 0, len(batch))
	for _, item := range batch {
		current := s.resolveSession(item)
		s.sessions.Put(item.Key(), current)
		enriched = append(enriched, current.Enrich(item))
	}
	if err := s.events.Write(ctx, enriched); err != nil {
		return fmt.Errorf("write events: %w", err)
	}
	return nil
}

func (s *EnrichService) resolveSession(incoming event.Event) session.Session {
	current, isFound := s.sessions.Find(incoming.Key())
	if !isFound || current.Expired(incoming.Timestamp) {
		return session.Start(s.ids.NewID(), incoming)
	}
	return current.Touch(incoming.Timestamp)
}

func (s *EnrichService) Sweep(now time.Time) int {
	return s.sessions.Sweep(now.Add(-session.Timeout))
}

func (s *EnrichService) ActiveSessions() int {
	return s.sessions.Len()
}
