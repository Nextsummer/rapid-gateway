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

	// 插件注册表：内置工厂 -> 加载外部插件配置 -> 全局 pluginChain -> 策略内 pluginIds
	r.pluginRegistry = plugin.NewRegistry()
	plugin.RegisterBuiltinFactories(r.pluginRegistry)
	if cfg.PluginConfigFile != "" {
		if err := plugin.LoadFromFile(r.pluginRegistry, cfg.PluginConfigFile); err != nil {
			log.Warn.Printf("plugin config load %s: %v", cfg.PluginConfigFile, err)
		}
	}
	if chain := strings.TrimSpace(cfg.PluginChain); chain != "" {
		for _, id := range plugin.ParsePluginChain(chain) {
			if r.pluginRegistry.Get(id) != nil {
				continue
			}
			typeName, param := plugin.ParsePluginID(id)
			var p plugin.Plugin
			switch typeName {
			case "encrypt":
				if cfg.PluginEncryptKey != "" {
					p, _ = r.pluginRegistry.CreateFromDef(id, "encrypt", map[string]string{"key": cfg.PluginEncryptKey, "mode": "encrypt"})
				}
			case "js":
				if param != "" {
					p, _ = r.pluginRegistry.CreateFromDef(id, "js", map[string]string{"path": param})
				}
			default:
				p, _ = r.pluginRegistry.CreateFromDef(id, typeName, map[string]string{"path": param})
			}
			if p != nil {
				r.pluginRegistry.Register(p)
			}
		}
	}

	var httpChain filter.FilterChain
	routeStrategyFile := strings.TrimSpace(cfg.RouteStrategyFile)
	if routeStrategyFile == "" {
		routeStrategyFile = "conf/routes.json"
	}
	useStrategy := routeStrategyFile != ""

	if useStrategy {
		if err := router.RegisterPluginsFromStrategyFile(r.pluginRegistry, routeStrategyFile, cfg); err != nil {
			log.Warn.Printf("register plugins from strategy: %v", err)
		}
		strat, err := router.NewReloadableStrategyRouter(routeStrategyFile)
		if err != nil {
			log.Warn.Printf("route strategy load %s: %v (using default router)", routeStrategyFile, err)
			useStrategy = false
		} else {
			r.strategyRouter = strat
			r.forwarderRegistry = router.NewForwarderRegistry()
			httpClient := httpprotocol.NewClient(cfg)
			r.forwarderRegistry.Register("http", httpprotocol.NewForwarder(httpClient))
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
	reloadStrategyFile := strings.TrimSpace(cfg.RouteStrategyFile)
	if reloadStrategyFile == "" {
		reloadStrategyFile = "conf/routes.json"
	}
	if r.strategyRouter != nil {
		_ = router.RegisterPluginsFromStrategyFile(r.pluginRegistry, reloadStrategyFile, cfg)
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
