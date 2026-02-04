package trace

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"strings"

	"github.com/Nextsummer/rapid-gateway/pkg/core/model"
)

type contextKey struct{}

// WithContext injects trace info into context.
func WithContext(ctx context.Context, info model.TraceInfo) context.Context {
	return context.WithValue(ctx, contextKey{}, info)
}

// FromContext extracts trace info from context; returns zero value if not present.
func FromContext(ctx context.Context) (model.TraceInfo, bool) {
	v := ctx.Value(contextKey{})
	if v == nil {
		return model.TraceInfo{}, false
	}
	info, ok := v.(model.TraceInfo)
	return info, ok
}

// NewTraceID generates a 32-hex W3C TraceID.
func NewTraceID() string {
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

// NewSpanID generates a 16-hex W3C SpanID.
func NewSpanID() string {
	b := make([]byte, 8)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

// ParseTraceparent parses W3C traceparent header (version-traceid-spanid[-flags]); returns traceID, spanID, true on success.
func ParseTraceparent(s string) (traceID, spanID string, ok bool) {
	s = strings.TrimSpace(s)
	parts := strings.Split(s, "-")
	if len(parts) < 3 {
		return "", "", false
	}
	traceID = strings.TrimSpace(parts[1])
	spanID = strings.TrimSpace(parts[2])
	if len(traceID) != 32 || len(spanID) != 16 {
		return "", "", false
	}
	return traceID, spanID, true
}

// FormatTraceparent formats W3C traceparent header (version=00).
func FormatTraceparent(traceID, spanID string) string {
	return "00-" + traceID + "-" + spanID + "-01"
}
