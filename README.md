# Rapid Gateway

A multi-protocol gateway in Go that supports HTTP/HTTPS, MQTT, and gRPC forwarding with an extensible architecture.

## Features

- **Multi-protocol**: HTTP/HTTPS (fasthttp), built-in MQTT Broker with configurable forward, gRPC (health check + forward placeholder)
- **Config**: Properties file + environment variables (file overrides env); config path and log dir/file via flags
- **Hot reload**: SIGHUP triggers config reload and atomic router replacement
- **Trace**: W3C Trace Context (TraceID/SpanID), propagation in HTTP/gRPC/MQTT; OpenTelemetry-ready
- **Load balancing**: Round-robin backend selection when multiple `httpBackendUrls` are configured
- **Middleware**: Recovery, RequestID, Logger, Auth, RateLimit (Echo/Gin-style API)

## Requirements

- Go 1.24+

## Quick Start

```bash
# Build
go build -o rapid-gateway ./cmd/...

# Run with default config (conf/rapid.properties)
./rapid-gateway

# Run with custom config and log options
./rapid-gateway -c conf/app.properties --logDir ./logs --logFile gateway.log

# Help
./rapid-gateway -h
```

### Flags (pflag)

| Flag | Short | Default | Description |
|------|-------|---------|-------------|
| `--config` | `-c` | `""` | Config file path; empty uses `conf/rapid.properties` |
| `--logDir` | | `""` | Log directory; overrides config |
| `--logFile` | | `""` | Log file name; overrides config |

## Usage (Programmatic)

```go
package main

import (
    "github.com/Nextsummer/rapid-gateway/pkg/config"
    "github.com/Nextsummer/rapid-gateway/pkg/gateway"
    "github.com/Nextsummer/rapid-gateway/pkg/log"
    "github.com/Nextsummer/rapid-gateway/pkg/middleware"
)

func main() {
    cfg := config.LoadFromPath("")  // or config.LoadFromPath("conf/app.properties")
    log.Init(&cfg)

    g := gateway.New(cfg)
    g.Use(
        middleware.Recovery(),
        middleware.RequestID(),
        middleware.Logger(),
    )
    g.Run()
}
```

- **Config**: `config.LoadFromPath(path)` loads from file (path empty = default) and env; file overrides env. All effective config is logged after load.
- **Gateway**: `gateway.New(cfg)` + `g.Use(...)` + `g.Run()` (or `g.Start()` for non-blocking). Same style as Echo/Gin.

## Configuration

- **File**: `conf/rapid.properties` (key=value). Default path is overridden by `-c` / `--config`.
- **Env**: Prefix `RAPID_` (e.g. `RAPID_HTTPPORT=8080`). File wins over env for the same key.
- Main keys: `httpPort`, `httpEnabled`, `httpTlsEnable`, `httpTlsCertFile`, `httpTlsKeyFile`, `httpBackendUrl` or `httpBackendUrls` (comma-separated), `mqttEnabled`, `mqttPort`, `mqttUpstreamBroker`, `mqttForwardTopicPrefix`, `grpcEnabled`, `grpcPort`, `grpcBackendUrl`, `logDir`, `logFile`, etc.

## Routing rules

- **HTTP/HTTPS**
  - Configure one backend: `httpBackendURL=http://host:port`. Every request is forwarded to `backend + request path` (e.g. gateway `/api/foo` → `http://host:port/api/foo`). Method and headers are preserved.
  - Configure multiple backends: `httpBackendURLs=http://host1:port1,http://host2:port2`. Same path forwarding with **round-robin** selection among backends.
  - At least one of `httpBackendURL` or `httpBackendURLs` must be set for HTTP forwarding; `httpBackendURLs` takes precedence when both are present.
- **MQTT**
  - Gateway runs a built-in Broker on `mqttPort` (default 1883). Clients connect to the gateway.
  - Optional upstream: set `mqttUpstreamBroker=tcp://host:port`. Messages received by the gateway are republished to this broker.
  - `mqttForwardTopicPrefix`: when set, only topics **starting with this prefix** are forwarded to the upstream; when empty, all topics are forwarded.
- **gRPC**
  - Gateway listens on `grpcPort` (default 9090) and exposes the standard **health check** service. Set `grpcBackendUrl` for future proxy forwarding (currently placeholder).

## Architecture

```
┌─────────────────────────────────────────────────────────────────┐
│                        RapidContainer / Gateway                   │
│  (Lifecycle: Init → Start → Shutdown; config-driven protocol set) │
├─────────────────────────────────────────────────────────────────┤
│  Protocol Servers (pluggable)                                     │
│  ┌─────────────┐ ┌─────────────┐ ┌─────────────┐                 │
│  │ HTTP/HTTPS  │ │    MQTT     │ │    gRPC     │  ...            │
│  │   Server    │ │   Server    │ │   Server    │                 │
│  └──────┬──────┘ └──────┬──────┘ └──────┬──────┘                 │
├─────────┼───────────────┼───────────────┼────────────────────────┤
│         │     Router & Dispatcher                                  │
│         │     Route → BackendSelector (e.g. round-robin) → Forward│
├─────────┼───────────────┼───────────────┼────────────────────────┤
│         │     Trace (TraceID/SpanID, W3C); optional Filter Chain   │
├─────────┼───────────────┼───────────────┼────────────────────────┤
│         ▼               ▼               ▼                         │
│  Protocol Clients (HTTP fasthttp, MQTT paho, gRPC)                │
└─────────────────────────────────────────────────────────────────┘
```

- **Layers**: Protocol servers → Router & forward (with optional filter chain) → Protocol clients. Request is normalized to `RapidRequest` / `RapidResponse` (see `pkg/core/model`).
- **Extension**: Implement `ProtocolServer`, `Router`/`BackendSelector`, or `Filter`; register via config or code. Config hot reload supported; plugin hot load not in scope for v1.
- **Trace**: TraceID/SpanID at entry; W3C `traceparent` and compat headers; `pkg/core/trace` with NoopTracer and OtelTracer placeholder.

## Request examples

### HTTP/HTTPS

Assume gateway listens on `http://localhost:8080` and `httpBackendURL=http://127.0.0.1:9090`.

```bash
# GET: gateway forwards to backend GET http://127.0.0.1:9090/api/hello
curl -i http://localhost:8080/api/hello

# POST with body
curl -i -X POST http://localhost:8080/api/echo -d '{"msg":"hello"}'

# With headers (including trace; gateway adds traceparent if missing)
curl -i -H "X-Request-Id: my-id" http://localhost:8080/ping
```

### MQTT

Assume gateway MQTT port is 1883, clients connect to the gateway; optional upstream and `mqttForwardTopicPrefix` as configured.

```bash
# Publish (e.g. with mosquitto_pub)
mosquitto_pub -h localhost -p 1883 -t "sensor/temp" -m "22.5"

# Subscribe (e.g. with mosquitto_sub)
mosquitto_sub -h localhost -p 1883 -t "sensor/#" -v
```

If `mqttUpstreamBroker` is set, messages (optionally filtered by `mqttForwardTopicPrefix`) are republished to the upstream broker.

### gRPC

Gateway exposes the standard gRPC health check on `grpcPort` (default 9090).

```bash
# Health check (e.g. with grpcurl)
grpcurl -plaintext localhost:9090 grpc.health.v1.Health/Check
# or
grpcurl -plaintext localhost:9090 list
grpcurl -plaintext localhost:9090 describe grpc.health.v1.Health
```

Proxy forwarding to `grpcBackendUrl` is reserved for a future release.

## Project Layout

```
rapid-gateway/
├── cmd/main.go           # Entry: flags, config load, log init, gateway.New/Use/Run
├── conf/
│   └── rapid.properties # Default config
├── pkg/
│   ├── config/           # Load from file + env; LoadFromPath, GetLoader
│   ├── log/              # Logrus init and helpers
│   ├── gateway/          # Gateway engine (New, Use, Run, Handle, Reload)
│   ├── handler/          # Handler interface for protocol layers
│   ├── middleware/       # Recovery, RequestID, Logger, Auth, RateLimit
│   ├── core/
│   │   ├── model/        # RapidRequest, RapidResponse, TraceInfo
│   │   ├── lifecycle/    # LifeCycle
│   │   ├── protocol/     # ProtocolServer; http, mqtt, grpc
│   │   ├── router/       # Router, Forwarder, BackendSelector, ReloadableRouter
│   │   ├── filter/       # FilterChain, Filter; filters (log, request_id, auth, rate_limit)
│   │   ├── trace/        # TraceID/SpanID, W3C, NoopTracer, OtelTracer
│   │   ├── context/      # RapidContext builder (legacy)
│   │   └── rapid_container.go  # Container that starts protocol servers + SIGHUP reload
│   └── utils/            # Config file read, properties → struct
├── docs/
│   ├── DESIGN.md         # Detailed design (Chinese)
│   └── API.md            # API notes
├── go.mod
└── README.md             # This file
```

## Design Doc

See [docs/DESIGN.md](docs/DESIGN.md) for full component choices, interfaces, and implementation phases.

## License

See repository license.
