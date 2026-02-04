package trace

import (
	"github.com/Nextsummer/rapid-gateway/pkg/core/model"
)

// HTTP header names (W3C and compatibility).
const (
	HeaderTraceparent = "traceparent"
	HeaderXTraceID    = "X-Trace-Id"
	HeaderXSpanID     = "X-Span-Id"
)

// ExtractFromHTTPHeaders extracts trace from headers: traceparent first (W3C), then X-Trace-Id/X-Span-Id; zero value if missing/invalid.
func ExtractFromHTTPHeaders(header map[string]string) model.TraceInfo {
	if header == nil {
		return model.TraceInfo{}
	}
	// W3C traceparent
	if v := header[HeaderTraceparent]; v != "" {
		if traceID, spanID, ok := ParseTraceparent(v); ok {
			return model.TraceInfo{TraceID: traceID, SpanID: spanID}
		}
	}
	// Compatibility headers
	traceID := header[HeaderXTraceID]
	spanID := header[HeaderXSpanID]
	if traceID != "" || spanID != "" {
		if traceID == "" {
			traceID = NewTraceID()
		}
		if spanID == "" {
			spanID = NewSpanID()
		}
		return model.TraceInfo{TraceID: traceID, SpanID: spanID}
	}
	return model.TraceInfo{}
}

// InjectToHTTPHeaders writes trace into HTTP headers (for forwarding to backend).
func InjectToHTTPHeaders(header map[string]string, info model.TraceInfo) {
	if header == nil || info.TraceID == "" {
		return
	}
	header[HeaderTraceparent] = FormatTraceparent(info.TraceID, info.SpanID)
	header[HeaderXTraceID] = info.TraceID
	header[HeaderXSpanID] = info.SpanID
}
