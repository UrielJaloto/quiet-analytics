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

func (m mapStore) Get(key string) (session.Session, bool) {
	s, found := m[key]
	return s, found
}

func (m mapStore) Put(key string, s session.Session) {
	m[key] = s
}

func (m mapStore) Sweep(time.Time) int {
	return 0
}

func (m mapStore) Len() int {
	return len(m)
}

func TestSessionCounter_NewAndExisting(t *testing.T) {
	counter := NewSessionCounter(mapStore{}, prometheus.NewRegistry())

	counter.Put("k1", session.Session{ID: "s1"})
	counter.Put("k1", session.Session{ID: "s1"})
	counter.Put("k1", session.Session{ID: "s2"})

	if got := testutil.ToFloat64(counter.started); got != 2 {
		t.Errorf("started = %v, want 2", got)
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
