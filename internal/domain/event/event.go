package event

import (
	"time"

	"github.com/UrielJaloto/quiet-analytics/internal/domain/traffic"
	"github.com/UrielJaloto/quiet-analytics/internal/domain/visitor"
)

type Origin struct {
	SiteID  string
	Visitor visitor.Hash
	Client  traffic.Client
	At      time.Time
}

type Event struct {
	ID        string
	SiteID    string
	Visitor   visitor.Hash
	Name      EventName
	Pathname  string
	Referrer  string
	UTM       traffic.UTM
	Device    string
	Client    traffic.Client
	Timestamp time.Time
}

func (h Hit) Event(origin Origin) Event {
	return Event{
		SiteID:    origin.SiteID,
		Visitor:   origin.Visitor,
		Name:      h.Name,
		Pathname:  h.Page.Path,
		Referrer:  h.Referrer,
		UTM:       h.Page.UTM,
		Device:    h.Device,
		Client:    origin.Client,
		Timestamp: origin.At.UTC().Truncate(time.Millisecond),
	}
}

func (e Event) Key() string {
	return e.SiteID + ":" + string(e.Visitor)
}

type EnrichedEvent struct {
	Event     Event
	SessionID string
	EntryPage string
	Source    string
	Medium    string
	Campaign  string
}
