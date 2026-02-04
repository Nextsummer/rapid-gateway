package middleware

import (
	"sync"
	"time"

	"github.com/Nextsummer/rapid-gateway/pkg/core/model"
	"github.com/Nextsummer/rapid-gateway/pkg/gateway"
	"github.com/Nextsummer/rapid-gateway/pkg/log"
)

// RateLimit returns a rate-limit middleware: limits to limit requests per window by key (e.g. X-Forwarded-For).
func RateLimit(limit int, window time.Duration) gateway.MiddlewareFunc {
	if limit <= 0 {
		limit = 1000
	}
	if window <= 0 {
		window = time.Second
	}
	type bucket struct {
		count  int
		window time.Time
	}
	var mu sync.Mutex
	buckets := make(map[string]*bucket)
	return func(next gateway.HandlerFunc) gateway.HandlerFunc {
		return func(c *gateway.Context) error {
			key := c.Request.Header["X-Forwarded-For"]
			if key == "" {
				key = c.Request.Header["X-Real-Ip"]
			}
			if key == "" {
				key = c.TraceID()
			}
			if key == "" {
				key = "default"
			}
			mu.Lock()
			b, ok := buckets[key]
			now := time.Now()
			if !ok || now.Sub(b.window) >= window {
				buckets[key] = &bucket{count: 1, window: now}
				mu.Unlock()
				return next(c)
			}
			if b.count >= limit {
				mu.Unlock()
				log.Logger().WithField("trace_id", c.TraceID()).WithField("key", key).Warn("rate limit exceeded")
				c.Response = &model.RapidResponse{
					StatusCode: 429,
					Header:     map[string]string{"Content-Type": "text/plain"},
					Body:       []byte("rate limit exceeded"),
				}
				return nil
			}
			b.count++
			mu.Unlock()
			return next(c)
		}
	}
}
