package mqtt

import (
	"fmt"
	"strings"
	"sync"

	"github.com/Nextsummer/rapid-gateway/pkg/config"
	"github.com/Nextsummer/rapid-gateway/pkg/core/protocol"
	"github.com/Nextsummer/rapid-gateway/pkg/log"
	pahomqtt "github.com/eclipse/paho.mqtt.golang"
	"github.com/snple/mqtt"
	"github.com/snple/mqtt/listener"
	"github.com/snple/mqtt/packets"
)

var _ protocol.ProtocolServer = (*Server)(nil)

// Server is the built-in MQTT Broker + config-driven forward to upstream.
type Server struct {
	cfg           config.RapidConfig
	broker        *mqtt.Server
	upstream      pahomqtt.Client
	forwardHook   *forwardHook
	upstreamMutex sync.Mutex
}

// NewServer creates the MQTT protocol server.
func NewServer(cfg config.RapidConfig) *Server {
	s := &Server{cfg: cfg}
	return s
}

// Init implements LifeCycle: create Broker, listen, connect upstream, register forward Hook.
func (s *Server) Init() {
	s.broker = mqtt.New()
	port := s.cfg.MqttPort
	if port <= 0 || port > 65535 {
		port = 1883
	}
	addr := fmt.Sprintf(":%d", port)
	tcp := listener.NewTCP("mqtt", addr, &mqtt.AuthAllow{})
	if err := s.broker.AddListener(tcp); err != nil {
		log.Error.Fatalf("mqtt add listener %s: %v", addr, err)
	}

	if s.cfg.MqttUpstreamBroker != "" {
		opts := pahomqtt.NewClientOptions().AddBroker(s.cfg.MqttUpstreamBroker).SetClientID("rapid-gateway-mqtt")
		s.upstream = pahomqtt.NewClient(opts)
		if token := s.upstream.Connect(); token.Wait() && token.Error() != nil {
			log.Warn.Printf("mqtt upstream connect %s: %v (will retry on publish)", s.cfg.MqttUpstreamBroker, token.Error())
		} else {
			log.Info.Printf("mqtt upstream connected: %s", s.cfg.MqttUpstreamBroker)
		}
		s.forwardHook = &forwardHook{
			upstream:    s.upstream,
			topicPrefix: strings.TrimSpace(s.cfg.MqttForwardTopicPrefix),
			cfg:         s.cfg,
		}
		s.broker.SetHook(s.forwardHook)
	}
}

// Protocol implements ProtocolServer.
func (s *Server) Protocol() string { return "mqtt" }

// Enabled implements ProtocolServer.
func (s *Server) Enabled(cfg config.RapidConfig) bool { return cfg.MqttEnabledOrDefault() }

// Start starts the Broker (blocking).
func (s *Server) Start() {
	port := s.cfg.MqttPort
	if port <= 0 {
		port = 1883
	}
	log.Info.Printf("Rapid MQTT broker listening on :%d", port)
	if err := s.broker.Serve(); err != nil {
		log.Error.Fatalf("mqtt broker serve: %v", err)
	}
}

// Shutdown closes the Broker and upstream connection.
func (s *Server) Shutdown() {
	if s.broker != nil {
		_ = s.broker.Close()
	}
	if s.upstream != nil && s.upstream.IsConnected() {
		s.upstream.Disconnect(250)
	}
}

// forwardHook forwards messages to upstream Broker on Emit.
type forwardHook struct {
	upstream    pahomqtt.Client
	topicPrefix string
	cfg         config.RapidConfig
}

func (h *forwardHook) Connect(*mqtt.Server, *mqtt.Client) bool {
	return true
}
func (h *forwardHook) DisConnect(*mqtt.Server, *mqtt.Client, error)          {}
func (h *forwardHook) Recv(*mqtt.Server, *mqtt.Client, *packets.Packet) bool { return true }
func (h *forwardHook) Send(*mqtt.Server, *mqtt.Client, *packets.Packet) bool { return true }
func (h *forwardHook) Push(*mqtt.Server, *mqtt.Client, *packets.Packet) bool { return true }

func (h *forwardHook) Emit(server *mqtt.Server, client *mqtt.Client, pk *packets.Packet) bool {
	if pk.FixedHeader.Type != packets.Publish {
		return true
	}
	topic := pk.TopicName
	if h.topicPrefix != "" && !strings.HasPrefix(topic, h.topicPrefix) {
		return true
	}
	if h.upstream == nil || !h.upstream.IsConnected() {
		if h.upstream != nil {
			if token := h.upstream.Connect(); token.Wait() && token.Error() != nil {
				log.Logger().WithField("topic", topic).Warnf("mqtt forward reconnect: %v", token.Error())
				return true
			}
		} else {
			return true
		}
	}
	token := h.upstream.Publish(topic, pk.FixedHeader.Qos, pk.FixedHeader.Retain, pk.Payload)
	token.Wait()
	if token.Error() != nil {
		log.Logger().WithField("topic", topic).Warnf("mqtt forward publish: %v", token.Error())
	}
	return true
}
