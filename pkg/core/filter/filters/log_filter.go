package filters

import (
	"context"

	"github.com/Nextsummer/rapid-gateway/pkg/core/filter"
	"github.com/Nextsummer/rapid-gateway/pkg/core/model"
	"github.com/Nextsummer/rapid-gateway/pkg/log"
)

const LogFilterName = "log"

// LogFilter logs request and response with trace_id.
type LogFilter struct{}

func NewLogFilter() *LogFilter { return &LogFilter{} }

func (LogFilter) Name() string { return LogFilterName }

func (f *LogFilter) Do(ctx context.Context, req *model.RapidRequest, next filter.FilterChain) (*model.RapidResponse, error) {
	traceID := req.Trace.TraceID
	if traceID == "" {
		traceID = "-"
	}
	log.Logger().WithField("trace_id", traceID).WithField("method", req.Method).WithField("path", req.Path).Info("request in")
	resp, err := next.Next(ctx, req)
	if err != nil {
		log.Logger().WithField("trace_id", traceID).Warnf("request error: %v", err)
		return nil, err
	}
	log.Logger().WithField("trace_id", traceID).WithField("status", resp.StatusCode).Info("request out")
	return resp, nil
}
