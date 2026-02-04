package router

import (
	"context"
	"errors"
	"sync"

	"github.com/Nextsummer/rapid-gateway/pkg/core/model"
)

var errRouterNotConfigured = errors.New("router: not configured")

// ReloadableRouter wraps a Router and supports atomic swap at runtime (for config hot reload).
type ReloadableRouter struct {
	mu    sync.RWMutex
	inner Router
}

// NewReloadableRouter creates a reloadable router.
func NewReloadableRouter(inner Router) *ReloadableRouter {
	return &ReloadableRouter{inner: inner}
}

// Route implements Router by delegating to the current inner router.
func (r *ReloadableRouter) Route(ctx context.Context, req *model.RapidRequest) (*RouteResult, error) {
	r.mu.RLock()
	inner := r.inner
	r.mu.RUnlock()
	if inner == nil {
		return nil, errRouterNotConfigured
	}
	return inner.Route(ctx, req)
}

// SetRouter atomically replaces the inner Router (called on config hot reload).
func (r *ReloadableRouter) SetRouter(inner Router) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.inner = inner
}
