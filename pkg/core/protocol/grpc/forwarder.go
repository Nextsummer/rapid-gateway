package grpc

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/Nextsummer/rapid-gateway/pkg/core/model"
	"github.com/Nextsummer/rapid-gateway/pkg/core/router"
	"github.com/Nextsummer/rapid-gateway/pkg/log"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/encoding"
	"google.golang.org/grpc/metadata"
)

// Forwarder implements router.Forwarder; forwards RapidRequest over gRPC。
// 约定：
// - backend.Addr: gRPC 目标地址，如 "localhost:9091"
// - gRPC 方法名：
//   - 优先使用 backend.Meta["method"]
//   - 否则从 req.Path 构造："service/method"，例如 "/helloworld.Greeter/SayHello"
type Forwarder struct{}

// NewForwarder creates a gRPC forwarder.
func NewForwarder() *Forwarder {
	// 注册一次自定义编解码器（幂等）
	encoding.RegisterCodec(&rawCodec{})
	return &Forwarder{}
}

// rawCodec 是一个将消息视为 []byte 的 codec，用于直接透传二进制数据。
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

// Forward forwards to gRPC backend using a generic unary call.
func (f *Forwarder) Forward(ctx context.Context, req *model.RapidRequest, backend *router.BackendInstance) (*model.RapidResponse, error) {
	if backend.Protocol != "grpc" {
		return nil, fmt.Errorf("grpc forwarder: unsupported backend protocol %s", backend.Protocol)
	}
	if backend.Addr == "" {
		return nil, fmt.Errorf("grpc forwarder: empty backend addr")
	}

	method := ""
	if backend.Meta != nil {
		method = strings.TrimSpace(backend.Meta["method"])
	}
	if method == "" {
		// 从 Path 推导，如 "/helloworld.Greeter/SayHello"
		method = strings.TrimSpace(req.Path)
	}
	if method == "" || !strings.HasPrefix(method, "/") || !strings.Contains(method[1:], "/") {
		return nil, fmt.Errorf("grpc forwarder: invalid or empty method, got %q; expected \"/service/method\"", method)
	}

	// 透传头为 gRPC metadata（简单 k: v 映射）
	if len(req.Header) > 0 {
		md := metadata.New(nil)
		for k, v := range req.Header {
			lk := strings.ToLower(k)
			// 跳过一些典型 HTTP 头（可按需扩展）
			switch lk {
			case "content-type", "content-length":
			default:
				md.Append(lk, v)
			}
		}
		if len(md) > 0 {
			ctx = metadata.NewOutgoingContext(ctx, md)
		}
	}

	// 简单的超时控制，避免调用一直挂住；也可通过配置扩展
	callCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()

	conn, err := grpc.DialContext(
		callCtx,
		backend.Addr,
		grpc.WithTransportCredentials(insecure.NewCredentials()),
		grpc.WithDefaultCallOptions(grpc.ForceCodec(&rawCodec{})),
	)
	if err != nil {
		return nil, fmt.Errorf("grpc forwarder: dial %s: %w", backend.Addr, err)
	}
	defer func() {
		if cerr := conn.Close(); cerr != nil {
			log.Logger().WithField("addr", backend.Addr).Debugf("grpc forwarder: close conn: %v", cerr)
		}
	}()

	var out []byte
	if err := conn.Invoke(callCtx, method, req.Body, &out); err != nil {
		return nil, fmt.Errorf("grpc forwarder: invoke %s on %s: %w", method, backend.Addr, err)
	}

	return &model.RapidResponse{
		StatusCode: 200,
		Header:     map[string]string{"Content-Type": "application/grpc+bytes"},
		Body:       out,
	}, nil
}
