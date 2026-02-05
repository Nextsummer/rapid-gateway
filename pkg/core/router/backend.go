package router

// BackendInstance is a single backend for selector/load balancing.
type BackendInstance struct {
	ID       string
	Addr     string            // full address, e.g. http://127.0.0.1:8080
	Protocol string            // http, grpc, mqtt
	Meta     map[string]string // 协议相关元数据，如 mqtt topic
}
