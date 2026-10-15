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

func (s *recorderSpy) Record(server, route string, status int, d time.Duration) {
	s.server, s.route, s.status, s.duration = server, route, status, d
}

type tracerSpy struct {
	route  string
	status int
}

func (s *tracerSpy) Start(request *http.Request, route string) (*http.Request, func(int)) {
	s.route = route
	return request, func(status int) { s.status = status }
}

func TestObservation_RecordRequests_RecordsAndTraces(t *testing.T) {
	recorder, tracer := &recorderSpy{}, &tracerSpy{}
	slow := http.HandlerFunc(func(http.ResponseWriter, *http.Request) { time.Sleep(time.Millisecond) })

	Observe("api", recorder, tracer, func(*http.Request) string { return "/healthz" })(slow).ServeHTTP(httptest.NewRecorder(), httptest.NewRequest("GET", "/healthz", nil))

	if recorder.server != "api" || recorder.route != "/healthz" || recorder.status != 200 || recorder.duration <= 0 {
		t.Errorf("recorded %+v, want api /healthz 200 with a duration", recorder)
	}
	if tracer.route != "/healthz" || tracer.status != 200 {
		t.Errorf("traced %+v, want /healthz ended with 200", tracer)
	}
}
