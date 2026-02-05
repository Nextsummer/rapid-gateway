package plugin

import (
	"context"

	"github.com/Nextsummer/rapid-gateway/pkg/core/model"
)

// Plugin 转发过程中的数据处理插件，可对请求体进行加密、脚本变换等
type Plugin interface {
	ID() string
	Process(ctx context.Context, req *model.RapidRequest) (*model.RapidRequest, error)
}

// Registry 插件注册表，按 ID 获取插件
type Registry struct {
	plugins map[string]Plugin
}

// NewRegistry 创建插件注册表
func NewRegistry() *Registry {
	return &Registry{plugins: make(map[string]Plugin)}
}

// Register 注册插件
func (r *Registry) Register(p Plugin) {
	if r.plugins == nil {
		r.plugins = make(map[string]Plugin)
	}
	r.plugins[p.ID()] = p
}

// Get 按 ID 获取插件
func (r *Registry) Get(id string) Plugin {
	return r.plugins[id]
}

// Chain 按 ID 列表顺序执行插件
func (r *Registry) Chain(ctx context.Context, ids []string, req *model.RapidRequest) (*model.RapidRequest, error) {
	current := req
	for _, id := range ids {
		p := r.Get(id)
		if p == nil {
			continue
		}
		next, err := p.Process(ctx, current)
		if err != nil {
			return nil, err
		}
		if next != nil {
			current = next
		}
	}
	return current, nil
}
