// gRPC backend server for testing.
// - 暴露标准 health check
// - 额外提供一个原始字节回显方法：/test.Echo/Unary
//   请求：[]byte，响应：[]byte（前缀 "echo:" + 请求内容）
// 运行示例：go run ./example/server/grpc -port 9091
package main

import (
	"flag"
	"fmt"
	"net"

	"google.golang.org/grpc"
	"google.golang.org/grpc/encoding"
	"google.golang.org/grpc/health"
	healthgrpc "google.golang.org/grpc/health/grpc_health_v1"
)

// rawCodec 将消息视为 []byte，用于简单的字节回显测试。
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

// echoUnaryHandler 处理 /test.Echo/Unary，按字节回显。
func echoUnaryHandler(srv interface{}, stream grpc.ServerStream) error {
	var in []byte
	if err := stream.RecvMsg(&in); err != nil {
		return err
	}
	out := []byte("echo:" + string(in))
	return stream.SendMsg(out)
}

func main() {
	port := flag.Int("port", 9091, "listen port for gRPC backend")
	flag.Parse()

	// 注册原始字节编解码器（与网关内部使用的一致名称）
	encoding.RegisterCodec(&rawCodec{})

	// 使用 UnknownServiceHandler 处理 /test.Echo/Unary 等自定义方法（这里所有未知 unary 都按回显处理）
	srv := grpc.NewServer(grpc.UnknownServiceHandler(echoUnaryHandler))

	healthServer := health.NewServer()
	healthgrpc.RegisterHealthServer(srv, healthServer)
	healthServer.SetServingStatus("", healthgrpc.HealthCheckResponse_SERVING)

	addr := fmt.Sprintf(":%d", *port)
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		panic(err)
	}
	fmt.Printf("backend gRPC server listening on %s (use as gateway grpcBackendUrl)\n", addr)
	if err := srv.Serve(ln); err != nil {
		panic(err)
	}
}
