package network

import (
	"context"
	"fmt"
	"github.com/Nextsummer/rapid-gateway/pkg/config"
	"github.com/Nextsummer/rapid-gateway/pkg/log"
	"github.com/valyala/fasthttp"
	"net"
	"net/http"
	"time"
)

type HttpServer struct {
	port        int32
	ctx         context.Context
	processor   Processor
	rapidConfig config.RapidConfig
}

func NewHttpServer(rapidConfig config.RapidConfig, processor Processor) *HttpServer {
	h := &HttpServer{
		port:        8888,
		ctx:         context.Background(),
		processor:   processor,
		rapidConfig: rapidConfig,
	}
	if rapidConfig.Port > 0 && rapidConfig.Port <= 65535 {
		h.port = rapidConfig.Port
	}
	h.Init()
	return h
}

func (h *HttpServer) Init() {

}

func (h *HttpServer) Start() {
	server := http.Server{
		Handler:     NewHttpServerHandler(h.processor),
		Addr:        fmt.Sprintf(":%d", h.port),
		ReadTimeout: time.Duration(h.rapidConfig.HttpRequestTimeout),
		BaseContext: func(listener net.Listener) context.Context {

			return h.ctx
		},
	}
	log.Info.Printf("< ============= Rapid Server StartUp On Port: %d ================ >", h.port)
	err := server.ListenAndServe()

	if err != nil {
		log.Error.Fatalf("http server bind %d port fail, err: %v", h.port, err)
	}
}

func (h *HttpServer) Shutdown() {

}

type HttpServerHandler struct {
	processor Processor
}

func NewHttpServerHandler(processor Processor) *HttpServerHandler {
	return &HttpServerHandler{processor}
}

func (h *HttpServerHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	h.processor.Process(NewHttpRequestWrapper(w, r))

}

type HttpRequestWrapper struct {
	request  *http.Request
	response http.ResponseWriter
}

func NewHttpRequestWrapper(w http.ResponseWriter, r *http.Request) *HttpRequestWrapper {
	return &HttpRequestWrapper{r, w}
}

type HttpClient struct {
	rapidConfig config.RapidConfig
	client      fasthttp.Client
}

func NewHttpClient(rapidConfig config.RapidConfig) *HttpClient {
	h := &HttpClient{
		rapidConfig: rapidConfig,
	}
	h.Init()
	return h
}

func (h *HttpClient) Init() {
	h.client = fasthttp.Client{
		Name:                "rapid-client",
		MaxConnsPerHost:     int(h.rapidConfig.HttpMaxConnections),
		MaxIdleConnDuration: time.Duration(h.rapidConfig.HttpPooledConnectionIdleTimeout),
		MaxConnDuration:     time.Duration(h.rapidConfig.HttpConnectTimeout),
		ReadBufferSize:      h.rapidConfig.BufferSize,
		WriteBufferSize:     h.rapidConfig.BufferSize,
		ReadTimeout:         time.Duration(h.rapidConfig.HttpRequestTimeout),
		WriteTimeout:        time.Duration(h.rapidConfig.HttpRequestTimeout),
	}
}

func (h *HttpClient) Start() {

}

func (h *HttpClient) Shutdown() {
	h.client.CloseIdleConnections()
}
