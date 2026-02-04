package filter

import (
	"context"

	"github.com/Nextsummer/rapid-gateway/pkg/core/model"
)

// FilterChain is the filter chain; each request calls Next to proceed.
type FilterChain interface {
	Next(ctx context.Context, req *model.RapidRequest) (*model.RapidResponse, error)
}

// Filter is a single filter that can wrap the next link.
type Filter interface {
	Name() string
	Do(ctx context.Context, req *model.RapidRequest, next FilterChain) (*model.RapidResponse, error)
}

// Chain runs filters in order, then calls end.
type Chain struct {
	filters []Filter
	end     FilterChain
}

// NewChain builds a filter chain; end is the terminal (usually route+forward).
func NewChain(filters []Filter, end FilterChain) *Chain {
	return &Chain{filters: filters, end: end}
}

// Next implements FilterChain.
func (c *Chain) Next(ctx context.Context, req *model.RapidRequest) (*model.RapidResponse, error) {
	if len(c.filters) == 0 {
		return c.end.Next(ctx, req)
	}
	first := c.filters[0]
	rest := &Chain{filters: c.filters[1:], end: c.end}
	return first.Do(ctx, req, rest)
}
