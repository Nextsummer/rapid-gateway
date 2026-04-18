package plugin

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// PluginDef 外部插件定义，用于从 JSON 加载
type PluginDef struct {
	ID     string            `json:"id"`
	Type   string            `json:"type"`
	Config map[string]string `json:"config"`
}

// LoadFromFile 从 JSON 文件加载外部插件并注册；格式为 {"plugins": [{"id":"...", "type":"...", "config":{...}}, ...]}
// 未提供 type 时按 id 解析 type:param（如 js:conf/a.js）；config 可覆盖 param（如 path）
func LoadFromFile(registry *Registry, path string) error {
	path = filepath.Clean(path)
	if path == "" {
		return nil
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return fmt.Errorf("plugin config load %s: %w", path, err)
	}
	var wrapper struct {
		Plugins []PluginDef `json:"plugins"`
	}
	if err := json.Unmarshal(data, &wrapper); err != nil {
		return fmt.Errorf("plugin config parse %s: %w", path, err)
	}
	for _, def := range wrapper.Plugins {
		def.ID = strings.TrimSpace(def.ID)
		def.Type = strings.TrimSpace(def.Type)
		if def.ID == "" {
			continue
		}
		if def.Config == nil {
			def.Config = make(map[string]string)
		}
		typeName := def.Type
		if typeName == "" {
			typeName, def.Config["path"] = ParsePluginID(def.ID)
			if def.Config["path"] != "" && typeName != "" {
				// id 为 "js:conf/a.js" 形式时 param 已放入 config["path"]
			}
		}
		p, err := registry.CreateFromDef(def.ID, typeName, def.Config)
		if err != nil {
			return fmt.Errorf("plugin %s (type %s): %w", def.ID, typeName, err)
		}
		if p != nil {
			registry.Register(p)
		}
	}
	return nil
}
