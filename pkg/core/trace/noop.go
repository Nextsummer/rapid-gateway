package trace

import "context"

// noopSpan is a no-op Span implementation (no export).
type noopSpan struct{}

func (noopSpan) End()                          {}
func (noopSpan) SetAttributes(kv ...Attribute) {}
func (noopSpan) RecordError(err error)         {}

// NoopTracer is the default Tracer; Start/End are callable with no side effects.
var NoopTracer Tracer = (*noopTracer)(nil)

type noopTracer struct{}

func (noopTracer) Start(ctx context.Context, name string, opts ...SpanOption) (context.Context, Span) {
	return ctx, noopSpan{}
}
