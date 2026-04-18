package plugin

import (
	"context"
	"strings"
	"sync"

	"github.com/Nextsummer/rapid-gateway/pkg/core/model"
)

// Plugin 转发过程中的数据处理插件，可对请求体进行加密、脚本变换等
type Plugin interface {
	ID() string
	Process(ctx context.Context, req *model.RapidRequest) (*model.RapidRequest, error)
}

// PluginFactory 根据 id 与 config 创建插件，用于内置/外部扩展；type 由注册时的名字决定（如 "encrypt","js"）
type PluginFactory func(id string, config map[string]string) (Plugin, error)

// Registry 插件注册表：按 ID 获取插件，支持工厂扩展与从配置创建
type Registry struct {
	mu        sync.RWMutex
	plugins   map[string]Plugin
	factories map[string]PluginFactory
}

// NewRegistry 创建插件注册表
func NewRegistry() *Registry {
	return &Registry{
		plugins:   make(map[string]Plugin),
		factories: make(map[string]PluginFactory),
	}
}

// RegisterFactory 注册插件类型工厂，支持自定义扩展；同名会覆盖
func (r *Registry) RegisterFactory(typeName string, factory PluginFactory) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.factories == nil {
		r.factories = make(map[string]PluginFactory)
	}
	r.factories[typeName] = factory
}

// CreateFromDef 根据类型与配置创建插件（不注册）；config 可为 nil
func (r *Registry) CreateFromDef(id, typeName string, config map[string]string) (Plugin, error) {
	r.mu.RLock()
	f := r.factories[typeName]
	r.mu.RUnlock()
	if f == nil {
		return nil, nil
	}
	if config == nil {
		config = make(map[string]string)
	}
	return f(id, config)
}

// Register 注册插件实例
func (r *Registry) Register(p Plugin) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.plugins == nil {
		r.plugins = make(map[string]Plugin)
	}
	r.plugins[p.ID()] = p
}

// Get 按 ID 获取插件
func (r *Registry) Get(id string) Plugin {
	r.mu.RLock()
	defer r.mu.RUnlock()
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

// ParsePluginID 解析 "type:param" 为 (type, param)；无冒号则 type 为 id 整体，param 为空
func ParsePluginID(id string) (typeName, param string) {
	i := strings.Index(id, ":")
	if i < 0 {
		return id, ""
	}
	return id[:i], id[i+1:]
}
