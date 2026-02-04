package core

import (
	"os"
	"os/signal"
	"syscall"

	"github.com/Nextsummer/rapid-gateway/pkg/config"
	"github.com/Nextsummer/rapid-gateway/pkg/core/protocol"
	grpcprotocol "github.com/Nextsummer/rapid-gateway/pkg/core/protocol/grpc"
	httpprotocol "github.com/Nextsummer/rapid-gateway/pkg/core/protocol/http"
	mqttprotocol "github.com/Nextsummer/rapid-gateway/pkg/core/protocol/mqtt"
	"github.com/Nextsummer/rapid-gateway/pkg/core/router"
	"github.com/Nextsummer/rapid-gateway/pkg/log"
)

// RapidContainer is the gateway container: registers and starts ProtocolServers by config; supports config hot reload.
type RapidContainer struct {
	rapidConfig      config.RapidConfig
	reloadableRouter *router.ReloadableRouter
	selector         router.BackendSelector
	servers          []protocol.ProtocolServer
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

// Init initializes router and enabled protocol servers.
func (r *RapidContainer) Init() {
	r.reloadableRouter = router.NewReloadableRouter(r.initialRouter())
	r.selector = router.NewRoundRobinSelector()

	httpServer := httpprotocol.NewServer(r.rapidConfig, r.reloadableRouter, r.selector)
	if httpServer.Enabled(r.rapidConfig) {
		httpServer.Init()
		r.servers = append(r.servers, httpServer)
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
	var newRouter router.Router
	if len(cfg.HttpBackendURLs) > 0 {
		newRouter = router.NewDefaultRouterFromList(cfg.HttpBackendURLs)
	} else {
		newRouter = router.NewDefaultRouter(cfg.HttpBackendURL)
	}
	r.reloadableRouter.SetRouter(newRouter)
	log.Info.Println("RapidContainer config reloaded (router updated).")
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
