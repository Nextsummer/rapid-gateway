package plugin

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/Nextsummer/rapid-gateway/pkg/core/model"
	"github.com/dop251/goja"
)

// JsPlugin 使用 Goja 执行 JS 脚本；脚本只需提供 function transform(body)，返回字符串作为新 Body
type JsPlugin struct {
	id     string
	script string
	pool   *sync.Pool
}

type vmWithFn struct {
	vm *goja.Runtime
	fn goja.Callable
}

// NewJsPlugin 创建 JS 插件；scriptPath 为脚本文件路径，id 通常为 "js:"+scriptPath
func NewJsPlugin(id, scriptPath string) (*JsPlugin, error) {
	path := filepath.Clean(scriptPath)
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("js plugin read %s: %w", path, err)
	}
	script := string(data)
	p := &JsPlugin{id: id, script: script}
	p.pool = &sync.Pool{
		New: func() interface{} {
			vm := goja.New()
			if _, err := vm.RunString(script); err != nil {
				return &vmWithFn{vm: vm, fn: nil}
			}
			v := vm.Get("transform")
			if v == nil {
				return &vmWithFn{vm: vm, fn: nil}
			}
			fn, ok := goja.AssertFunction(v)
			if !ok {
				return &vmWithFn{vm: vm, fn: nil}
			}
			return &vmWithFn{vm: vm, fn: fn}
		},
	}
	return p, nil
}

// ID 实现 Plugin
func (p *JsPlugin) ID() string {
	return p.id
}

// Process 仅执行 transform(body)，将返回值作为新 Body；无 transform 则原样返回
func (p *JsPlugin) Process(ctx context.Context, req *model.RapidRequest) (*model.RapidRequest, error) {
	v := p.pool.Get().(*vmWithFn)
	defer p.pool.Put(v)
	if v.fn == nil {
		return req, nil
	}
	bodyStr := string(req.Body)
	in := v.vm.ToValue(bodyStr)
	result, err := v.fn(goja.Undefined(), in)
	if err != nil {
		return nil, fmt.Errorf("js plugin transform: %w", err)
	}
	newBody := result.String()
	clone := *req
	clone.Body = []byte(newBody)
	return &clone, nil
}

// ParsePluginChain 解析配置字符串 "encrypt,js:conf/transform.js" 为 ID 列表
func ParsePluginChain(chain string) []string {
	var ids []string
	for _, s := range strings.Split(chain, ",") {
		s = strings.TrimSpace(s)
		if s != "" {
			ids = append(ids, s)
		}
	}
	return ids
}
