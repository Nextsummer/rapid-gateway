package middleware

import (
	"strings"

	"github.com/Nextsummer/rapid-gateway/pkg/core/model"
	"github.com/Nextsummer/rapid-gateway/pkg/gateway"
	"github.com/Nextsummer/rapid-gateway/pkg/log"
)

const (
	HeaderAuth    = "Authorization"
	HeaderXApiKey = "X-Api-Key"
)

// Auth returns an auth middleware: validates Authorization Bearer or X-Api-Key; empty apiKeys only checks presence.
func Auth(apiKeys []string, requireAuth bool) gateway.MiddlewareFunc {
	set := make(map[string]struct{})
	for _, k := range apiKeys {
		if k != "" {
			set[k] = struct{}{}
		}
	}
	return func(next gateway.HandlerFunc) gateway.HandlerFunc {
		return func(c *gateway.Context) error {
			token := ""
			if auth := c.Request.Header[HeaderAuth]; auth != "" {
				if strings.HasPrefix(strings.TrimSpace(auth), "Bearer ") {
					token = strings.TrimSpace(strings.TrimPrefix(auth, "Bearer "))
				}
			}
			if token == "" {
				token = c.Request.Header[HeaderXApiKey]
			}
			if token == "" {
				if requireAuth {
					log.Logger().WithField("trace_id", c.TraceID()).Warn("auth: missing credentials")
					c.Response = &model.RapidResponse{
						StatusCode: 401,
						Header:     map[string]string{"Content-Type": "text/plain"},
						Body:       []byte("unauthorized"),
					}
					return nil
				}
				return next(c)
			}
			if len(set) > 0 {
				if _, ok := set[token]; !ok {
					log.Logger().WithField("trace_id", c.TraceID()).Warn("auth: invalid key")
					c.Response = &model.RapidResponse{
						StatusCode: 403,
						Header:     map[string]string{"Content-Type": "text/plain"},
						Body:       []byte("forbidden"),
					}
					return nil
				}
			}
			return next(c)
		}
	}
}
