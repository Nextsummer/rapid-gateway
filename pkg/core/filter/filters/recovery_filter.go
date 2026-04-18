package filters

import (
	"context"

	"github.com/Nextsummer/rapid-gateway/pkg/core/filter"
	"github.com/Nextsummer/rapid-gateway/pkg/core/model"
	"github.com/Nextsummer/rapid-gateway/pkg/log"
)

const RecoveryFilterName = "recovery"

// RecoveryFilter 捕获 panic，返回 500，与链上其他 Filter 统一
type RecoveryFilter struct{}

func NewRecoveryFilter() *RecoveryFilter {
	return &RecoveryFilter{}
}

func (RecoveryFilter) Name() string { return RecoveryFilterName }

func (f *RecoveryFilter) Do(ctx context.Context, req *model.RapidRequest, next filter.FilterChain) (resp *model.RapidResponse, err error) {
	defer func() {
		if r := recover(); r != nil {
			log.Logger().WithField("trace_id", req.Trace.TraceID).Errorf("panic recovered: %v", r)
			resp = &model.RapidResponse{
				StatusCode: 500,
				Header:    map[string]string{"Content-Type": "text/plain"},
				Body:      []byte("Internal Server Error"),
			}
			err = nil
		}
	}()
	resp, err = next.Next(ctx, req)
	return resp, err
}
