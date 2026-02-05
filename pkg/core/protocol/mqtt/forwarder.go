package mqtt

import (
	"context"
	"fmt"
	"sync"

	"github.com/Nextsummer/rapid-gateway/pkg/core/model"
	"github.com/Nextsummer/rapid-gateway/pkg/core/router"
	"github.com/Nextsummer/rapid-gateway/pkg/log"
	pahomqtt "github.com/eclipse/paho.mqtt.golang"
)

// Forwarder 实现 router.Forwarder，将 RapidRequest 转发到 MQTT Broker（发布到 topic）
type Forwarder struct {
	mu      sync.Mutex
	clients map[string]pahomqtt.Client
}

// NewForwarder 创建 MQTT 转发器
func NewForwarder() *Forwarder {
	return &Forwarder{clients: make(map[string]pahomqtt.Client)}
}

// Forward 将 req 发布到 backend.Addr 指定的 Broker，topic 为 req.Path 或 backend.Meta["topic"]
func (f *Forwarder) Forward(ctx context.Context, req *model.RapidRequest, backend *router.BackendInstance) (*model.RapidResponse, error) {
	if backend.Protocol != "mqtt" {
		return nil, fmt.Errorf("mqtt forwarder: unsupported backend protocol %s", backend.Protocol)
	}
	topic := req.Path
	if topic == "" && backend.Meta != nil {
		if t, ok := backend.Meta["topic"]; ok {
			topic = t
		}
	}
	if topic == "" {
		topic = "rapid/gateway"
	}
	client := f.getOrCreateClient(backend.Addr)
	if client == nil {
		return nil, fmt.Errorf("mqtt forwarder: failed to connect to %s", backend.Addr)
	}
	token := client.Publish(topic, 0, false, req.Body)
	token.Wait()
	if token.Error() != nil {
		return nil, fmt.Errorf("mqtt publish: %w", token.Error())
	}
	return &model.RapidResponse{StatusCode: 202, Body: []byte("ok")}, nil
}

func (f *Forwarder) getOrCreateClient(broker string) pahomqtt.Client {
	f.mu.Lock()
	defer f.mu.Unlock()
	if c, ok := f.clients[broker]; ok && c.IsConnected() {
		return c
	}
	opts := pahomqtt.NewClientOptions().AddBroker(broker).SetClientID("rapid-gateway-mqtt-fwd")
	c := pahomqtt.NewClient(opts)
	if token := c.Connect(); token.Wait() && token.Error() != nil {
		log.Logger().WithField("broker", broker).Warnf("mqtt forwarder connect: %v", token.Error())
		return nil
	}
	f.clients[broker] = c
	return c
}
