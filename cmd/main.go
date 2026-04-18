package main

import (
	"github.com/Nextsummer/rapid-gateway/pkg/config"
	"github.com/Nextsummer/rapid-gateway/pkg/core/filter/filters"
	"github.com/Nextsummer/rapid-gateway/pkg/gateway"
	"github.com/Nextsummer/rapid-gateway/pkg/log"
	"github.com/spf13/pflag"
)

func main() {
	var configPath, logDir, logFile string
	pflag.StringVarP(&configPath, "config", "c", "", "config file path; empty uses default conf/rapid.properties")
	pflag.StringVar(&logDir, "logDir", "", "log directory, overrides config logDir")
	pflag.StringVar(&logFile, "logFile", "", "log file name, overrides config logFile")
	pflag.Parse()

	cfg := config.LoadFromPath(configPath)
	if logDir != "" {
		cfg.SetLogDir(logDir)
	}
	if logFile != "" {
		cfg.SetLogFile(logFile)
	}
	log.Init(&cfg)

	g := gateway.New(cfg)
	g.Use(
		filters.NewRecoveryFilter(),
		filters.NewRequestIDFilter(),
		filters.NewLogFilter(),
	)
	g.Run()
}
