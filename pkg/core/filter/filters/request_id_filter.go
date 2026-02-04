package filters

import (
	"context"
	"crypto/rand"
	"encoding/hex"

	"github.com/Nextsummer/rapid-gateway/pkg/core/filter"
	"github.com/Nextsummer/rapid-gateway/pkg/core/model"
)

const (
	RequestIDFilterName = "request_id"
	HeaderXRequestID    = "X-Request-Id"
)

// RequestIDFilter injects/forwards X-Request-Id and writes it to response headers.
type RequestIDFilter struct{}

func NewRequestIDFilter() *RequestIDFilter { return &RequestIDFilter{} }

func (RequestIDFilter) Name() string { return RequestIDFilterName }

func (f *RequestIDFilter) Do(ctx context.Context, req *model.RapidRequest, next filter.FilterChain) (*model.RapidResponse, error) {
	if req.Header == nil {
		req.Header = make(map[string]string)
	}
	requestID := req.Header[HeaderXRequestID]
	if requestID == "" {
		requestID = genRequestID()
		req.Header[HeaderXRequestID] = requestID
	}
	resp, err := next.Next(ctx, req)
	if err != nil {
		return nil, err
	}
	if resp != nil && resp.Header != nil {
		resp.Header[HeaderXRequestID] = requestID
	}
	return resp, nil
}

func genRequestID() string {
	b := make([]byte, 8)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}
