package kafka

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/UrielJaloto/quiet-analytics/internal/domain/event"
	"github.com/UrielJaloto/quiet-analytics/internal/domain/traffic"
)

func completeEvent() event.Event {
	return event.Event{
		ID: "0190a0b0-0000-7000-8000-000000000001", SiteID: "s1", Visitor: "149cea16a2a04507cb1e33078d92f926",
		Name: "signup", Pathname: "/pricing", Referrer: "news.example.com",
		UTM:       traffic.UTM{Source: "letter", Medium: "email", Campaign: "launch"},
		Device:    traffic.Laptop,
		Client:    traffic.Client{Country: "BR", Browser: "Firefox", OS: "Linux"},
		Timestamp: time.Date(2026, 11, 3, 12, 0, 0, 123000000, time.UTC),
	}
}

func TestRecord_RoundTrip(t *testing.T) {
	original := completeEvent()

	decoded, err := decode(toRecord(original).encode())

	if err != nil || decoded != original || decoded.Timestamp.Location() != time.UTC {
		t.Errorf("decode = %+v, %v; want %+v", decoded, err, original)
	}
}

func TestRecord_NoPersonalFields(t *testing.T) {
	var fields map[string]any
	if err := json.Unmarshal(toRecord(completeEvent()).encode(), &fields); err != nil {
		t.Fatal(err)
	}
	keys := make([]string, 0, len(fields))
	for key := range fields {
		keys = append(keys, key)
	}
	slices.Sort(keys)

	want := "browser,country,device,id,name,os,pathname,referrer,site_id,ts_ms,utm_campaign,utm_medium,utm_source,visitor"
	if got := strings.Join(keys, ","); got != want {
		t.Errorf("record keys = %s, want %s", got, want)
	}
}

func TestDecode_Invalid(t *testing.T) {
	_, err := decode([]byte("{"))

	if err == nil || !strings.HasPrefix(err.Error(), "decode event: ") {
		t.Errorf("decode = %v, want a decode event error", err)
	}
}
