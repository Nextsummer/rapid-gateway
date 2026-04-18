# Rapid Gateway

A multi-protocol gateway in Go that supports HTTP/HTTPS, MQTT, and gRPC forwarding with an extensible architecture.

## Features

- **Multi-protocol**: HTTP/HTTPS (fasthttp), built-in MQTT Broker with configurable forward, gRPC (health check + forward placeholder)
- **Route strategy (multi-to-multi)**: Optional JSON config (`routeStrategyFile`) to forward from any protocol (http/mqtt/grpc) to multiple targets (http, mqtt, grpc) in one request
- **Plugins**: Configurable plugin chain (e.g. `encrypt`, `js:path/to/script.js`) to process request body before forwarding
- **Config**: Properties file + environment variables (file overrides env); config path and log dir/file via flags
- **Hot reload**: SIGHUP triggers config reload and atomic router/strategy replacement
- **Trace**: W3C Trace Context (TraceID/SpanID), propagation in HTTP/gRPC/MQTT; OpenTelemetry-ready
- **Load balancing**: Round-robin backend selection when multiple backends are defined in `conf/routes.json` for a target protocol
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

统一使用 **Filter 链**（Gateway 与 RapidContainer 一致）：

```go
package main

import (
    "github.com/Nextsummer/rapid-gateway/pkg/config"
    "github.com/Nextsummer/rapid-gateway/pkg/core/filter/filters"
    "github.com/Nextsummer/rapid-gateway/pkg/gateway"
    "github.com/Nextsummer/rapid-gateway/pkg/log"
)

func main() {
    cfg := config.LoadFromPath("")  // or config.LoadFromPath("conf/app.properties")
    log.Init(&cfg)

    g := gateway.New(cfg)
    // Use 接受 Filter；不调用时使用默认链 Recovery → RequestID → Log
    g.Use(
        filters.NewRecoveryFilter(),
        filters.NewRequestIDFilter(),
        filters.NewLogFilter(),
    )
    g.Run()
}
```

- **Config**: `config.LoadFromPath(path)` 从文件（path 为空则默认）和 env 加载，文件覆盖 env。
- **Gateway**: `gateway.New(cfg)` + `g.Use(filter.Filter...)` + `g.Run()`。链统一为 Filter，无单独 Middleware 概念。

## Configuration

- **主配置** `conf/rapid.properties`：**仅配置各协议监听**（端口、是否启用、TLS、日志等），**不配置转发信息**。转发由 `conf/routes.json` 配置。
- **Env**: 前缀 `RAPID_`（如 `RAPID_HTTPPORT=8080`）。同 key 时文件覆盖 env。
- 主配置常用项：`httpPort`, `httpEnabled`, `httpTlsEnable`, `httpTlsCertFile`, `httpTlsKeyFile`, `routeStrategyFile`（路由策略文件路径，默认 `conf/routes.json`）, `pluginChain`, `pluginEncryptKey`, `mqttEnabled`, `mqttPort`, `mqttForwardAsync`, `mqttForwardWorkers`, `grpcEnabled`, `grpcPort`, `logDir`, `logFile` 等。

## Route strategy (multi-to-multi)

When `routeStrategyFile` is set to a JSON file path, the gateway uses **strategy routing**: one request can be forwarded to **multiple targets** (HTTP, MQTT, gRPC). Example `conf/routes.json`:

```json
{
  "rules": [
    {
      "source": "http",
      "targets": [
        { "protocol": "http", "addrs": ["http://127.0.0.1:8080", "http://127.0.0.1:8081"] },
        { "protocol": "mqtt", "addrs": ["tcp://127.0.0.1:1883"], "topic": "gateway/http" }
      ],
      "pluginIds": ["js:conf/transform.js"]
    },
    {
      "source": "mqtt",
      "targets": [
        { "protocol": "http", "addrs": ["http://127.0.0.1:8080/webhook"] },
        { "protocol": "mqtt", "addrs": ["tcp://127.0.0.1:1883"] }
      ],
      "pluginIds": ["js:conf/mqtt_transform.js"]
    }
  ]
}
```

- `source`: entry protocol (`http`, `mqtt`, `grpc`).
- `targets`: list of destinations; each has `protocol`, `addrs` (URLs or broker address), and optionally `topic` (for MQTT).
- **`pluginIds`** (per-rule): 该条规则使用的插件 ID 列表，可细粒度配置不同规则使用不同 JS 脚本，如 `["js:conf/transform.js"]`、`["js:conf/mqtt_transform.js"]`；转发前按顺序执行这些插件。
- Reload strategy with SIGHUP (reloads the JSON file and re-registers plugins from rules).

## Plugins

- **全局**：通过 `pluginChain`（逗号分隔）在转发前执行，如 `pluginChain=encrypt,js:conf/transform.js`。
- **按路由**：在策略 JSON 的每条规则的 `pluginIds` 中配置，不同规则可使用不同脚本，如 HTTP 规则用 `js:conf/transform.js`，MQTT 规则用 `js:conf/mqtt_transform.js`。

插件类型（内置）：

- **encrypt**: AES-GCM 加解密 Body，需配置 `pluginEncryptKey`（base64 密钥），id 为 `encrypt`。
- **js:path**: 执行 JS 脚本（Goja）。脚本**只需**实现 `function transform(body)`，返回新 body 字符串。示例：`js:conf/transform.js`。脚本会预编译并池化执行以提升性能。

**自定义扩展与外部插件**：

- **扩展新类型**：在代码中获取 `plugin.Registry`，调用 `RegisterFactory(typeName, factory)` 注册工厂函数；`factory(id, config map[string]string) (Plugin, error)` 根据 config 创建并返回 `Plugin`。之后在 `pluginChain` 或 `routes.json` 的 `pluginIds` 中通过 `typeName:param` 引用（如 `mytype:arg`）。
- **外部插件配置**：主配置中设置 `pluginConfigFile=conf/plugins.json`，该 JSON 格式为 `{"plugins":[{"id":"...", "type":"...", "config":{...}}, ...]}`。可在此集中定义插件（含内置 type 与自定义 type），路由或全局链中通过 `id` 引用。加载顺序：先注册内置工厂 → 再加载 `pluginConfigFile` → 再处理 `pluginChain` 与策略中的 `pluginIds`。

## Routing rules（转发规则）

**转发信息仅在 `conf/routes.json` 中配置**，主配置文件中不配置后端地址等。

- **HTTP/HTTPS**：在 `rapid.properties` 中只配置 `httpPort`、`httpEnabled` 等监听项。转发目标在 `routes.json` 的 `source: "http"` 规则下的 `targets` 中配置（可多目标、多协议）。
- **MQTT**：只配置 `mqttPort`、`mqttEnabled` 等。内置 Broker 监听；转发目标在 `routes.json` 的 `source: "mqtt"` 规则中配置。可选 `mqttForwardAsync`、`mqttForwardWorkers` 控制异步转发。
- **gRPC**：只配置 `grpcPort`、`grpcEnabled`。监听健康检查；转发目标在 `routes.json` 的 `source: "grpc"` 规则中配置。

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

Assume gateway listens on `http://localhost:8080` and `conf/routes.json` defines HTTP targets (e.g. `http://127.0.0.1:9090`).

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
