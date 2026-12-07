package middleware

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

type recorderSpy struct {
	server, route string
	status        int
	duration      time.Duration
}

func (s *recorderSpy) Record(server, route string, status int, duration time.Duration) {
	s.server, s.route, s.status, s.duration = server, route, status, duration
}

type tracerSpy struct {
	route  string
	status int
}

func (s *tracerSpy) Start(request *http.Request, route string) (*http.Request, func(int)) {
	s.route = route
	return request, func(status int) { s.status = status }
}

type steppingClock struct {
	now  time.Time
	step time.Duration
}

func (c *steppingClock) Now() time.Time {
	c.now = c.now.Add(c.step)
	return c.now
}

func TestObservation_RecordRequests_RecordsAndTraces(t *testing.T) {
	recorder, tracer := &recorderSpy{}, &tracerSpy{}
	observation := Observation{Server: "api", Recorder: recorder, Tracer: tracer, Clock: &steppingClock{step: 3 * time.Millisecond}}
	handler := http.HandlerFunc(func(http.ResponseWriter, *http.Request) {})

	observation.RecordRequests(func(*http.Request) string { return "/healthz" })(handler).ServeHTTP(httptest.NewRecorder(), httptest.NewRequest("GET", "/healthz", nil))

	if recorder.server != "api" || recorder.route != "/healthz" || recorder.status != 200 || recorder.duration != 3*time.Millisecond {
		t.Errorf("recorded %+v, want api /healthz 200 lasting 3ms", recorder)
	}
	if tracer.route != "/healthz" || tracer.status != 200 {
		t.Errorf("traced %+v, want /healthz ended with 200", tracer)
	}
}
