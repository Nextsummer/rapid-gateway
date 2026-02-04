package trace

import (
	"context"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	oteltrace "go.opentelemetry.io/otel/trace"
)

// OtelTracer implements Tracer with OpenTelemetry (can be switched with NoopTracer via config).
type OtelTracer struct {
	tracer oteltrace.Tracer
}

// NewOtelTracer creates an OtelTracer from the default TracerProvider.
func NewOtelTracer(serviceName string) *OtelTracer {
	if serviceName == "" {
		serviceName = "rapid-gateway"
	}
	tracer := otel.Tracer(serviceName)
	return &OtelTracer{tracer: tracer}
}

// Start implements Tracer.
func (t *OtelTracer) Start(ctx context.Context, name string, opts ...SpanOption) (context.Context, Span) {
	var so spanOptions
	for _, o := range opts {
		o(&so)
	}
	otelOpts := []oteltrace.SpanStartOption{}
	for _, a := range so.attributes {
		otelOpts = append(otelOpts, oteltrace.WithAttributes(attribute.String(a.Key, a.Value)))
	}
	ctx, otelSpan := t.tracer.Start(ctx, name, otelOpts...)
	return ctx, &otelSpanWrapper{span: otelSpan}
}

type otelSpanWrapper struct {
	span oteltrace.Span
}

func (s *otelSpanWrapper) End() {
	s.span.End()
}

func (s *otelSpanWrapper) SetAttributes(kv ...Attribute) {
	for _, a := range kv {
		s.span.SetAttributes(attribute.String(a.Key, a.Value))
	}
}

func (s *otelSpanWrapper) RecordError(err error) {
	if err != nil {
		s.span.RecordError(err)
		s.span.SetStatus(codes.Error, err.Error())
	}
}
