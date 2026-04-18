package router

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/Nextsummer/rapid-gateway/pkg/config"
	"github.com/Nextsummer/rapid-gateway/pkg/core/model"
	"github.com/Nextsummer/rapid-gateway/pkg/core/plugin"
)

// LoadRouteStrategy 从 JSON 文件加载路由策略；path 为空则返回空策略
func LoadRouteStrategy(path string) (*RouteStrategy, error) {
	path = filepath.Clean(path)
	if path == "" || path == "." {
		return &RouteStrategy{Rules: nil}, nil
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("route strategy load %s: %w", path, err)
	}
	var s RouteStrategy
	if err := json.Unmarshal(data, &s); err != nil {
		return nil, fmt.Errorf("route strategy parse %s: %w", path, err)
	}
	return &s, nil
}

// RegisterPluginsFromStrategyFile 根据路由策略文件中各规则的 pluginIds 注册插件（使用 Registry 工厂创建）
func RegisterPluginsFromStrategyFile(registry *plugin.Registry, filePath string, cfg config.RapidConfig) error {
	s, err := LoadRouteStrategy(filePath)
	if err != nil {
		return err
	}
	seen := make(map[string]bool)
	for _, rule := range s.Rules {
		for _, id := range rule.PluginIDs {
			id = strings.TrimSpace(id)
			if id == "" || seen[id] {
				continue
			}
			seen[id] = true
			typeName, param := plugin.ParsePluginID(id)
			var p plugin.Plugin
			switch typeName {
			case "encrypt":
				if cfg.PluginEncryptKey == "" {
					continue
				}
				p, _ = registry.CreateFromDef(id, "encrypt", map[string]string{"key": cfg.PluginEncryptKey, "mode": "encrypt"})
			case "js":
				if param == "" {
					continue
				}
				p, _ = registry.CreateFromDef(id, "js", map[string]string{"path": param})
			default:
				// 自定义类型：由外部通过 RegisterFactory 注册；param 传入 config["path"]，也可在 pluginConfigFile 中完整定义
				cfgMap := map[string]string{"path": param}
				if param != "" {
					cfgMap["param"] = param
				}
				p, _ = registry.CreateFromDef(id, typeName, cfgMap)
			}
			if p != nil {
				registry.Register(p)
			}
		}
	}
	return nil
}

// ReloadableStrategyRouter 包装 StrategyRouter，支持从文件热加载
type ReloadableStrategyRouter struct {
	mu       sync.RWMutex
	inner    *StrategyRouter
	filePath string
}

// NewReloadableStrategyRouter 创建可热加载的策略路由器；filePath 为策略 JSON 路径
func NewReloadableStrategyRouter(filePath string) (*ReloadableStrategyRouter, error) {
	s, err := LoadRouteStrategy(filePath)
	if err != nil {
		return nil, err
	}
	return &ReloadableStrategyRouter{
		inner:    NewStrategyRouter(s),
		filePath: filePath,
	}, nil
}

// Route 委托给当前 StrategyRouter
func (r *ReloadableStrategyRouter) Route(ctx context.Context, req *model.RapidRequest) (*RouteResult, error) {
	r.mu.RLock()
	inner := r.inner
	r.mu.RUnlock()
	if inner == nil {
		return nil, errRouterNotConfigured
	}
	return inner.Route(ctx, req)
}

// Reload 重新从文件加载策略并替换
func (r *ReloadableStrategyRouter) Reload() error {
	s, err := LoadRouteStrategy(r.filePath)
	if err != nil {
		return err
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	r.inner.SetStrategy(s)
	return nil
}
