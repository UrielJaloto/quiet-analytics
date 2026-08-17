package session

import (
	"time"

	"github.com/UrielJaloto/quiet-analytics/internal/domain/event"
	"github.com/UrielJaloto/quiet-analytics/internal/domain/traffic"
)

const Timeout = 30 * time.Minute

type Session struct {
	ID        string
	StartedAt time.Time
	LastSeen  time.Time
	EntryPage traffic.Pathname
	Source    traffic.Source
	Medium    string
	Campaign  string
}

func Start(id string, first event.Event) Session {
	return Session{
		ID:        id,
		StartedAt: first.Timestamp,
		LastSeen:  first.Timestamp,
		EntryPage: first.Pathname,
		Source:    traffic.ClassifySource(first.Referrer, first.UTM),
		Medium:    first.UTM.Medium,
		Campaign:  first.UTM.Campaign,
	}
}

func (s Session) Expired(at time.Time) bool {
	return at.Sub(s.LastSeen) > Timeout
}

func (s Session) Touch(at time.Time) Session {
	if at.After(s.LastSeen) {
		s.LastSeen = at
	}
	return s
}

func (s Session) Enrich(incoming event.Event) event.EnrichedEvent {
	return event.EnrichedEvent{
		Event:     incoming,
		SessionID: s.ID,
		EntryPage: s.EntryPage,
		Source:    s.Source,
		Medium:    s.Medium,
		Campaign:  s.Campaign,
	}
}
