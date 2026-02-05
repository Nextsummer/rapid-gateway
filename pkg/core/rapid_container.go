package core

import (
	"os"
	"os/signal"
	"strings"
	"syscall"

	"github.com/Nextsummer/rapid-gateway/pkg/config"
	"github.com/Nextsummer/rapid-gateway/pkg/core/filter"
	"github.com/Nextsummer/rapid-gateway/pkg/core/filter/filters"
	"github.com/Nextsummer/rapid-gateway/pkg/core/plugin"
	"github.com/Nextsummer/rapid-gateway/pkg/core/protocol"
	grpcprotocol "github.com/Nextsummer/rapid-gateway/pkg/core/protocol/grpc"
	httpprotocol "github.com/Nextsummer/rapid-gateway/pkg/core/protocol/http"
	mqttprotocol "github.com/Nextsummer/rapid-gateway/pkg/core/protocol/mqtt"
	"github.com/Nextsummer/rapid-gateway/pkg/core/router"
	"github.com/Nextsummer/rapid-gateway/pkg/log"
)

// RapidContainer is the gateway container: registers and starts ProtocolServers by config; supports config hot reload.
type RapidContainer struct {
	rapidConfig       config.RapidConfig
	reloadableRouter  *router.ReloadableRouter
	strategyRouter    *router.ReloadableStrategyRouter
	selector          router.BackendSelector
	forwarderRegistry *router.ForwarderRegistry
	pluginRegistry    *plugin.Registry
	servers           []protocol.ProtocolServer
}

// NewRapidContainer creates the container and initializes it.
func NewRapidContainer(rapidConfig config.RapidConfig) *RapidContainer {
	r := &RapidContainer{rapidConfig: rapidConfig}
	r.Init()
	return r
}

func (r *RapidContainer) initialRouter() router.Router {
	cfg := r.rapidConfig
	if len(cfg.HttpBackendURLs) > 0 {
		return router.NewDefaultRouterFromList(cfg.HttpBackendURLs)
	}
	return router.NewDefaultRouter(cfg.HttpBackendURL)
}

// Init initializes router, plugin registry, filter chain and enabled protocol servers.
func (r *RapidContainer) Init() {
	cfg := r.rapidConfig
	r.selector = router.NewRoundRobinSelector()

	// 插件注册表：从 PluginChain 解析并注册 encrypt、js 等
	r.pluginRegistry = plugin.NewRegistry()
	if chain := strings.TrimSpace(cfg.PluginChain); chain != "" {
		ids := plugin.ParsePluginChain(chain)
		for _, id := range ids {
			if id == "encrypt" && cfg.PluginEncryptKey != "" {
				if p, err := plugin.NewEncryptPlugin("encrypt", cfg.PluginEncryptKey, "encrypt"); err == nil {
					r.pluginRegistry.Register(p)
				}
			} else if strings.HasPrefix(id, "js:") {
				path := strings.TrimPrefix(id, "js:")
				if p, err := plugin.NewJsPlugin(id, path); err == nil {
					r.pluginRegistry.Register(p)
				}
			}
		}
	}

	var httpChain filter.FilterChain
	useStrategy := strings.TrimSpace(cfg.RouteStrategyFile) != ""

	if useStrategy {
		if err := router.RegisterPluginsFromStrategyFile(r.pluginRegistry, cfg.RouteStrategyFile, cfg); err != nil {
			log.Warn.Printf("register plugins from strategy: %v", err)
		}
		strat, err := router.NewReloadableStrategyRouter(cfg.RouteStrategyFile)
		if err != nil {
			log.Warn.Printf("route strategy load %s: %v (using default router)", cfg.RouteStrategyFile, err)
			useStrategy = false
		} else {
			r.strategyRouter = strat
			r.forwarderRegistry = router.NewForwarderRegistry()
			httpClient := httpprotocol.NewClient(cfg)
			r.forwarderRegistry.Register("http", httpprotocol.NewForwarder(httpClient))
			r.forwarderRegistry.Register("mqtt", mqttprotocol.NewForwarder())
			r.forwarderRegistry.Register("grpc", grpcprotocol.NewForwarder())
			terminal := &router.MultiForwardTerminal{
				Router:         strat,
				Selector:       r.selector,
				Registry:       r.forwarderRegistry,
				PluginRegistry: r.pluginRegistry,
			}
			filtersList := []filter.Filter{filters.NewRequestIDFilter(), filters.NewLogFilter()}
			if len(plugin.ParsePluginChain(cfg.PluginChain)) > 0 {
				filtersList = append(filtersList, filters.NewPluginFilter(r.pluginRegistry, plugin.ParsePluginChain(cfg.PluginChain)))
			}
			httpChain = filter.NewChain(filtersList, terminal)
		}
	}
	if !useStrategy {
		r.reloadableRouter = router.NewReloadableRouter(r.initialRouter())
		httpClient := httpprotocol.NewClient(cfg)
		fwd := httpprotocol.NewForwarder(httpClient)
		terminal := &filter.RouteForwardTerminal{
			Router:         r.reloadableRouter,
			Selector:       r.selector,
			Forwarder:      fwd,
			PluginRegistry: r.pluginRegistry,
		}
		filtersList := []filter.Filter{filters.NewRequestIDFilter(), filters.NewLogFilter()}
		if len(plugin.ParsePluginChain(cfg.PluginChain)) > 0 {
			filtersList = append(filtersList, filters.NewPluginFilter(r.pluginRegistry, plugin.ParsePluginChain(cfg.PluginChain)))
		}
		httpChain = filter.NewChain(filtersList, terminal)
	}

	if httpChain != nil {
		httpServer := httpprotocol.NewServerWithChain(r.rapidConfig, httpChain)
		if httpServer.Enabled(r.rapidConfig) {
			httpServer.Init()
			r.servers = append(r.servers, httpServer)
		}
	}

	mqttServer := mqttprotocol.NewServer(r.rapidConfig)
	if mqttServer.Enabled(r.rapidConfig) {
		mqttServer.Init()
		r.servers = append(r.servers, mqttServer)
	}

	grpcServer := grpcprotocol.NewServer(r.rapidConfig)
	if grpcServer.Enabled(r.rapidConfig) {
		grpcServer.Init()
		r.servers = append(r.servers, grpcServer)
	}
}

// Start starts all enabled protocol servers and watches SIGHUP for config hot reload.
func (r *RapidContainer) Start() {
	for _, srv := range r.servers {
		s := srv
		go s.Start()
	}
	go r.watchReloadSignal()
	log.Info.Println("RapidContainer started.")
}

// Reload hot-reloads config: reloads and atomically replaces router (protocol servers not restarted).
func (r *RapidContainer) Reload(cfg config.RapidConfig) {
	r.rapidConfig = cfg
	if r.strategyRouter != nil {
		_ = router.RegisterPluginsFromStrategyFile(r.pluginRegistry, cfg.RouteStrategyFile, cfg)
		if err := r.strategyRouter.Reload(); err != nil {
			log.Warn.Printf("RapidContainer strategy reload: %v", err)
		} else {
			log.Info.Println("RapidContainer config reloaded (strategy updated).")
		}
		return
	}
	if r.reloadableRouter != nil {
		var newRouter router.Router
		if len(cfg.HttpBackendURLs) > 0 {
			newRouter = router.NewDefaultRouterFromList(cfg.HttpBackendURLs)
		} else {
			newRouter = router.NewDefaultRouter(cfg.HttpBackendURL)
		}
		r.reloadableRouter.SetRouter(newRouter)
		log.Info.Println("RapidContainer config reloaded (router updated).")
	}
}

func (r *RapidContainer) watchReloadSignal() {
	ch := make(chan os.Signal, 1)
	signal.Notify(ch, syscall.SIGHUP)
	for range ch {
		cfg := config.LoadFromPath("")
		r.Reload(cfg)
	}
}

// Shutdown shuts down all protocol servers.
func (r *RapidContainer) Shutdown() {
	for _, srv := range r.servers {
		srv.Shutdown()
	}
}
