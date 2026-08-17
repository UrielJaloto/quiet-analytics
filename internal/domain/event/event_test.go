package event

import (
	"testing"
	"time"

	"github.com/UrielJaloto/quiet-analytics/internal/domain/traffic"
)

func TestHit_Event_CopiesAndTruncates(t *testing.T) {
	hit, err := NewHit(validRawHit())
	if err != nil {
		t.Fatal(err)
	}
	client := traffic.Client{Country: "BR", Browser: "Firefox", OS: "Linux"}
	at := time.Date(2026, 11, 3, 10, 0, 0, 123456789, time.FixedZone("-03", -3*60*60))
	origin := Origin{SiteID: "s1", Visitor: "149cea16a2a04507cb1e33078d92f926", Client: client, At: at}

	got := hit.Event(origin)

	want := Event{
		SiteID:    "s1",
		Visitor:   "149cea16a2a04507cb1e33078d92f926",
		Name:      Pageview,
		Pathname:  "/a",
		Referrer:  "google.com",
		UTM:       traffic.UTM{Source: "x"},
		Device:    traffic.Laptop,
		Client:    client,
		Timestamp: time.Date(2026, 11, 3, 13, 0, 0, 123000000, time.UTC),
	}
	if got != want || got.Timestamp.Location() != time.UTC {
		t.Errorf("Event = %+v, want %+v", got, want)
	}
}

func TestEvent_Key(t *testing.T) {
	if got := (Event{SiteID: "s1", Visitor: "abc"}).Key(); got != "s1:abc" {
		t.Errorf("Key = %q, want s1:abc", got)
	}
}
