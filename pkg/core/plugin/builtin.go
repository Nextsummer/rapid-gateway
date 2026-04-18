package plugin

// RegisterBuiltinFactories 注册内置插件类型（encrypt、js），并支持自定义扩展后追加注册
func RegisterBuiltinFactories(r *Registry) {
	r.RegisterFactory("encrypt", func(id string, config map[string]string) (Plugin, error) {
		key := config["key"]
		mode := config["mode"]
		if mode == "" {
			mode = "encrypt"
		}
		if id == "" {
			id = "encrypt"
		}
		return NewEncryptPlugin(id, key, mode)
	})
	r.RegisterFactory("js", func(id string, config map[string]string) (Plugin, error) {
		path := config["path"]
		if path == "" && id != "" {
			_, path = ParsePluginID(id)
		}
		if path == "" {
			return nil, nil
		}
		if id == "" {
			id = "js:" + path
		}
		return NewJsPlugin(id, path)
	})
}
