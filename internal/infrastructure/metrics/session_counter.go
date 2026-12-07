package metrics

import (
	"github.com/prometheus/client_golang/prometheus"

	"github.com/UrielJaloto/quiet-analytics/internal/domain/session"
	"github.com/UrielJaloto/quiet-analytics/internal/services/enrich"
)

type SessionCounter struct {
	enrich.SessionStore
	started prometheus.Counter
}

func NewSessionCounter(store enrich.SessionStore, registerer prometheus.Registerer) *SessionCounter {
	counter := &SessionCounter{
		SessionStore: store,
		started:      prometheus.NewCounter(prometheus.CounterOpts{Name: "quiet_sessions_started_total", Help: "Sessions started."}),
	}
	active := prometheus.NewGaugeFunc(prometheus.GaugeOpts{Name: "quiet_active_sessions", Help: "Sessions held in memory."}, func() float64 {
		return float64(store.Len())
	})
	registerer.MustRegister(counter.started, active)
	return counter
}

func (c *SessionCounter) Put(key string, current session.Session) {
	if previous, found := c.SessionStore.Find(key); !found || previous.ID != current.ID {
		c.started.Inc()
	}
	c.SessionStore.Put(key, current)
}
