package gateway

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/signal"
	"strings"
	"syscall"

	"github.com/Nextsummer/rapid-gateway/pkg/config"
	"github.com/Nextsummer/rapid-gateway/pkg/core/filter"
	"github.com/Nextsummer/rapid-gateway/pkg/core/filter/filters"
	"github.com/Nextsummer/rapid-gateway/pkg/core/model"
	"github.com/Nextsummer/rapid-gateway/pkg/core/plugin"
	"github.com/Nextsummer/rapid-gateway/pkg/core/protocol"
	grpcprotocol "github.com/Nextsummer/rapid-gateway/pkg/core/protocol/grpc"
	httpprotocol "github.com/Nextsummer/rapid-gateway/pkg/core/protocol/http"
	"github.com/Nextsummer/rapid-gateway/pkg/core/router"
	"github.com/Nextsummer/rapid-gateway/pkg/core/trace"
	"github.com/Nextsummer/rapid-gateway/pkg/handler"
	"github.com/Nextsummer/rapid-gateway/pkg/log"
)

var errNoBackend = errors.New("no backend")

// HandlerFunc is the request handler type: func(c *Context) error（仅 Terminal 使用）
type HandlerFunc func(c *Context) error

// MiddlewareFunc 为兼容旧版 Gateway 中间件保留（已弃用）。
// Deprecated: 新代码请使用统一的 Filter 链（pkg/core/filter）。
type MiddlewareFunc func(next HandlerFunc) HandlerFunc

// Gateway 使用统一 Filter 链：Recovery → RequestID → Log → [PluginFilter] → Terminal
type Gateway struct {
	config           config.RapidConfig
	filters          []filter.Filter
	handler          HandlerFunc // terminal: route + forward
	servers          []protocol.ProtocolServer
	reloadableRouter *router.ReloadableRouter
	strategyRouter   *router.ReloadableStrategyRouter
	selector         router.BackendSelector
	pluginRegistry   *plugin.Registry
}

// New creates a gateway instance (recommended entry).
func New(cfg config.RapidConfig) *Gateway {
	g := &Gateway{config: cfg}
	g.initRouter()
	g.buildHandler()
	return g
}

// Default creates a gateway with default config (loaded from config file + env).
func Default() *Gateway {
	cfg := config.LoadFromPath("")
	return New(cfg)
}

func (g *Gateway) initRouter() {
	cfg := g.config

	// 优先使用路由策略文件（多对多、统一维护后端）
	routeFile := strings.TrimSpace(cfg.RouteStrategyFile)
	if routeFile == "" {
		routeFile = "conf/routes.json"
	}
	if routeFile != "" {
		strat, err := router.NewReloadableStrategyRouter(routeFile)
		if err != nil {
			// 加载失败则退回默认路由（基于 httpBackendURL(s)）
			log.Warn.Printf("gateway: route strategy load %s failed: %v (fallback to default router)", routeFile, err)
		} else {
			g.strategyRouter = strat
			g.selector = router.NewRoundRobinSelector()
			return
		}
	}

	// 默认路由：基于 httpBackendURL / httpBackendURLs
	var r router.Router
	if len(cfg.HttpBackendURLs) > 0 {
		r = router.NewDefaultRouterFromList(cfg.HttpBackendURLs)
	} else {
		r = router.NewDefaultRouter(cfg.HttpBackendURL)
	}
	g.reloadableRouter = router.NewReloadableRouter(r)
	g.selector = router.NewRoundRobinSelector()
}

func (g *Gateway) buildHandler() {
	// Terminal: route + load balance + forward
	terminal := func(c *Context) error {
		var (
			routeResult *router.RouteResult
			err         error
		)

		if g.strategyRouter != nil {
			routeResult, err = g.strategyRouter.Route(c.Ctx, c.Request)
		} else if g.reloadableRouter != nil {
			routeResult, err = g.reloadableRouter.Route(c.Ctx, c.Request)
		} else {
			return errNoBackend
		}

		if err != nil {
			return err
		}
		if len(routeResult.Backends) == 0 {
			return errNoBackend
		}
		req := c.Request
		if len(routeResult.FilterIDs) > 0 && g.pluginRegistry != nil {
			req2, errP := g.pluginRegistry.Chain(c.Ctx, routeResult.FilterIDs, req)
			if errP != nil {
				return errP
			}
			req = req2
		}
		var backend *router.BackendInstance
		if g.selector != nil {
			backend = g.selector.Select(c.Ctx, routeResult.Backends)
		}
		if backend == nil {
			backend = &routeResult.Backends[0]
		}

		// 根据 backend 协议选择合适的 forwarder（支持 http、grpc 等多协议）
		var resp *model.RapidResponse
		switch strings.ToLower(strings.TrimSpace(backend.Protocol)) {
		case "", "http":
			resp, err = g.httpForwarder().Forward(c.Ctx, req, backend)
		case "grpc":
			resp, err = grpcprotocol.NewForwarder().Forward(c.Ctx, req, backend)
		default:
			err = fmt.Errorf("gateway: unsupported backend protocol %s", backend.Protocol)
		}
		if err != nil {
			return err
		}
		c.Response = resp
		return nil
	}
	g.handler = terminal
}

func (g *Gateway) httpForwarder() *httpprotocol.Forwarder {
	client := httpprotocol.NewClient(g.config)
	return httpprotocol.NewForwarder(client)
}

// gatewayTerminalAdapter 将 Gateway.handler 适配为 filter.FilterChain，用于统一 Filter 链
type gatewayTerminalAdapter struct{ g *Gateway }

func (a *gatewayTerminalAdapter) Next(ctx context.Context, req *model.RapidRequest) (*model.RapidResponse, error) {
	c := NewContext(ctx, req)
	if err := a.g.handler(c); err != nil {
		return nil, err
	}
	return c.Response, nil
}

func (g *Gateway) initServers() {
	cfg := g.config
	// 使用策略时初始化插件注册表（供按路由 pluginIds 执行）
	routeFile := strings.TrimSpace(cfg.RouteStrategyFile)
	if routeFile == "" {
		routeFile = "conf/routes.json"
	}
	if g.strategyRouter != nil && g.pluginRegistry == nil {
		g.pluginRegistry = plugin.NewRegistry()
		plugin.RegisterBuiltinFactories(g.pluginRegistry)
		if cfg.PluginConfigFile != "" {
			_ = plugin.LoadFromFile(g.pluginRegistry, cfg.PluginConfigFile)
		}
		_ = router.RegisterPluginsFromStrategyFile(g.pluginRegistry, routeFile, cfg)
	}
	// 统一 Filter 链：默认 Recovery → RequestID → Log，可选 PluginFilter，最后 Terminal
	terminal := &gatewayTerminalAdapter{g}
	list := g.filters
	if len(list) == 0 {
		list = []filter.Filter{
			filters.NewRecoveryFilter(),
			filters.NewRequestIDFilter(),
			filters.NewLogFilter(),
		}
	}
	// 若配置了 pluginChain，确保插件已注册并加入 PluginFilter
	if strings.TrimSpace(cfg.PluginChain) != "" {
		if g.pluginRegistry == nil {
			g.pluginRegistry = plugin.NewRegistry()
			plugin.RegisterBuiltinFactories(g.pluginRegistry)
			if cfg.PluginConfigFile != "" {
				_ = plugin.LoadFromFile(g.pluginRegistry, cfg.PluginConfigFile)
			}
			_ = router.RegisterPluginsFromStrategyFile(g.pluginRegistry, routeFile, cfg)
		}
		ids := plugin.ParsePluginChain(cfg.PluginChain)
		if len(ids) > 0 {
			for _, id := range ids {
				if g.pluginRegistry.Get(id) != nil {
					continue
				}
				typeName, param := plugin.ParsePluginID(id)
				var p plugin.Plugin
				switch typeName {
				case "encrypt":
					if cfg.PluginEncryptKey != "" {
						p, _ = g.pluginRegistry.CreateFromDef(id, "encrypt", map[string]string{"key": cfg.PluginEncryptKey, "mode": "encrypt"})
					}
				case "js":
					if param != "" {
						p, _ = g.pluginRegistry.CreateFromDef(id, "js", map[string]string{"path": param})
					}
				default:
					p, _ = g.pluginRegistry.CreateFromDef(id, typeName, map[string]string{"path": param})
				}
				if p != nil {
					g.pluginRegistry.Register(p)
				}
			}
			list = append(list, filters.NewPluginFilter(g.pluginRegistry, ids))
		}
	}
	chain := filter.NewChain(list, terminal)
	httpSrv := httpprotocol.NewServerWithChain(cfg, chain)
	if httpSrv.Enabled(cfg) {
		httpSrv.Init()
		g.servers = append(g.servers, httpSrv)
	}
	if grpcSrv := grpcprotocol.NewServer(cfg); grpcSrv.Enabled(cfg) {
		grpcSrv.Init()
		g.servers = append(g.servers, grpcSrv)
	}
}

// Use 向 Filter 链追加 Filter；未调用时使用默认链 Recovery → RequestID → Log
func (g *Gateway) Use(f ...filter.Filter) {
	g.filters = append(g.filters, f...)
}

// UseMiddleware 兼容旧版 Gateway 中间件写法：把 MiddlewareFunc 适配到统一 Filter 链中。
// Deprecated: 新代码请直接使用 g.Use(filter.Filter...)。
func (g *Gateway) UseMiddleware(m ...MiddlewareFunc) {
	if len(m) == 0 {
		return
	}
	g.Use(&middlewareAdapterFilter{middlewares: m})
}

type middlewareAdapterFilter struct {
	middlewares []MiddlewareFunc
}

func (middlewareAdapterFilter) Name() string { return "middleware_adapter" }

func (f *middlewareAdapterFilter) Do(ctx context.Context, req *model.RapidRequest, next filter.FilterChain) (*model.RapidResponse, error) {
	c := NewContext(ctx, req)
	terminal := func(c *Context) error {
		resp, err := next.Next(ctx, c.Request)
		if err != nil {
			return err
		}
		c.Response = resp
		return nil
	}
	h := terminal
	for i := len(f.middlewares) - 1; i >= 0; i-- {
		h = f.middlewares[i](h)
	}
	if err := h(c); err != nil {
		return nil, err
	}
	return c.Response, nil
}

// Start starts all enabled protocol servers (creates them from config on first call).
func (g *Gateway) Start() {
	if len(g.servers) == 0 {
		g.initServers()
	}
	for _, srv := range g.servers {
		s := srv
		go s.Start()
	}
	go g.watchReload()
	log.Info.Println("gateway started.")
}

// Run starts and blocks.
func (g *Gateway) Run() {
	g.Start()
	select {}
}

// Shutdown gracefully shuts down the gateway.
func (g *Gateway) Shutdown() {
	for _, srv := range g.servers {
		srv.Shutdown()
	}
}

// Handle implements core.Handler；当 HTTP 使用 Filter 链时由链末端返回，此处保留供直接调用
func (g *Gateway) Handle(ctx context.Context, req *model.RapidRequest) (*model.RapidResponse, error) {
	ctx = trace.WithContext(ctx, req.Trace)
	c := NewContext(ctx, req)
	if err := g.handler(c); err != nil {
		return nil, err
	}
	return c.Response, nil
}

var _ handler.Handler = (*Gateway)(nil)

// Reload hot-reloads config (atomically replaces router).
func (g *Gateway) Reload(cfg config.RapidConfig) {
	g.config = cfg

	// 使用路由策略时，优先重新加载策略文件
	routeFile := strings.TrimSpace(cfg.RouteStrategyFile)
	if routeFile == "" {
		routeFile = "conf/routes.json"
	}
	if g.strategyRouter != nil && routeFile != "" {
		if g.pluginRegistry != nil {
			_ = router.RegisterPluginsFromStrategyFile(g.pluginRegistry, routeFile, cfg)
		}
		if err := g.strategyRouter.Reload(); err != nil {
			log.Warn.Printf("gateway strategy reload: %v", err)
		} else {
			log.Info.Println("gateway config reloaded (strategy updated).")
		}
		return
	}

	// 否则更新默认路由的 backend 列表
	if g.reloadableRouter != nil {
		var r router.Router
		if len(cfg.HttpBackendURLs) > 0 {
			r = router.NewDefaultRouterFromList(cfg.HttpBackendURLs)
		} else {
			r = router.NewDefaultRouter(cfg.HttpBackendURL)
		}
		g.reloadableRouter.SetRouter(r)
		log.Info.Println("gateway config reloaded.")
	}
}

func (g *Gateway) watchReload() {
	ch := make(chan os.Signal, 1)
	signal.Notify(ch, syscall.SIGHUP)
	for range ch {
		cfg := config.LoadFromPath("")
		g.Reload(cfg)
	}
}
