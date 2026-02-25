# Examples

Examples are split into **server** (backends used as gateway targets) and **client** (clients that send requests to the gateway). Each has **http**, **grpc**, and **mqtt** subpackages for testing the corresponding protocol.

```
example/
├── server/          # Backends (gateway forwards to these)
│   ├── http/        # HTTP backend
│   ├── grpc/        # gRPC backend (health)
│   └── mqtt/        # MQTT subscriber (e.g. on upstream broker)
├── client/          # Clients (send to gateway)
│   ├── http/        # HTTP client to gateway
│   ├── grpc/        # gRPC client (health check) to gateway
│   └── mqtt/        # MQTT pub/sub to gateway broker
└── README.md
```

## HTTP

1. Start HTTP backend: `go run ./example/server/http -port 9090`
2. Set gateway `httpBackendURL=http://127.0.0.1:9090`, start gateway (e.g. port 8080).
3. Run client: `go run ./example/client/http -gateway http://localhost:8080`

## MQTT

- **Client** (publish/subscribe to gateway broker, port 1883):
  - Subscribe: `go run ./example/client/mqtt -broker tcp://localhost:1883 -sub -topic "sensor/#"`
  - Publish: `go run ./example/client/mqtt -broker tcp://localhost:1883 -pub -topic "sensor/temp" -msg "22.5"`
- **Server** (subscriber on a broker, e.g. gateway upstream):  
  `go run ./example/server/mqtt -broker tcp://localhost:1883 -topic "#"`  
  Use to verify gateway MQTT forward when `mqttUpstreamBroker` is set.

## gRPC

- **Client** (call gateway health check):  
  `go run ./example/client/grpc -addr localhost:9090`
- **Server** (gRPC backend with health, for when gateway proxy is implemented):  
  `go run ./example/server/grpc -port 9091`  
  Set gateway `grpcBackendUrl=localhost:9091` when proxy is available.

## Commands summary

| Command | Description |
|--------|-------------|
| `go run ./example/server/http` | HTTP backend (`-port`, default 9090). |
| `go run ./example/server/grpc` | gRPC backend (`-port`, default 9091). |
| `go run ./example/server/mqtt` | MQTT subscriber (`-broker`, `-topic`). |
| `go run ./example/client/http` | HTTP client to gateway (`-gateway`). |
| `go run ./example/client/grpc` | gRPC health client to gateway (`-addr`). |
| `go run ./example/client/mqtt` | MQTT pub/sub to gateway (`-broker`, `-sub`/`-pub`, `-topic`, `-msg`). |

## Build

```bash
go build -o server-http.exe  ./example/server/http
go build -o server-grpc.exe  ./example/server/grpc
go build -o server-mqtt.exe  ./example/server/mqtt
go build -o client-http.exe  ./example/client/http
go build -o client-grpc.exe  ./example/client/grpc
go build -o client-mqtt.exe  ./example/client/mqtt
```
