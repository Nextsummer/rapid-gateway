// gRPC client: test health and echo methods.
// 用法示例：
//  1. 调用网关/后端 health：
//     go run ./example/client/grpc -mode health -addr localhost:9090
//  2. 调用测试 echo 方法（原始字节回显）：
//     go run ./example/client/grpc -mode echo -addr localhost:9091 -msg "hello"
package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/encoding"
	healthgrpc "google.golang.org/grpc/health/grpc_health_v1"
)

func main() {
	addr := flag.String("addr", "localhost:9090", "gRPC address (gateway or backend)")
	mode := flag.String("mode", "health", "test mode: health | echo")
	msg := flag.String("msg", "hello", "message for echo mode")
	method := flag.String("method", "/test.Echo/Unary", "gRPC method for echo mode")
	flag.Parse()

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	var opts []grpc.DialOption
	opts = append(opts, grpc.WithTransportCredentials(insecure.NewCredentials()))

	// echo 模式下使用原始字节编解码器
	if *mode == "echo" {
		encoding.RegisterCodec(&rawCodec{})
		opts = append(opts, grpc.WithDefaultCallOptions(grpc.ForceCodec(&rawCodec{})))
	}

	conn, err := grpc.DialContext(ctx, *addr, opts...)
	if err != nil {
		fmt.Fprintf(os.Stderr, "dial: %v\n", err)
		os.Exit(1)
	}
	defer conn.Close()

	switch *mode {
	case "health":
		client := healthgrpc.NewHealthClient(conn)
		resp, err := client.Check(ctx, &healthgrpc.HealthCheckRequest{Service: ""})
		if err != nil {
			fmt.Fprintf(os.Stderr, "health check: %v\n", err)
			os.Exit(1)
		}
		fmt.Printf("health status: %s\n", resp.Status.String())
		if resp.Status != healthgrpc.HealthCheckResponse_SERVING {
			os.Exit(1)
		}
	case "echo":
		var out []byte
		if err := conn.Invoke(ctx, *method, []byte(*msg), &out); err != nil {
			fmt.Fprintf(os.Stderr, "echo invoke: %v\n", err)
			os.Exit(1)
		}
		fmt.Printf("echo resp: %s\n", string(out))
	default:
		fmt.Fprintf(os.Stderr, "unknown mode: %s (expected health|echo)\n", *mode)
		os.Exit(1)
	}
}

// rawCodec 与 example/server/grpc 中一致，用于 echo 测试。
type rawCodec struct{}

func (c *rawCodec) Name() string { return "rapid-bytes" }

func (c *rawCodec) Marshal(v any) ([]byte, error) {
	if b, ok := v.([]byte); ok {
		return b, nil
	}
	return nil, fmt.Errorf("rawCodec: unsupported type %T, wanted []byte", v)
}

func (c *rawCodec) Unmarshal(data []byte, v any) error {
	if p, ok := v.(*[]byte); ok {
		*p = append((*p)[:0], data...)
		return nil
	}
	return fmt.Errorf("rawCodec: unsupported target %T, wanted *[]byte", v)
}
