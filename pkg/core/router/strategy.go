package router

import (
	"context"
	"fmt"
	"strings"
	"sync"

	"github.com/Nextsummer/rapid-gateway/pkg/core/model"
)

// RouteRule 定义单条路由规则：来源协议 -> 多个目标
type RouteRule struct {
	Source    string       `json:"source"`    // http, mqtt, grpc
	Targets   []TargetDest `json:"targets"`   // 可转发到的目标列表，支持多对多
	PluginIDs []string     `json:"pluginIds"` // 可选：该规则使用的插件 ID 列表
}

// TargetDest 表示一个转发目标（协议+地址列表）
type TargetDest struct {
	Protocol string   `json:"protocol"` // http, mqtt, grpc
	Addrs    []string `json:"addrs"`    // 目标地址，如 http://host:port、tcp://broker:1883、host:9090
	Topic    string   `json:"topic"`    // MQTT 专用：转发到的 topic，空则用请求 Path
}

// RouteStrategy 路由策略配置（可从 JSON 加载）
type RouteStrategy struct {
	Rules []RouteRule `json:"rules"`
	mu    sync.RWMutex
}

// StrategyRouter 根据来源协议与策略配置，返回多目标 Backends（多对多）
type StrategyRouter struct {
	mu       sync.RWMutex
	strategy *RouteStrategy
}

// NewStrategyRouter 从路由策略创建路由器
func NewStrategyRouter(s *RouteStrategy) *StrategyRouter {
	return &StrategyRouter{strategy: s}
}

// Route 根据 req.Protocol 匹配规则，返回所有目标 Backends（可能混合 http/mqtt/grpc）
func (r *StrategyRouter) Route(ctx context.Context, req *model.RapidRequest) (*RouteResult, error) {
	r.mu.RLock()
	strategy := r.strategy
	r.mu.RUnlock()
	if strategy == nil {
		return nil, fmt.Errorf("router: strategy not configured")
	}
	strategy.mu.RLock()
	defer strategy.mu.RUnlock()

	source := strings.ToLower(strings.TrimSpace(req.Protocol))
	for _, rule := range strategy.Rules {
		if strings.ToLower(strings.TrimSpace(rule.Source)) != source {
			continue
		}
		var backends []BackendInstance
		//var filterIDs []string
		for _, t := range rule.Targets {
			protocol := strings.ToLower(strings.TrimSpace(t.Protocol))
			for i, addr := range t.Addrs {
				addr = strings.TrimSpace(addr)
				if addr == "" {
					continue
				}
				id := fmt.Sprintf("%s-%s-%d", rule.Source, protocol, i)
				b := BackendInstance{ID: id, Addr: addr, Protocol: protocol}
				if t.Protocol == "mqtt" && t.Topic != "" {
					b.Meta = map[string]string{"topic": t.Topic}
				}
				backends = append(backends, b)
			}
		}
		if len(backends) == 0 {
			continue
		}
		return &RouteResult{
			BackendID: source,
			Backends:  backends,
			FilterIDs: rule.PluginIDs,
		}, nil
	}
	return nil, fmt.Errorf("router: no rule for source protocol %s", source)
}

// SetStrategy 更新策略（热加载用）
func (r *StrategyRouter) SetStrategy(s *RouteStrategy) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.strategy = s
}
