package tracing

import (
	"net/http"

	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/propagation"
	"go.opentelemetry.io/otel/trace"
)

type HTTPTracer struct {
	tracer     trace.Tracer
	propagator propagation.TextMapPropagator
}

func NewHTTPTracer(provider trace.TracerProvider) *HTTPTracer {
	return &HTTPTracer{tracer: provider.Tracer("quiet/http"), propagator: propagation.TraceContext{}}
}

func (h *HTTPTracer) Start(request *http.Request, route string) (*http.Request, func(status int)) {
	ctx := h.propagator.Extract(request.Context(), propagation.HeaderCarrier(request.Header))
	ctx, span := h.tracer.Start(ctx, request.Method+" "+route,
		trace.WithSpanKind(trace.SpanKindServer),
		trace.WithAttributes(attribute.String("http.request.method", request.Method), attribute.String("http.route", route)),
	)
	return request.WithContext(ctx), func(status int) {
		span.SetAttributes(attribute.Int("http.response.status_code", status))
		if status >= http.StatusInternalServerError {
			span.SetStatus(codes.Error, http.StatusText(status))
		}
		span.End()
	}
}
