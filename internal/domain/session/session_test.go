package session

import (
	"testing"
	"time"

	"github.com/UrielJaloto/quiet-analytics/internal/domain/event"
	"github.com/UrielJaloto/quiet-analytics/internal/domain/traffic"
)

var start = time.Date(2026, 11, 3, 10, 0, 0, 0, time.UTC)

func launchEvent() event.Event {
	return event.Event{
		Pathname:  "/pricing",
		Referrer:  "news.ycombinator.com",
		UTM:       traffic.UTM{Medium: "social", Campaign: "launch"},
		Timestamp: start,
	}
}

func TestStart_FromFirstEvent(t *testing.T) {
	got := Start("s-1", launchEvent())

	want := Session{
		ID:        "s-1",
		StartedAt: start,
		LastSeen:  start,
		EntryPage: "/pricing",
		Source:    "Hacker News",
		Medium:    "social",
		Campaign:  "launch",
	}
	if got != want {
		t.Errorf("Start = %+v, want %+v", got, want)
	}
}

func TestStart_UTMSourceWins(t *testing.T) {
	first := event.Event{Referrer: "google.com", UTM: traffic.UTM{Source: "newsletter"}, Timestamp: start}

	if got := Start("s-1", first).Source; got != "newsletter" {
		t.Errorf("Source = %q, want newsletter", got)
	}
}

func TestStart_NoReferrer_Direct(t *testing.T) {
	if got := Start("s-1", event.Event{Timestamp: start}).Source; got != traffic.Direct {
		t.Errorf("Source = %q, want Direct", got)
	}
}

func TestExpired_Boundaries(t *testing.T) {
	session := Session{LastSeen: start}
	cases := []struct {
		name string
		at   time.Time
		want bool
	}{
		{name: "exactly 30 minutes", at: start.Add(30 * time.Minute), want: false},
		{name: "30 minutes and 1ns", at: start.Add(30*time.Minute + time.Nanosecond), want: true},
		{name: "earlier event", at: start.Add(-time.Hour), want: false},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			if got := session.Expired(testCase.at); got != testCase.want {
				t.Errorf("Expired = %v, want %v", got, testCase.want)
			}
		})
	}
}

func TestTouch_MovesForwardOnly(t *testing.T) {
	session := Session{LastSeen: start}
	cases := []struct {
		name string
		at   time.Time
		want time.Time
	}{
		{name: "later", at: start.Add(5 * time.Minute), want: start.Add(5 * time.Minute)},
		{name: "earlier", at: start.Add(-5 * time.Minute), want: start},
		{name: "same", at: start, want: start},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			if got := session.Touch(testCase.at).LastSeen; !got.Equal(testCase.want) {
				t.Errorf("LastSeen = %s, want %s", got, testCase.want)
			}
		})
	}
}

func TestTouch_DoesNotMutateReceiver(t *testing.T) {
	session := Session{LastSeen: start}

	session.Touch(start.Add(5 * time.Minute))

	if !session.LastSeen.Equal(start) {
		t.Errorf("receiver LastSeen = %s, want %s", session.LastSeen, start)
	}
}

func TestEnrich_CopiesSessionFields(t *testing.T) {
	session := Start("s-1", launchEvent())
	docs := event.Event{Pathname: "/docs", Timestamp: start.Add(time.Minute)}

	got := session.Enrich(docs)

	want := event.EnrichedEvent{
		Event:     docs,
		SessionID: "s-1",
		EntryPage: "/pricing",
		Source:    "Hacker News",
		Medium:    "social",
		Campaign:  "launch",
	}
	if got != want {
		t.Errorf("Enrich = %+v, want %+v", got, want)
	}
}
