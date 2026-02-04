package router

import (
	"context"
	"sync/atomic"
)

// BackendSelector picks one backend from many (load balancing).
type BackendSelector interface {
	Select(ctx context.Context, backends []BackendInstance) *BackendInstance
}

// RoundRobinSelector selects backends in round-robin order.
type RoundRobinSelector struct {
	counter uint64
}

// NewRoundRobinSelector creates a round-robin selector.
func NewRoundRobinSelector() *RoundRobinSelector {
	return &RoundRobinSelector{}
}

// Select implements BackendSelector.
func (s *RoundRobinSelector) Select(ctx context.Context, backends []BackendInstance) *BackendInstance {
	if len(backends) == 0 {
		return nil
	}
	if len(backends) == 1 {
		return &backends[0]
	}
	n := atomic.AddUint64(&s.counter, 1)
	return &backends[int(n)%len(backends)]
}
