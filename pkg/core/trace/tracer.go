package trace

import "context"

// Attribute is a key-value for Span (aligned with OpenTelemetry).
type Attribute struct {
	Key   string
	Value string
}

// SpanOption is an optional when creating a Span (e.g. WithAttributes, WithSpanKind).
type SpanOption func(*spanOptions)

type spanOptions struct {
	attributes []Attribute
}

// Span represents one operation; can set attributes, record error, and end.
type Span interface {
	End()
	SetAttributes(kv ...Attribute)
	RecordError(err error)
}

// Tracer is the tracing abstraction; implemented by no-op or OpenTelemetry.
type Tracer interface {
	// Start creates a new span from parent context; returns context with span and Span handle.
	Start(ctx context.Context, name string, opts ...SpanOption) (context.Context, Span)
}

// WithAttributes returns a SpanOption to set attributes.
func WithAttributes(kv ...Attribute) SpanOption {
	return func(o *spanOptions) {
		o.attributes = append(o.attributes, kv...)
	}
}
