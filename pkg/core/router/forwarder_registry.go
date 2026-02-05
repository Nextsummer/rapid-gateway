package router

import (
	"context"
	"fmt"
	"sync"

	"github.com/Nextsummer/rapid-gateway/pkg/core/model"
	"github.com/Nextsummer/rapid-gateway/pkg/core/plugin"
)

// ForwarderRegistry 按协议注册 Forwarder，用于多协议转发
type ForwarderRegistry struct {
	mu         sync.RWMutex
	forwarders map[string]Forwarder
}

// NewForwarderRegistry 创建并返回 ForwarderRegistry
func NewForwarderRegistry() *ForwarderRegistry {
	return &ForwarderRegistry{forwarders: make(map[string]Forwarder)}
}

// Register 注册协议对应的 Forwarder
func (f *ForwarderRegistry) Register(protocol string, forwarder Forwarder) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.forwarders[protocol] = forwarder
}

// Get 获取协议对应的 Forwarder
func (f *ForwarderRegistry) Get(protocol string) Forwarder {
	f.mu.RLock()
	defer f.mu.RUnlock()
	return f.forwarders[protocol]
}

// MultiForwardTerminal 多目标转发：对 RouteResult 中每个 Backend 使用对应协议的 Forwarder 转发（多对多）
// 若规则配置了 pluginIds，先执行插件链再转发；入口为 HTTP 时取第一个成功的 HTTP 响应返回
type MultiForwardTerminal struct {
	Router         Router
	Selector       BackendSelector
	Registry       *ForwarderRegistry
	PluginRegistry *plugin.Registry
}

// Next 执行路由 -> 若规则有 pluginIds 则执行插件链 -> 对每个目标并发转发
func (t *MultiForwardTerminal) Next(ctx context.Context, req *model.RapidRequest) (*model.RapidResponse, error) {
	routeResult, err := t.Router.Route(ctx, req)
	if err != nil {
		return nil, fmt.Errorf("route: %w", err)
	}
	if len(routeResult.Backends) == 0 {
		return nil, fmt.Errorf("route: no backend")
	}
	if len(routeResult.FilterIDs) > 0 && t.PluginRegistry != nil {
		req2, err := t.PluginRegistry.Chain(ctx, routeResult.FilterIDs, req)
		if err != nil {
			return nil, fmt.Errorf("plugin: %w", err)
		}
		req = req2
	}

	// 按协议分组：同一协议多个 backend 时用 Selector 选一个；不同协议各选一个并发转发
	type key struct{ protocol string }
	chosen := make(map[key]*BackendInstance)
	for _, b := range routeResult.Backends {
		k := key{b.Protocol}
		if _, ok := chosen[k]; ok {
			continue
		}
		var backend *BackendInstance
		sameProtocol := sameProtocolBackends(routeResult.Backends, b.Protocol)
		if t.Selector != nil && len(sameProtocol) > 1 {
			backend = t.Selector.Select(ctx, sameProtocol)
		}
		if backend == nil {
			backend = &sameProtocol[0]
		}
		chosen[k] = backend
	}

	// 并发转发到各协议目标，用 channel 收集第一个有效响应
	type result struct {
		resp *model.RapidResponse
		err  error
	}
	results := make(chan result, len(chosen))
	for _, backend := range chosen {
		b := backend
		go func() {
			fwd := t.Registry.Get(b.Protocol)
			if fwd == nil {
				results <- result{}
				return
			}
			resp, err := fwd.Forward(ctx, req, b)
			results <- result{resp: resp, err: err}
		}()
	}
	var firstResp *model.RapidResponse
	var firstErr error
	for i := 0; i < len(chosen); i++ {
		r := <-results
		if r.err != nil && firstErr == nil {
			firstErr = r.err
		}
		if firstResp == nil && r.resp != nil {
			if req.Protocol == "http" {
				firstResp = r.resp
			} else {
				firstResp = r.resp
			}
		}
	}

	if firstResp != nil {
		return firstResp, nil
	}
	if firstErr != nil {
		return nil, firstErr
	}
	// 无响应（如纯 MQTT 转发）返回 202
	return &model.RapidResponse{StatusCode: 202, Body: []byte("accepted")}, nil
}

func sameProtocolBackends(backends []BackendInstance, protocol string) []BackendInstance {
	var out []BackendInstance
	for _, b := range backends {
		if b.Protocol == protocol {
			out = append(out, b)
		}
	}
	return out
}
