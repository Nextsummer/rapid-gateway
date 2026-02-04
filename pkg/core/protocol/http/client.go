package http

import (
	"github.com/Nextsummer/rapid-gateway/pkg/config"
	"github.com/valyala/fasthttp"
	"time"
)

// Client wraps fasthttp.Client for outbound HTTP requests to backends.
type Client struct {
	client fasthttp.Client
	cfg    config.RapidConfig
}

// NewClient creates an HTTP client from config.
func NewClient(cfg config.RapidConfig) *Client {
	c := &Client{cfg: cfg}
	c.client = fasthttp.Client{
		Name:                "rapid-gateway",
		MaxConnsPerHost:     int(cfg.HttpMaxConnections),
		MaxIdleConnDuration: time.Duration(cfg.HttpPooledConnectionIdleTimeout) * time.Millisecond,
		ReadBufferSize:      cfg.BufferSize,
		WriteBufferSize:     cfg.BufferSize,
		ReadTimeout:         time.Duration(cfg.HttpRequestTimeout) * time.Millisecond,
		WriteTimeout:        time.Duration(cfg.HttpRequestTimeout) * time.Millisecond,
	}
	return c
}

// Do executes the request; caller provides req/resp and must Release after use.
func (c *Client) Do(req *fasthttp.Request, resp *fasthttp.Response) error {
	return c.client.Do(req, resp)
}

// CloseIdleConnections closes idle connections.
func (c *Client) CloseIdleConnections() {
	c.client.CloseIdleConnections()
}
