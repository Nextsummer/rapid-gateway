package filter

import (
	"context"
	"fmt"

	"github.com/Nextsummer/rapid-gateway/pkg/core/model"
	"github.com/Nextsummer/rapid-gateway/pkg/core/router"
)

// RouteForwardTerminal is the chain terminal: Route → Select backend (load balance) → Forward.
type RouteForwardTerminal struct {
	Router    router.Router
	Selector  router.BackendSelector
	Forwarder router.Forwarder
}

// Next implements FilterChain: Route → Select → Forward.
func (t *RouteForwardTerminal) Next(ctx context.Context, req *model.RapidRequest) (*model.RapidResponse, error) {
	routeResult, err := t.Router.Route(ctx, req)
	if err != nil {
		return nil, fmt.Errorf("route: %w", err)
	}
	if len(routeResult.Backends) == 0 {
		return nil, fmt.Errorf("route: no backend")
	}
	var backend *router.BackendInstance
	if t.Selector != nil {
		backend = t.Selector.Select(ctx, routeResult.Backends)
	}
	if backend == nil {
		backend = &routeResult.Backends[0]
	}
	return t.Forwarder.Forward(ctx, req, backend)
}
