package middleware

import (
	"github.com/Nextsummer/rapid-gateway/pkg/gateway"
	"github.com/Nextsummer/rapid-gateway/pkg/log"
)

// Logger returns a logger middleware: logs request in/out and trace_id.
func Logger() gateway.MiddlewareFunc {
	return func(next gateway.HandlerFunc) gateway.HandlerFunc {
		return func(c *gateway.Context) error {
			traceID := c.TraceID()
			if traceID == "" {
				traceID = "-"
			}
			log.Logger().WithField("trace_id", traceID).WithField("method", c.Request.Method).WithField("path", c.Request.Path).Info("request in")
			err := next(c)
			if err != nil {
				log.Logger().WithField("trace_id", traceID).Warnf("request error: %v", err)
				return err
			}
			if c.Response != nil {
				log.Logger().WithField("trace_id", traceID).WithField("status", c.Response.StatusCode).Info("request out")
			}
			return nil
		}
	}
}
