package grpc

import (
	"fmt"
	"net"

	"github.com/Nextsummer/rapid-gateway/pkg/config"
	"github.com/Nextsummer/rapid-gateway/pkg/core/protocol"
	"github.com/Nextsummer/rapid-gateway/pkg/log"
	"google.golang.org/grpc"
	"google.golang.org/grpc/health"
	healthgrpc "google.golang.org/grpc/health/grpc_health_v1"
)

var _ protocol.ProtocolServer = (*Server)(nil)

// Server is the gRPC protocol server: exposes health check; can be extended for proxy forward.
type Server struct {
	cfg    config.RapidConfig
	server *grpc.Server
	listen net.Listener
}

// NewServer creates the gRPC protocol server.
func NewServer(cfg config.RapidConfig) *Server {
	s := &Server{cfg: cfg}
	return s
}

// Init implements LifeCycle: creates grpc.Server and registers health check.
func (s *Server) Init() {
	s.server = grpc.NewServer()
	healthServer := health.NewServer()
	healthgrpc.RegisterHealthServer(s.server, healthServer)
	healthServer.SetServingStatus("", healthgrpc.HealthCheckResponse_SERVING)

	port := s.cfg.GrpcPort
	if port <= 0 || port > 65535 {
		port = 9090
	}
	addr := fmt.Sprintf(":%d", port)
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		log.Error.Fatalf("grpc listen %s: %v", addr, err)
	}
	s.listen = ln
}

// Protocol implements ProtocolServer.
func (s *Server) Protocol() string { return "grpc" }

// Enabled implements ProtocolServer.
func (s *Server) Enabled(cfg config.RapidConfig) bool { return cfg.GrpcEnabledOrDefault() }

// Start starts the gRPC server (blocking).
func (s *Server) Start() {
	port := s.cfg.GrpcPort
	if port <= 0 {
		port = 9090
	}
	log.Info.Printf("Rapid gRPC server listening on :%d", port)
	if err := s.server.Serve(s.listen); err != nil {
		log.Error.Fatalf("grpc serve: %v", err)
	}
}

// Shutdown stops the gRPC server.
func (s *Server) Shutdown() {
	if s.server != nil {
		s.server.GracefulStop()
	}
	if s.listen != nil {
		_ = s.listen.Close()
	}
}
