package gateway

import (
	"context"

	"github.com/Nextsummer/rapid-gateway/pkg/core/model"
)

// Context is the request context, carried through the handler chain.
type Context struct {
	// Request is the protocol-agnostic request.
	Request *model.RapidRequest
	// Response is written by the terminal (route/forward) or middleware.
	Response *model.RapidResponse
	// Ctx is used for trace, timeout, etc.
	Ctx context.Context
}

// NewContext creates a request context.
func NewContext(ctx context.Context, req *model.RapidRequest) *Context {
	return &Context{
		Request:  req,
		Response: nil,
		Ctx:      ctx,
	}
}

// TraceID returns the current request's TraceID for logging.
func (c *Context) TraceID() string {
	if c.Request != nil {
		return c.Request.Trace.TraceID
	}
	return ""
}
