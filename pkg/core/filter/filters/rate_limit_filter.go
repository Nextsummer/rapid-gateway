package filters

import (
	"context"
	"sync"
	"time"

	"github.com/Nextsummer/rapid-gateway/pkg/core/filter"
	"github.com/Nextsummer/rapid-gateway/pkg/core/model"
	"github.com/Nextsummer/rapid-gateway/pkg/log"
)

const RateLimitFilterName = "rate_limit"

// RateLimitFilter is in-memory rate limit by key (e.g. client IP).
type RateLimitFilter struct {
	mu       sync.Mutex
	counters map[string]*rateCounter
	limit    int           // max requests per window
	window   time.Duration // time window
}

type rateCounter struct {
	count  int
	window time.Time
}

// NewRateLimitFilter creates a rate-limit filter; limit is max requests per window.
func NewRateLimitFilter(limit int, window time.Duration) *RateLimitFilter {
	if limit <= 0 {
		limit = 1000
	}
	if window <= 0 {
		window = time.Second
	}
	return &RateLimitFilter{
		counters: make(map[string]*rateCounter),
		limit:    limit,
		window:   window,
	}
}

func (f *RateLimitFilter) Name() string { return RateLimitFilterName }

func (f *RateLimitFilter) Do(ctx context.Context, req *model.RapidRequest, next filter.FilterChain) (*model.RapidResponse, error) {
	key := req.Header["X-Forwarded-For"]
	if key == "" {
		key = req.Header["X-Real-Ip"]
	}
	if key == "" {
		key = req.Trace.TraceID
	}
	if key == "" {
		key = "default"
	}
	if !f.allow(key) {
		log.Logger().WithField("trace_id", req.Trace.TraceID).WithField("key", key).Warn("rate limit exceeded")
		return &model.RapidResponse{
			StatusCode: 429,
			Header:     map[string]string{"Content-Type": "text/plain"},
			Body:       []byte("rate limit exceeded"),
		}, nil
	}
	return next.Next(ctx, req)
}

func (f *RateLimitFilter) allow(key string) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	now := time.Now()
	c, ok := f.counters[key]
	if !ok || now.Sub(c.window) >= f.window {
		f.counters[key] = &rateCounter{count: 1, window: now}
		return true
	}
	if c.count >= f.limit {
		return false
	}
	c.count++
	return true
}
