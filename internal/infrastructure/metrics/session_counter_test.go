package metrics

import (
	"testing"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/testutil"

	"github.com/UrielJaloto/quiet-analytics/internal/domain/session"
	"github.com/UrielJaloto/quiet-analytics/internal/services/enrich"
)

var _ enrich.SessionStore = (*SessionCounter)(nil)

type mapStore map[string]session.Session

func (m mapStore) Find(key string) (session.Session, bool) {
	stored, found := m[key]
	return stored, found
}

func (m mapStore) Put(key string, current session.Session) {
	m[key] = current
}

func (m mapStore) Sweep(time.Time) int {
	return 0
}

func (m mapStore) Len() int {
	return len(m)
}

func TestSessionCounter_NewAndExisting(t *testing.T) {
	counter := NewSessionCounter(mapStore{}, prometheus.NewRegistry())

	puts := []struct {
		id   string
		want float64
	}{{"s1", 1}, {"s1", 1}, {"s2", 2}}
	for index, put := range puts {
		counter.Put("k1", session.Session{ID: put.id})

		if got := testutil.ToFloat64(counter.started); got != put.want {
			t.Errorf("after put %d started = %v, want %v", index+1, got, put.want)
		}
	}
}

func TestSessionCounter_Gauge(t *testing.T) {
	registry := prometheus.NewRegistry()
	counter := NewSessionCounter(mapStore{}, registry)
	for _, key := range []string{"a", "b", "c"} {
		counter.Put(key, session.Session{ID: key})
	}

	if got := gatheredValue(t, registry, "quiet_active_sessions"); got != 3 {
		t.Errorf("active sessions = %v, want 3", got)
	}
}
