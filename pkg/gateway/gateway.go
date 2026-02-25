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
	"github.com/Nextsummer/rapid-gateway/pkg/core/model"
	"github.com/Nextsummer/rapid-gateway/pkg/core/protocol"
	grpcprotocol "github.com/Nextsummer/rapid-gateway/pkg/core/protocol/grpc"
	httpprotocol "github.com/Nextsummer/rapid-gateway/pkg/core/protocol/http"
	"github.com/Nextsummer/rapid-gateway/pkg/core/router"
	"github.com/Nextsummer/rapid-gateway/pkg/core/trace"
	"github.com/Nextsummer/rapid-gateway/pkg/handler"
	"github.com/Nextsummer/rapid-gateway/pkg/log"
)

var errNoBackend = errors.New("no backend")

// HandlerFunc is the request handler type: func(c *Context) error
type HandlerFunc func(c *Context) error

// MiddlewareFunc wraps next and returns a new HandlerFunc (middleware).
type MiddlewareFunc func(next HandlerFunc) HandlerFunc

// Gateway is the gateway engine and unified entry.
type Gateway struct {
	config           config.RapidConfig
	middleware       []MiddlewareFunc
	handler          HandlerFunc // terminal: route + forward
	servers          []protocol.ProtocolServer
	reloadableRouter *router.ReloadableRouter
	strategyRouter   *router.ReloadableStrategyRouter
	selector         router.BackendSelector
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
	if strings.TrimSpace(cfg.RouteStrategyFile) != "" {
		strat, err := router.NewReloadableStrategyRouter(cfg.RouteStrategyFile)
		if err != nil {
			// 加载失败则退回默认路由（基于 httpBackendURL(s)）
			log.Warn.Printf("gateway: route strategy load %s failed: %v (fallback to default router)", cfg.RouteStrategyFile, err)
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
			resp, err = g.httpForwarder().Forward(c.Ctx, c.Request, backend)
		case "grpc":
			resp, err = grpcprotocol.NewForwarder().Forward(c.Ctx, c.Request, backend)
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

func (g *Gateway) initServers() {
	cfg := g.config
	httpSrv := httpprotocol.NewServerWithHandler(cfg, g)
	if httpSrv.Enabled(cfg) {
		httpSrv.Init()
		g.servers = append(g.servers, httpSrv)
	}
	if grpcSrv := grpcprotocol.NewServer(cfg); grpcSrv.Enabled(cfg) {
		grpcSrv.Init()
		g.servers = append(g.servers, grpcSrv)
	}
}

// chain wraps middleware from outer to inner around handler, returns final HandlerFunc.
func (g *Gateway) chain() HandlerFunc {
	h := g.handler
	for i := len(g.middleware) - 1; i >= 0; i-- {
		h = g.middleware[i](h)
	}
	return h
}

// Use registers middleware.
func (g *Gateway) Use(m ...MiddlewareFunc) {
	g.middleware = append(g.middleware, m...)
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

// Handle implements core.Handler; called by HTTP and other protocol layers.
func (g *Gateway) Handle(ctx context.Context, req *model.RapidRequest) (*model.RapidResponse, error) {
	ctx = trace.WithContext(ctx, req.Trace)
	c := NewContext(ctx, req)
	if err := g.chain()(c); err != nil {
		return nil, err
	}
	return c.Response, nil
}

var _ handler.Handler = (*Gateway)(nil)

// Reload hot-reloads config (atomically replaces router).
func (g *Gateway) Reload(cfg config.RapidConfig) {
	g.config = cfg

	// 使用路由策略时，优先重新加载策略文件
	if g.strategyRouter != nil && strings.TrimSpace(cfg.RouteStrategyFile) != "" {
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
