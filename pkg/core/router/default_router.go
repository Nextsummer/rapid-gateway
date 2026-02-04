package router

import (
	"context"
	"fmt"

	"github.com/Nextsummer/rapid-gateway/pkg/core/model"
)

// DefaultRouter routes to one or many backends; BackendSelector does load balancing when multiple.
type DefaultRouter struct {
	backends []BackendInstance
}

// NewDefaultRouter creates a router from a single backend URL.
func NewDefaultRouter(backendURL string) *DefaultRouter {
	if backendURL == "" {
		return &DefaultRouter{}
	}
	return &DefaultRouter{
		backends: []BackendInstance{{ID: "default", Addr: backendURL, Protocol: "http"}},
	}
}

// NewDefaultRouterFromList creates a router from multiple backend URLs (for load balancing).
func NewDefaultRouterFromList(urls []string) *DefaultRouter {
	if len(urls) == 0 {
		return &DefaultRouter{}
	}
	backends := make([]BackendInstance, 0, len(urls))
	for i, u := range urls {
		backends = append(backends, BackendInstance{
			ID:       fmt.Sprintf("backend-%d", i),
			Addr:     u,
			Protocol: "http",
		})
	}
	return &DefaultRouter{backends: backends}
}

// Route returns the backend list; error if none configured.
func (r *DefaultRouter) Route(ctx context.Context, req *model.RapidRequest) (*RouteResult, error) {
	if len(r.backends) == 0 {
		return nil, fmt.Errorf("router: no backend configured")
	}
	return &RouteResult{
		BackendID: "default",
		Backends:  r.backends,
		FilterIDs: nil,
	}, nil
}
