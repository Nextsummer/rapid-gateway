package router

import (
	"context"

	"github.com/Nextsummer/rapid-gateway/pkg/core/model"
)

// RouteResult holds backend list and optional filter chain ids.
type RouteResult struct {
	BackendID string
	Backends  []BackendInstance
	FilterIDs []string
}

// Router returns target backends from protocol and request.
type Router interface {
	Route(ctx context.Context, req *model.RapidRequest) (*RouteResult, error)
}

// Forwarder performs the actual forward; implemented per protocol.
type Forwarder interface {
	Forward(ctx context.Context, req *model.RapidRequest, backend *BackendInstance) (*model.RapidResponse, error)
}
