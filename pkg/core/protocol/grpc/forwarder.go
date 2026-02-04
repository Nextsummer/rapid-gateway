package grpc

import (
	"context"
	"fmt"

	"github.com/Nextsummer/rapid-gateway/pkg/core/model"
	"github.com/Nextsummer/rapid-gateway/pkg/core/router"
)

// Forwarder implements router.Forwarder; forwards RapidRequest over gRPC (placeholder; add reflection/generic forward later).
type Forwarder struct{}

// NewForwarder creates a gRPC forwarder.
func NewForwarder() *Forwarder {
	return &Forwarder{}
}

// Forward forwards to gRPC backend; not implemented yet (add grpc reflection or generated stub).
func (f *Forwarder) Forward(ctx context.Context, req *model.RapidRequest, backend *router.BackendInstance) (*model.RapidResponse, error) {
	if backend.Protocol != "grpc" {
		return nil, fmt.Errorf("grpc forwarder: unsupported backend protocol %s", backend.Protocol)
	}
	_ = backend.Addr
	_ = req
	// TODO: use grpc.Dial(backend.Addr) + reflection or generic call to forward req.Body (method from req.Path).
	return nil, fmt.Errorf("grpc forward: not implemented yet")
}
