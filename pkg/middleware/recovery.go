// Package middleware 提供兼容 Gateway 旧版 MiddlewareFunc 的中间件。
// 新代码请使用统一 Filter 链：pkg/core/filter/filters（RecoveryFilter、RequestIDFilter、LogFilter 等）。
package middleware

import (
	"github.com/Nextsummer/rapid-gateway/pkg/core/model"
	"github.com/Nextsummer/rapid-gateway/pkg/gateway"
	"github.com/Nextsummer/rapid-gateway/pkg/log"
)

// Recovery returns a recovery middleware: catches panic and returns 500.
func Recovery() gateway.MiddlewareFunc {
	return func(next gateway.HandlerFunc) gateway.HandlerFunc {
		return func(c *gateway.Context) error {
			defer func() {
				if r := recover(); r != nil {
					log.Logger().WithField("trace_id", c.TraceID()).Errorf("panic recovered: %v", r)
					c.Response = &model.RapidResponse{
						StatusCode: 500,
						Header:     map[string]string{"Content-Type": "text/plain"},
						Body:       []byte("Internal Server Error"),
					}
				}
			}()
			return next(c)
		}
	}
}
