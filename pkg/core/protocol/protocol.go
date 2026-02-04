package protocol

import (
	"github.com/Nextsummer/rapid-gateway/pkg/config"
	"github.com/Nextsummer/rapid-gateway/pkg/core/lifecycle"
)

// ProtocolServer is the common interface for all protocol servers; RapidContainer starts/stops by config.
type ProtocolServer interface {
	lifecycle.LifeCycle
	Protocol() string // "http", "mqtt", "grpc"
	Enabled(cfg config.RapidConfig) bool
}
