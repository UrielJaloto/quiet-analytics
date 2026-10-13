package kafka

import (
	"encoding/json"
	"fmt"
	"time"

	"github.com/UrielJaloto/quiet-analytics/internal/domain/event"
	"github.com/UrielJaloto/quiet-analytics/internal/domain/traffic"
	"github.com/UrielJaloto/quiet-analytics/internal/domain/visitor"
)

type record struct {
	ID          string `json:"id"`
	SiteID      string `json:"site_id"`
	Visitor     string `json:"visitor"`
	Name        string `json:"name"`
	Pathname    string `json:"pathname"`
	Referrer    string `json:"referrer"`
	UTMSource   string `json:"utm_source"`
	UTMMedium   string `json:"utm_medium"`
	UTMCampaign string `json:"utm_campaign"`
	Device      string `json:"device"`
	Country     string `json:"country"`
	Browser     string `json:"browser"`
	OS          string `json:"os"`
	Timestamp   int64  `json:"ts_ms"`
}

func toRecord(incoming event.Event) record {
	return record{
		ID: incoming.ID, SiteID: incoming.SiteID, Visitor: string(incoming.Visitor), Name: string(incoming.Name),
		Pathname: string(incoming.Pathname), Referrer: string(incoming.Referrer),
		UTMSource: incoming.UTM.Source, UTMMedium: incoming.UTM.Medium, UTMCampaign: incoming.UTM.Campaign,
		Device: string(incoming.Device), Country: incoming.Client.Country, Browser: incoming.Client.Browser, OS: incoming.Client.OS,
		Timestamp: incoming.Timestamp.UnixMilli(),
	}
}

func (r record) event() event.Event {
	return event.Event{
		ID: r.ID, SiteID: r.SiteID, Visitor: visitor.Hash(r.Visitor), Name: event.EventName(r.Name),
		Pathname: traffic.Pathname(r.Pathname), Referrer: traffic.Referrer(r.Referrer),
		UTM:       traffic.UTM{Source: r.UTMSource, Medium: r.UTMMedium, Campaign: r.UTMCampaign},
		Device:    traffic.Device(r.Device),
		Client:    traffic.Client{Country: r.Country, Browser: r.Browser, OS: r.OS},
		Timestamp: time.UnixMilli(r.Timestamp).UTC(),
	}
}

func (r record) encode() []byte {
	encoded, _ := json.Marshal(r)
	return encoded
}

func decode(payload []byte) (event.Event, error) {
	var decoded record
	if err := json.Unmarshal(payload, &decoded); err != nil {
		return event.Event{}, fmt.Errorf("decode event: %w", err)
	}
	return decoded.event(), nil
}
