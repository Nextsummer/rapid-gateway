package middleware

import (
	"crypto/rand"
	"encoding/hex"

	"github.com/Nextsummer/rapid-gateway/pkg/gateway"
)

const HeaderXRequestID = "X-Request-Id"

// RequestID returns a request-ID middleware: injects/forwards X-Request-Id and writes it to response headers.
func RequestID() gateway.MiddlewareFunc {
	return func(next gateway.HandlerFunc) gateway.HandlerFunc {
		return func(c *gateway.Context) error {
			if c.Request.Header == nil {
				c.Request.Header = make(map[string]string)
			}
			requestID := c.Request.Header[HeaderXRequestID]
			if requestID == "" {
				requestID = genRequestID()
				c.Request.Header[HeaderXRequestID] = requestID
			}
			err := next(c)
			if err != nil {
				return err
			}
			if c.Response != nil && c.Response.Header != nil {
				c.Response.Header[HeaderXRequestID] = requestID
			}
			return nil
		}
	}
}

func genRequestID() string {
	b := make([]byte, 8)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}
