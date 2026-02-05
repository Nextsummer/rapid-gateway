package http

import (
	"context"
	"crypto/tls"
	"fmt"
	"net"
	"time"

	"github.com/Nextsummer/rapid-gateway/pkg/config"
	"github.com/Nextsummer/rapid-gateway/pkg/core/filter"
	"github.com/Nextsummer/rapid-gateway/pkg/core/filter/filters"
	"github.com/Nextsummer/rapid-gateway/pkg/core/model"
	"github.com/Nextsummer/rapid-gateway/pkg/core/protocol"
	"github.com/Nextsummer/rapid-gateway/pkg/core/router"
	"github.com/Nextsummer/rapid-gateway/pkg/core/trace"
	"github.com/Nextsummer/rapid-gateway/pkg/handler"
	"github.com/Nextsummer/rapid-gateway/pkg/log"
	"github.com/valyala/fasthttp"
)

var _ protocol.ProtocolServer = (*Server)(nil)

// Server is the fasthttp-based HTTP gateway entry; supports core.Handler (new style) or built-in filter chain.
type Server struct {
	cfg       config.RapidConfig
	handler   handler.Handler // when non-nil, handles requests (gateway engine)
	router    router.Router
	forwarder *Forwarder
	client    *Client
	chain     filter.FilterChain
	server    *fasthttp.Server
}

// NewServer creates the HTTP protocol server (default chain: RequestID → Log → route/forward); selector optional for multi-backend load balancing.
func NewServer(cfg config.RapidConfig, r router.Router, selector router.BackendSelector) *Server {
	client := NewClient(cfg)
	fwd := NewForwarder(client)
	terminal := &filter.RouteForwardTerminal{Router: r, Selector: selector, Forwarder: fwd}
	chain := filter.NewChain([]filter.Filter{
		filters.NewRequestIDFilter(),
		filters.NewLogFilter(),
	}, terminal)
	timeout := time.Duration(cfg.HttpRequestTimeout) * time.Millisecond
	if timeout <= 0 {
		timeout = 10 * time.Second
	}
	s := &Server{
		cfg:       cfg,
		router:    r,
		forwarder: fwd,
		client:    client,
		chain:     chain,
	}
	s.server = &fasthttp.Server{
		Handler:                       s.handleRequest,
		ReadBufferSize:                cfg.BufferSize,
		WriteBufferSize:               cfg.BufferSize,
		ReadTimeout:                   timeout,
		WriteTimeout:                  timeout,
		MaxRequestBodySize:            4 << 20,
		DisableHeaderNamesNormalizing: false,
	}
	return s
}

// NewServerWithChain 使用预构建的 filter chain（含 terminal），用于路由策略 + 插件链
func NewServerWithChain(cfg config.RapidConfig, chain filter.FilterChain) *Server {
	timeout := time.Duration(cfg.HttpRequestTimeout) * time.Millisecond
	if timeout <= 0 {
		timeout = 10 * time.Second
	}
	client := NewClient(cfg)
	s := &Server{cfg: cfg, client: client, chain: chain}
	s.server = &fasthttp.Server{
		Handler:                       s.handleRequest,
		ReadBufferSize:                cfg.BufferSize,
		WriteBufferSize:               cfg.BufferSize,
		ReadTimeout:                   timeout,
		WriteTimeout:                  timeout,
		MaxRequestBodySize:            4 << 20,
		DisableHeaderNamesNormalizing: false,
	}
	return s
}

// NewServerWithHandler uses handler.Handler for requests.
func NewServerWithHandler(cfg config.RapidConfig, h handler.Handler) *Server {
	timeout := time.Duration(cfg.HttpRequestTimeout) * time.Millisecond
	if timeout <= 0 {
		timeout = 10 * time.Second
	}
	s := &Server{cfg: cfg, handler: h}
	s.server = &fasthttp.Server{
		Handler:                       s.handleRequest,
		ReadBufferSize:                cfg.BufferSize,
		WriteBufferSize:               cfg.BufferSize,
		ReadTimeout:                   timeout,
		WriteTimeout:                  timeout,
		MaxRequestBodySize:            4 << 20,
		DisableHeaderNamesNormalizing: false,
	}
	return s
}

// Init implements LifeCycle.
func (s *Server) Init() {}

// Protocol implements ProtocolServer.
func (s *Server) Protocol() string { return "http" }

// Enabled implements ProtocolServer; config decides whether enabled.
func (s *Server) Enabled(cfg config.RapidConfig) bool { return cfg.HttpEnabledOrDefault() }

// Start starts fasthttp listener (HTTP or HTTPS from config).
func (s *Server) Start() {
	port := s.cfg.HttpPort
	if port <= 0 || port > 65535 {
		port = s.cfg.Port
	}
	if port <= 0 || port > 65535 {
		port = 8080
	}
	addr := fmt.Sprintf(":%d", port)

	var ln net.Listener
	var err error
	if s.cfg.HttpTLSEnabledOrDefault() && s.cfg.HttpTLSCertFile != "" && s.cfg.HttpTLSKeyFile != "" {
		cert, errLoad := tls.LoadX509KeyPair(s.cfg.HttpTLSCertFile, s.cfg.HttpTLSKeyFile)
		if errLoad != nil {
			log.Error.Fatalf("load TLS cert/key: %v", errLoad)
		}
		tlsConfig := &tls.Config{Certificates: []tls.Certificate{cert}}
		ln, err = tls.Listen("tcp", addr, tlsConfig)
		log.Info.Printf("Rapid HTTPS server (fasthttp) listening on %s", addr)
	} else {
		ln, err = net.Listen("tcp", addr)
		log.Info.Printf("Rapid HTTP server (fasthttp) listening on %s", addr)
	}
	if err != nil {
		log.Error.Fatalf("http server listen %s: %v", addr, err)
	}
	if err := s.server.Serve(ln); err != nil {
		log.Error.Fatalf("http server serve: %v", err)
	}
}

// Shutdown stops the server.
func (s *Server) Shutdown() {
	_ = s.server.Shutdown()
	if s.client != nil {
		s.client.CloseIdleConnections()
	}
}

func (s *Server) handleRequest(ctx *fasthttp.RequestCtx) {
	req := requestFromFasthttp(ctx)
	rctx := trace.WithContext(context.Background(), req.Trace)

	var resp *model.RapidResponse
	var err error
	if s.handler != nil {
		resp, err = s.handler.Handle(rctx, req)
	} else {
		resp, err = s.chain.Next(rctx, req)
	}
	if err != nil {
		log.Logger().WithField("trace_id", req.Trace.TraceID).Warnf("gateway error: %v", err)
		ctx.SetStatusCode(fasthttp.StatusBadGateway)
		ctx.SetBodyString("gateway: " + err.Error())
		return
	}
	if resp == nil {
		ctx.SetStatusCode(fasthttp.StatusInternalServerError)
		ctx.SetBodyString("gateway: no response")
		return
	}

	ctx.SetStatusCode(resp.StatusCode)
	ctx.SetBody(resp.Body)
	for k, v := range resp.Header {
		ctx.Response.Header.Set(k, v)
	}
}

// requestFromFasthttp builds RapidRequest from fasthttp.RequestCtx (W3C/compat headers or generate TraceID/SpanID).
func requestFromFasthttp(ctx *fasthttp.RequestCtx) *model.RapidRequest {
	header := make(map[string]string)
	ctx.Request.Header.VisitAll(func(key, value []byte) {
		header[string(key)] = string(value)
	})
	ti := trace.ExtractFromHTTPHeaders(header)
	if ti.TraceID == "" {
		ti.TraceID = trace.NewTraceID()
	}
	if ti.SpanID == "" {
		ti.SpanID = trace.NewSpanID()
	}
	return &model.RapidRequest{
		Protocol: "http",
		Method:   string(ctx.Method()),
		Path:     string(ctx.Path()),
		Header:   header,
		Body:     append([]byte(nil), ctx.Request.Body()...),
		Trace:    ti,
	}
}
