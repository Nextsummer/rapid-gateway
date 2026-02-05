package filters

import (
	"context"

	"github.com/Nextsummer/rapid-gateway/pkg/core/filter"
	"github.com/Nextsummer/rapid-gateway/pkg/core/model"
	"github.com/Nextsummer/rapid-gateway/pkg/core/plugin"
)

const PluginFilterName = "plugin"

// PluginFilter 在转发前按配置执行插件链（加密、JS 等）
type PluginFilter struct {
	Registry *plugin.Registry
	IDs      []string
}

// NewPluginFilter 创建插件过滤器；ids 为空则不执行任何插件
func NewPluginFilter(registry *plugin.Registry, ids []string) *PluginFilter {
	return &PluginFilter{Registry: registry, IDs: ids}
}

func (f *PluginFilter) Name() string { return PluginFilterName }

func (f *PluginFilter) Do(ctx context.Context, req *model.RapidRequest, next filter.FilterChain) (*model.RapidResponse, error) {
	if f.Registry == nil || len(f.IDs) == 0 {
		return next.Next(ctx, req)
	}
	req2, err := f.Registry.Chain(ctx, f.IDs, req)
	if err != nil {
		return nil, err
	}
	return next.Next(ctx, req2)
}
