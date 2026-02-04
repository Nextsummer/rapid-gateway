package http

import (
	"context"
	"fmt"

	"github.com/Nextsummer/rapid-gateway/pkg/core/model"
	"github.com/Nextsummer/rapid-gateway/pkg/core/router"
	"github.com/Nextsummer/rapid-gateway/pkg/core/trace"
	"github.com/valyala/fasthttp"
)

// Forwarder implements router.Forwarder; forwards RapidRequest to backend over HTTP.
type Forwarder struct {
	client *Client
}

// NewForwarder creates an HTTP forwarder.
func NewForwarder(client *Client) *Forwarder {
	return &Forwarder{client: client}
}

// Forward forwards the request to backend and returns RapidResponse.
func (f *Forwarder) Forward(ctx context.Context, req *model.RapidRequest, backend *router.BackendInstance) (*model.RapidResponse, error) {
	if backend.Protocol != "http" {
		return nil, fmt.Errorf("http forwarder: unsupported backend protocol %s", backend.Protocol)
	}

	url := backend.Addr + req.Path
	if req.Method == "" {
		req.Method = "GET"
	}

	fastReq := fasthttp.AcquireRequest()
	fastResp := fasthttp.AcquireResponse()
	defer fasthttp.ReleaseRequest(fastReq)
	defer fasthttp.ReleaseResponse(fastResp)

	fastReq.SetRequestURI(url)
	fastReq.Header.SetMethod(req.Method)
	fastReq.SetBody(req.Body)
	trace.InjectToHTTPHeaders(req.Header, req.Trace)
	for k, v := range req.Header {
		fastReq.Header.Set(k, v)
	}

	if err := f.client.Do(fastReq, fastResp); err != nil {
		return nil, fmt.Errorf("http forward: %w", err)
	}

	resp := &model.RapidResponse{
		StatusCode: fastResp.StatusCode(),
		Header:     make(map[string]string),
		Body:       append([]byte(nil), fastResp.Body()...),
	}
	fastResp.Header.VisitAll(func(key, value []byte) {
		resp.Header[string(key)] = string(value)
	})
	return resp, nil
}
