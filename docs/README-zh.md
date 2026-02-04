# Rapid Gateway

基于 Go 的多协议网关，支持 HTTP/HTTPS、MQTT、gRPC 转发，具备可扩展架构。

## 功能特性

- **多协议**：HTTP/HTTPS（fasthttp）、内置 MQTT Broker 与可配置转发、gRPC（健康检查 + 转发占位）
- **配置**：Properties 文件 + 环境变量（文件优先覆盖）；支持通过启动参数指定配置路径与日志目录/文件
- **热加载**：SIGHUP 触发配置重载与路由原子替换
- **追踪**：W3C Trace Context（TraceID/SpanID），在 HTTP/gRPC/MQTT 中透传；预留 OpenTelemetry
- **负载均衡**：配置多个 `httpBackendUrls` 时按轮询选择后端
- **中间件**：Recovery、RequestID、Logger、Auth、RateLimit

## 环境要求

- Go 1.24+

## 快速开始

```bash
# 编译
go build -o rapid-gateway ./cmd/...

# 使用默认配置运行（conf/rapid.properties）
./rapid-gateway

# 指定配置文件与日志选项
./rapid-gateway -c conf/app.properties --logDir ./logs --logFile gateway.log

# 查看帮助
./rapid-gateway -h
```

### 启动参数（pflag）

| 参数 | 简写 | 默认值 | 说明 |
|------|------|--------|------|
| `--config` | `-c` | `""` | 配置文件路径；为空时使用 `conf/rapid.properties` |
| `--logDir` | | `""` | 日志目录；覆盖配置文件中的设置 |
| `--logFile` | | `""` | 日志文件名；覆盖配置文件中的设置 |

## 代码用法

```go
package main

import (
    "github.com/Nextsummer/rapid-gateway/pkg/config"
    "github.com/Nextsummer/rapid-gateway/pkg/gateway"
    "github.com/Nextsummer/rapid-gateway/pkg/log"
    "github.com/Nextsummer/rapid-gateway/pkg/middleware"
)

func main() {
    cfg := config.LoadFromPath("")  // 或 config.LoadFromPath("conf/app.properties")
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

- **配置**：`config.LoadFromPath(path)` 从文件（path 为空则用默认路径）与环境变量加载；文件优先覆盖环境变量。加载后会打印当前生效配置。
- **网关**：`gateway.New(cfg)` + `g.Use(...)` + `g.Run()`（或 `g.Start()` 非阻塞启动）。

## 配置说明

- **文件**：`conf/rapid.properties`（key=value）。默认路径可通过 `-c` / `--config` 覆盖。
- **环境变量**：前缀 `RAPID_`（如 `RAPID_HTTPPORT=8080`）。同一项以文件为准。
- 常用键：`httpPort`、`httpEnabled`、`httpTlsEnable`、`httpTlsCertFile`、`httpTlsKeyFile`、`httpBackendUrl` 或 `httpBackendUrls`（逗号分隔）、`mqttEnabled`、`mqttPort`、`mqttUpstreamBroker`、`mqttForwardTopicPrefix`、`grpcEnabled`、`grpcPort`、`grpcBackendUrl`、`logDir`、`logFile` 等。

## 路由配置规则

- **HTTP/HTTPS**
  - 单后端：配置 `httpBackendURL=http://host:port`。所有请求按「后端 + 请求路径」转发（例如网关收到 `/api/foo` → 转发到 `http://host:port/api/foo`），方法和请求头保持不变。
  - 多后端：配置 `httpBackendURLs=http://host1:port1,http://host2:port2`。同样按路径转发，后端由**轮询**选择。
  - 至少配置 `httpBackendURL` 或 `httpBackendURLs` 之一；同时存在时以 `httpBackendURLs` 为准。
- **MQTT**
  - 网关在 `mqttPort`（默认 1883）上运行内置 Broker，客户端连接网关即可。
  - 可选上游：配置 `mqttUpstreamBroker=tcp://host:port`，网关收到的消息会转发到该 Broker。
  - `mqttForwardTopicPrefix`：配置后仅**以此前缀开头**的 topic 会转发到上游；为空则转发全部 topic。
- **gRPC**
  - 网关在 `grpcPort`（默认 9090）监听，提供标准 **健康检查** 服务。`grpcBackendUrl` 为后续代理转发预留（当前为占位）。

## 架构概览

```
┌─────────────────────────────────────────────────────────────────┐
│                        RapidContainer / Gateway                   │
│  (生命周期: Init → Start → Shutdown；按配置启用协议服务)            │
├─────────────────────────────────────────────────────────────────┤
│  协议服务层（可插拔）                                               │
│  ┌─────────────┐ ┌─────────────┐ ┌─────────────┐                 │
│  │ HTTP/HTTPS  │ │    MQTT     │ │    gRPC     │  ...            │
│  │   Server    │ │   Server    │ │   Server    │                 │
│  └──────┬──────┘ └──────┬──────┘ └──────┬──────┘                 │
├─────────┼───────────────┼───────────────┼────────────────────────┤
│         │     路由与转发                                                │
│         │     Route → BackendSelector（如轮询）→ Forward               │
├─────────┼───────────────┼───────────────┼────────────────────────┤
│         │     追踪（TraceID/SpanID, W3C）；可选过滤器链                   │
├─────────┼───────────────┼───────────────┼────────────────────────┤
│         ▼               ▼               ▼                         │
│  协议客户端（HTTP fasthttp、MQTT paho、gRPC）                         │
└─────────────────────────────────────────────────────────────────┘
```

- **分层**：协议服务 → 路由与转发（可选过滤器链）→ 协议客户端。请求统一为 `RapidRequest` / `RapidResponse`（见 `pkg/core/model`）。
- **扩展**：实现 `ProtocolServer`、`Router`/`BackendSelector` 或 `Filter`，通过配置或代码注册。支持配置热加载；v1 不做插件热加载。
- **追踪**：入口生成 TraceID/SpanID；W3C `traceparent` 及兼容头；`pkg/core/trace` 提供 NoopTracer 与 OtelTracer 占位。

## 请求方式样例

### HTTP/HTTPS

假设网关监听 `http://localhost:8080`，且配置 `httpBackendURL=http://127.0.0.1:9090`。

```bash
# GET：网关将请求转发到后端 GET http://127.0.0.1:9090/api/hello
curl -i http://localhost:8080/api/hello

# POST 带 body
curl -i -X POST http://localhost:8080/api/echo -d '{"msg":"hello"}'

# 带请求头（含追踪；若无 traceparent 网关会自动生成）
curl -i -H "X-Request-Id: my-id" http://localhost:8080/ping
```

### MQTT

假设网关 MQTT 端口为 1883，客户端连接网关；可选配置上游与 `mqttForwardTopicPrefix`。

```bash
# 发布（例如使用 mosquitto_pub）
mosquitto_pub -h localhost -p 1883 -t "sensor/temp" -m "22.5"

# 订阅（例如使用 mosquitto_sub）
mosquitto_sub -h localhost -p 1883 -t "sensor/#" -v
```

若配置了 `mqttUpstreamBroker`，网关收到的消息（可按 `mqttForwardTopicPrefix` 过滤）会转发到上游 Broker。

### gRPC

网关在 `grpcPort`（默认 9090）暴露标准 gRPC 健康检查服务。

```bash
# 健康检查（例如使用 grpcurl）
grpcurl -plaintext localhost:9090 grpc.health.v1.Health/Check
# 或
grpcurl -plaintext localhost:9090 list
grpcurl -plaintext localhost:9090 describe grpc.health.v1.Health
```

通过 `grpcBackendUrl` 的代理转发为后续版本预留，当前未实现。

## 项目结构

```
rapid-gateway/
├── cmd/main.go           # 入口：参数解析、配置加载、日志初始化、gateway.New/Use/Run
├── conf/
│   └── rapid.properties # 默认配置
├── pkg/
│   ├── config/           # 从文件与环境变量加载；LoadFromPath、GetLoader
│   ├── log/              # Logrus 初始化与辅助
│   ├── gateway/          # 网关引擎（New、Use、Run、Handle、Reload）
│   ├── handler/          # 协议层使用的 Handler 接口
│   ├── middleware/       # Recovery、RequestID、Logger、Auth、RateLimit
│   ├── core/
│   │   ├── model/        # RapidRequest、RapidResponse、TraceInfo
│   │   ├── lifecycle/    # LifeCycle
│   │   ├── protocol/     # ProtocolServer；http、mqtt、grpc
│   │   ├── router/       # Router、Forwarder、BackendSelector、ReloadableRouter
│   │   ├── filter/       # FilterChain、Filter；filters（log、request_id、auth、rate_limit）
│   │   ├── trace/        # TraceID/SpanID、W3C、NoopTracer、OtelTracer
│   │   ├── context/      # RapidContext 构建（遗留）
│   │   └── rapid_container.go  # 容器：启动协议服务 + SIGHUP 热加载
│   └── utils/            # 配置文件读取、properties 转结构体
├── docs/
│   ├── DESIGN.md         # 详细设计文档
│   ├── API.md            # API 说明
│   └── README-zh.md      # 本文档（中文）
├── go.mod
└── README.md             # 英文说明
```

## 设计文档

完整组件选型、接口与实现阶段见 [docs/DESIGN.md](DESIGN.md)。

## 许可证

见仓库许可证说明。
