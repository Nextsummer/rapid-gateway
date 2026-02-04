package model

// TraceInfo holds request-scoped trace data for the whole chain (W3C: TraceID 32 hex, SpanID 16 hex).
type TraceInfo struct {
	TraceID string
	SpanID  string
}

// RapidRequest is a protocol-agnostic request filled by each ProtocolServer at entry.
type RapidRequest struct {
	Protocol string            // "http", "mqtt", "grpc"
	Method   string            // HTTP: GET/POST/...; MQTT: publish/subscribe
	Path     string            // HTTP path; MQTT topic
	Header   map[string]string // k-v for cross-protocol use
	Body     []byte
	Trace    TraceInfo
}

// RapidResponse is a protocol-agnostic response.
type RapidResponse struct {
	StatusCode int
	Header     map[string]string
	Body       []byte
}
