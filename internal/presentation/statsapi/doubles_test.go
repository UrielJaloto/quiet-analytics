package statsapi

import (
	"context"
	"net/http"
	"net/http/httptest"
	"time"

	apikeyservice "github.com/UrielJaloto/quiet-analytics/internal/services/apikey"
	"github.com/UrielJaloto/quiet-analytics/internal/services/report"
)

const validSecret = "qa_valid"

type authenticatorStub struct {
	err error
}

func (a authenticatorStub) Authenticate(_ context.Context, secret string) (apikeyservice.KeyPrincipal, error) {
	if a.err != nil {
		return apikeyservice.KeyPrincipal{}, a.err
	}
	return apikeyservice.KeyPrincipal{KeyID: "k1", TeamID: "t1"}, nil
}

type reportsSpy struct {
	aggregate report.AggregateRequest
	scope     report.Scope
	breakdown report.BreakdownRequest
	realtime  report.RealtimeRequest
	metrics   []report.MetricResult
	points    []report.Point
	rows      []report.BreakdownRow
	visitors  int64
	err       error
}

func (s *reportsSpy) Aggregate(_ context.Context, in report.AggregateRequest) ([]report.MetricResult, error) {
	s.aggregate = in
	return s.metrics, s.err
}

func (s *reportsSpy) Timeseries(_ context.Context, within report.Scope) ([]report.Point, error) {
	s.scope = within
	return s.points, s.err
}

func (s *reportsSpy) Breakdown(_ context.Context, in report.BreakdownRequest) ([]report.BreakdownRow, error) {
	s.breakdown = in
	return s.rows, s.err
}

func (s *reportsSpy) Realtime(_ context.Context, in report.RealtimeRequest) (int64, error) {
	s.realtime = in
	return s.visitors, s.err
}

type limiterStub struct {
	allowed bool
	key     string
}

func (l *limiterStub) Allow(key string) (bool, time.Duration) {
	l.key = key
	return l.allowed, 2 * time.Second
}

func serve(handler http.Handler, path, authorization string) *httptest.ResponseRecorder {
	request := httptest.NewRequest("GET", path, nil)
	if authorization != "" {
		request.Header.Set("Authorization", authorization)
	}
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	return response
}

func newTestRouter(reports Reports) http.Handler {
	return NewRouter(authenticatorStub{}, reports, RouterMiddleware{Limiter: &limiterStub{allowed: true}})
}

func authorized(reports Reports, path string) *httptest.ResponseRecorder {
	return serve(newTestRouter(reports), path, "Bearer "+validSecret)
}
