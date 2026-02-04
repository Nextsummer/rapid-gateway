package handler

import (
	"context"

	"github.com/Nextsummer/rapid-gateway/pkg/core/model"
)

// Handler is the request handler interface; implemented by the gateway engine, called by HTTP and other protocol layers.
type Handler interface {
	Handle(ctx context.Context, req *model.RapidRequest) (*model.RapidResponse, error)
}
