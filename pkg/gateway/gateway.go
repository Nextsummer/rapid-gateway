package gateway

import (
	"context"
	"errors"
	"os"
	"os/signal"
	"syscall"

	"github.com/Nextsummer/rapid-gateway/pkg/config"
	"github.com/Nextsummer/rapid-gateway/pkg/core/model"
	"github.com/Nextsummer/rapid-gateway/pkg/core/protocol"
	grpcprotocol "github.com/Nextsummer/rapid-gateway/pkg/core/protocol/grpc"
	httpprotocol "github.com/Nextsummer/rapid-gateway/pkg/core/protocol/http"
	mqttprotocol "github.com/Nextsummer/rapid-gateway/pkg/core/protocol/mqtt"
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
		routeResult, err := g.reloadableRouter.Route(c.Ctx, c.Request)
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
		resp, err := g.httpForwarder().Forward(c.Ctx, c.Request, backend)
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
	if mqttSrv := mqttprotocol.NewServer(cfg); mqttSrv.Enabled(cfg) {
		mqttSrv.Init()
		g.servers = append(g.servers, mqttSrv)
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
	var r router.Router
	if len(cfg.HttpBackendURLs) > 0 {
		r = router.NewDefaultRouterFromList(cfg.HttpBackendURLs)
	} else {
		r = router.NewDefaultRouter(cfg.HttpBackendURL)
	}
	g.reloadableRouter.SetRouter(r)
	log.Info.Println("gateway config reloaded.")
}

func (g *Gateway) watchReload() {
	ch := make(chan os.Signal, 1)
	signal.Notify(ch, syscall.SIGHUP)
	for range ch {
		cfg := config.LoadFromPath("")
		g.Reload(cfg)
	}
}
