package filter

import (
	"context"
	"fmt"

	"github.com/Nextsummer/rapid-gateway/pkg/core/model"
	"github.com/Nextsummer/rapid-gateway/pkg/core/plugin"
	"github.com/Nextsummer/rapid-gateway/pkg/core/router"
)

// RouteForwardTerminal is the chain terminal: Route → [per-route plugins] → Select backend → Forward.
type RouteForwardTerminal struct {
	Router         router.Router
	Selector       router.BackendSelector
	Forwarder      router.Forwarder
	PluginRegistry *plugin.Registry
}

// Next implements FilterChain: Route → 若规则有 pluginIds 则执行插件链 → Select → Forward.
func (t *RouteForwardTerminal) Next(ctx context.Context, req *model.RapidRequest) (*model.RapidResponse, error) {
	routeResult, err := t.Router.Route(ctx, req)
	if err != nil {
		return nil, fmt.Errorf("route: %w", err)
	}
	if len(routeResult.Backends) == 0 {
		return nil, fmt.Errorf("route: no backend")
	}
	if len(routeResult.FilterIDs) > 0 && t.PluginRegistry != nil {
		req2, err := t.PluginRegistry.Chain(ctx, routeResult.FilterIDs, req)
		if err != nil {
			return nil, fmt.Errorf("plugin: %w", err)
		}
		req = req2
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
