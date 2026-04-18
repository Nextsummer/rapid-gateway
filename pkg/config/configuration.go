package config

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/Nextsummer/rapid-gateway/pkg/log"
	"github.com/Nextsummer/rapid-gateway/pkg/utils"
)

const (
	// DefaultConfigPath is the default config file path (relative to working directory).
	DefaultConfigPath = "conf/rapid.properties"
	// ConfigEnvPrefix is the env var prefix, e.g. RAPID_PORT=8080.
	ConfigEnvPrefix = "RAPID_"
)

type RapidConfig struct {
	Port                            int32    `json:"port"`
	HttpPort                        int32    `json:"httpPort"`        // HTTP listen port; 0 means use Port
	HttpEnabled                     *bool    `json:"httpEnabled"`     // enable HTTP; nil/unset means true
	HttpTLSEnable                   *bool    `json:"httpTlsEnable"`   // enable HTTPS; nil means false
	HttpTLSCertFile                 string   `json:"httpTlsCertFile"` // TLS cert file path
	HttpTLSKeyFile                  string   `json:"httpTlsKeyFile"`  // TLS key file path
	RapidId                         string   `json:"rapidId"`
	BufferSize                      int      `json:"bufferSize"`
	RequestTimeout                  int64    `json:"requestTimeout"`
	HttpConnectTimeout              int64    `json:"httpConnectTimeout"`
	HttpRequestTimeout              int64    `json:"httpRequestTimeout"`
	HttpMaxRequestRetry             int64    `json:"httpMaxRequestRetry"`
	HttpMaxConnections              int64    `json:"httpMaxConnections"`
	HttpConnectionsPerHost          int64    `json:"httpConnectionsPerHost"`
	HttpPooledConnectionIdleTimeout int64    `json:"httpPooledConnectionIdleTimeout"`
	HttpBackendURL                  string   `json:"httpBackendUrl"`  // single backend URL for forwarding
	HttpBackendURLs                 []string `json:"httpBackendUrls"` // multiple backends (comma-separated) for load balancing

	// MQTT
	MqttEnabled            *bool  `json:"mqttEnabled"`            // enable MQTT Broker; nil means false
	MqttPort               int32  `json:"mqttPort"`               // MQTT listen port, default 1883
	MqttUpstreamBroker     string `json:"mqttUpstreamBroker"`     // upstream broker, e.g. tcp://127.0.0.1:1883
	MqttForwardTopicPrefix string `json:"mqttForwardTopicPrefix"` // forward only topics with this prefix; empty means all
	MqttForwardAsync       *bool  `json:"mqttForwardAsync"`       // async forward to upstream; nil/false = sync
	MqttForwardWorkers     int    `json:"mqttForwardWorkers"`     // worker pool size for async forward; default 4

	// gRPC
	GrpcEnabled    *bool  `json:"grpcEnabled"`    // enable gRPC; nil means false
	GrpcPort       int32  `json:"grpcPort"`       // gRPC listen port, default 9090
	GrpcBackendURL string `json:"grpcBackendUrl"` // single backend, e.g. localhost:9091

	// Route strategy: JSON file path; when set, enables multi-protocol routing (source -> multiple targets)
	RouteStrategyFile string `json:"routeStrategyFile"` // e.g. conf/routes.json

	// Plugin chain: comma-separated plugin ids, e.g. "encrypt,js:conf/transform.js"
	PluginChain      string `json:"pluginChain"`
	PluginEncryptKey string `json:"pluginEncryptKey"` // base64 key for encrypt plugin (optional)
	// 外部插件配置：JSON 文件路径，格式 {"plugins":[{"id":"...","type":"...","config":{...}}]}
	PluginConfigFile string `json:"pluginConfigFile"` // e.g. conf/plugins.json

	// Tracing (OpenTelemetry reserved)
	TraceEnabled  *bool  `json:"traceEnabled"`  // enable tracing; nil means false
	TraceExporter string `json:"traceExporter"` // reserved: otlp / none

	// Log (logrus)
	LogDir  string `json:"logDir"`  // log directory, default ./logs
	LogFile string `json:"logFile"` // log file name, default rapid.log
}

func (r *RapidConfig) SetPort(port int32) {
	r.Port = port
}

// SetHttpBackendURL is used by properties loader (key: httpBackendURL).
func (r *RapidConfig) SetHttpBackendURL(url string) {
	r.HttpBackendURL = url
}

// SetHttpBackendURLs is used by properties loader (key: httpBackendURLs, comma-separated).
func (r *RapidConfig) SetHttpBackendURLs(s string) {
	if s == "" {
		return
	}
	parts := strings.Split(s, ",")
	for _, p := range parts {
		if t := strings.TrimSpace(p); t != "" {
			r.HttpBackendURLs = append(r.HttpBackendURLs, t)
		}
	}
}

// SetHttpPort is used by properties loader (key: httpPort).
func (r *RapidConfig) SetHttpPort(port int32) {
	r.HttpPort = port
}

// SetHttpEnabled is used by properties loader (key: httpEnabled).
func (r *RapidConfig) SetHttpEnabled(enabled bool) {
	v := enabled
	r.HttpEnabled = &v
}

// HttpEnabledOrDefault returns whether HTTP is enabled; default true when unset.
func (r *RapidConfig) HttpEnabledOrDefault() bool {
	if r.HttpEnabled == nil {
		return true
	}
	return *r.HttpEnabled
}

// SetHttpTLSEnable is used by properties loader (key: httpTlsEnable).
func (r *RapidConfig) SetHttpTLSEnable(enable bool) {
	v := enable
	r.HttpTLSEnable = &v
}

// SetHttpTLSCertFile is used by properties loader (key: httpTlsCertFile).
func (r *RapidConfig) SetHttpTLSCertFile(s string) { r.HttpTLSCertFile = s }

// SetHttpTLSKeyFile is used by properties loader (key: httpTlsKeyFile).
func (r *RapidConfig) SetHttpTLSKeyFile(s string) { r.HttpTLSKeyFile = s }

// HttpTLSEnabledOrDefault returns whether HTTPS is enabled; default false when unset.
func (r *RapidConfig) HttpTLSEnabledOrDefault() bool {
	if r.HttpTLSEnable == nil {
		return false
	}
	return *r.HttpTLSEnable
}

// SetMqttEnabled is used by properties loader.
func (r *RapidConfig) SetMqttEnabled(enabled bool) { v := enabled; r.MqttEnabled = &v }

// SetMqttPort is used by properties loader.
func (r *RapidConfig) SetMqttPort(port int32) { r.MqttPort = port }

// SetMqttUpstreamBroker is used by properties loader.
func (r *RapidConfig) SetMqttUpstreamBroker(s string) { r.MqttUpstreamBroker = s }

// SetMqttForwardTopicPrefix is used by properties loader.
func (r *RapidConfig) SetMqttForwardTopicPrefix(s string) { r.MqttForwardTopicPrefix = s }

// SetMqttForwardAsync is used by properties loader.
func (r *RapidConfig) SetMqttForwardAsync(v bool) { r.MqttForwardAsync = &v }

// SetMqttForwardWorkers is used by properties loader (key: mqttForwardWorkers).
func (r *RapidConfig) SetMqttForwardWorkers(n int32) {
	if n > 0 {
		r.MqttForwardWorkers = int(n)
	}
}

// MqttEnabledOrDefault returns whether MQTT is enabled; default false when unset.
func (r *RapidConfig) MqttEnabledOrDefault() bool {
	if r.MqttEnabled == nil {
		return false
	}
	return *r.MqttEnabled
}

// SetGrpcEnabled is used by properties loader.
func (r *RapidConfig) SetGrpcEnabled(enabled bool) { v := enabled; r.GrpcEnabled = &v }

// SetGrpcPort is used by properties loader.
func (r *RapidConfig) SetGrpcPort(port int32) { r.GrpcPort = port }

// SetGrpcBackendURL is used by properties loader.
func (r *RapidConfig) SetGrpcBackendURL(s string) { r.GrpcBackendURL = s }

// GrpcEnabledOrDefault returns whether gRPC is enabled; default false when unset.
func (r *RapidConfig) GrpcEnabledOrDefault() bool {
	if r.GrpcEnabled == nil {
		return false
	}
	return *r.GrpcEnabled
}

// SetRouteStrategyFile is used by properties loader (key: routeStrategyFile).
func (r *RapidConfig) SetRouteStrategyFile(s string) { r.RouteStrategyFile = s }

// SetPluginChain is used by properties loader (key: pluginChain).
func (r *RapidConfig) SetPluginChain(s string) { r.PluginChain = s }

// SetPluginEncryptKey is used by properties loader (key: pluginEncryptKey).
func (r *RapidConfig) SetPluginEncryptKey(s string) { r.PluginEncryptKey = s }

// SetPluginConfigFile is used by properties loader (key: pluginConfigFile).
func (r *RapidConfig) SetPluginConfigFile(s string) { r.PluginConfigFile = s }

// SetTraceEnabled is used by properties loader.
func (r *RapidConfig) SetTraceEnabled(enabled bool) { v := enabled; r.TraceEnabled = &v }

// SetTraceExporter is used by properties loader.
func (r *RapidConfig) SetTraceExporter(s string) { r.TraceExporter = s }

// SetLogDir is used by properties loader (key: logDir).
func (r *RapidConfig) SetLogDir(s string) { r.LogDir = s }

// SetLogFile is used by properties loader (key: logFile).
func (r *RapidConfig) SetLogFile(s string) { r.LogFile = s }

// LogDirOrDefault returns log directory; default ./logs when unset.
func (r *RapidConfig) LogDirOrDefault() string {
	if s := strings.TrimSpace(r.LogDir); s != "" {
		return s
	}
	return "./logs"
}

// LogFileOrDefault returns log file name; default rapid.log when unset.
func (r *RapidConfig) LogFileOrDefault() string {
	if s := strings.TrimSpace(r.LogFile); s != "" {
		return s
	}
	return "rapid.log"
}

// TraceEnabledOrDefault returns whether tracing is enabled; default false when unset.
func (r *RapidConfig) TraceEnabledOrDefault() bool {
	if r.TraceEnabled == nil {
		return false
	}
	return *r.TraceEnabled
}

var (
	loaderOnce sync.Once
	loader     *Loader
)

// Loader loads config from file and env; supports a config file path.
type Loader struct {
	configPath string // path used for loading and hot reload
	RapidConfig
}

// NewLoader creates a loader; empty configPath uses DefaultConfigPath.
func NewLoader(configPath string) *Loader {
	return &Loader{configPath: configPath}
}

// Load loads from env first (base), then from config file (file overrides env).
// Empty configPath uses default or last path. Prints all effective config after load.
func (l *Loader) Load(configPath string) RapidConfig {
	if configPath != "" {
		l.configPath = configPath
	}
	l.applyEnv()
	path := l.resolvePath()
	configMap, err := utils.LoadConfigurationFile(path)
	if err != nil {
		log.Warn.Printf("config: load file %s: %v (using env/defaults only)", path, err)
	} else {
		utils.Properties2Object(configMap, &l.RapidConfig, "")
	}
	l.printAllConfig()
	return l.RapidConfig
}

func (l *Loader) resolvePath() string {
	path := strings.TrimSpace(l.configPath)
	if path == "" {
		path = DefaultConfigPath
	}
	if filepath.IsAbs(path) {
		return path
	}
	dir, _ := os.Getwd()
	return filepath.Join(dir, path)
}

// printAllConfig logs all effective config as JSON after load (for debugging and audit).
func (l *Loader) printAllConfig() {
	type effective struct {
		Port                            int32    `json:"port"`
		HttpPort                        int32    `json:"httpPort"`
		HttpEnabled                     bool     `json:"httpEnabled"`
		HttpTLSEnable                   bool     `json:"httpTlsEnable"`
		HttpTLSCertFile                 string   `json:"httpTlsCertFile"`
		HttpTLSKeyFile                  string   `json:"httpTlsKeyFile"`
		RapidId                         string   `json:"rapidId"`
		BufferSize                      int      `json:"bufferSize"`
		RequestTimeout                  int64    `json:"requestTimeout"`
		HttpConnectTimeout              int64    `json:"httpConnectTimeout"`
		HttpRequestTimeout              int64    `json:"httpRequestTimeout"`
		HttpMaxRequestRetry             int64    `json:"httpMaxRequestRetry"`
		HttpMaxConnections              int64    `json:"httpMaxConnections"`
		HttpConnectionsPerHost          int64    `json:"httpConnectionsPerHost"`
		HttpPooledConnectionIdleTimeout int64    `json:"httpPooledConnectionIdleTimeout"`
		HttpBackendURL                  string   `json:"httpBackendUrl"`
		HttpBackendURLs                 []string `json:"httpBackendUrls"`
		MqttEnabled                     bool     `json:"mqttEnabled"`
		MqttPort                        int32    `json:"mqttPort"`
		MqttUpstreamBroker              string   `json:"mqttUpstreamBroker"`
		MqttForwardTopicPrefix          string   `json:"mqttForwardTopicPrefix"`
		GrpcEnabled                     bool     `json:"grpcEnabled"`
		GrpcPort                        int32    `json:"grpcPort"`
		GrpcBackendURL                  string   `json:"grpcBackendUrl"`
		RouteStrategyFile               string   `json:"routeStrategyFile"`
		PluginChain                     string   `json:"pluginChain"`
		PluginEncryptKey                string   `json:"pluginEncryptKey"`
		PluginConfigFile                string   `json:"pluginConfigFile"`
		TraceEnabled                    bool     `json:"traceEnabled"`
		TraceExporter                   string   `json:"traceExporter"`
		LogDir                          string   `json:"logDir"`
		LogFile                         string   `json:"logFile"`
	}
	c := l.RapidConfig
	eff := effective{
		Port:                            c.Port,
		HttpPort:                        c.HttpPort,
		HttpEnabled:                     c.HttpEnabledOrDefault(),
		HttpTLSEnable:                   c.HttpTLSEnabledOrDefault(),
		HttpTLSCertFile:                 c.HttpTLSCertFile,
		HttpTLSKeyFile:                  c.HttpTLSKeyFile,
		RapidId:                         c.RapidId,
		BufferSize:                      c.BufferSize,
		RequestTimeout:                  c.RequestTimeout,
		HttpConnectTimeout:              c.HttpConnectTimeout,
		HttpRequestTimeout:              c.HttpRequestTimeout,
		HttpMaxRequestRetry:             c.HttpMaxRequestRetry,
		HttpMaxConnections:              c.HttpMaxConnections,
		HttpConnectionsPerHost:          c.HttpConnectionsPerHost,
		HttpPooledConnectionIdleTimeout: c.HttpPooledConnectionIdleTimeout,
		HttpBackendURL:                  c.HttpBackendURL,
		HttpBackendURLs:                 c.HttpBackendURLs,
		MqttEnabled:                     c.MqttEnabledOrDefault(),
		MqttPort:                        c.MqttPort,
		MqttUpstreamBroker:              c.MqttUpstreamBroker,
		MqttForwardTopicPrefix:          c.MqttForwardTopicPrefix,
		GrpcEnabled:                     c.GrpcEnabledOrDefault(),
		GrpcPort:                        c.GrpcPort,
		GrpcBackendURL:                  c.GrpcBackendURL,
		RouteStrategyFile:               c.RouteStrategyFile,
		PluginChain:                     c.PluginChain,
		PluginEncryptKey:                c.PluginEncryptKey,
		PluginConfigFile:                c.PluginConfigFile,
		TraceEnabled:                    c.TraceEnabledOrDefault(),
		TraceExporter:                   c.TraceExporter,
		LogDir:                          c.LogDirOrDefault(),
		LogFile:                         c.LogFileOrDefault(),
	}
	b, _ := json.MarshalIndent(eff, "", "  ")
	log.Info.Printf("config loaded (file overrides env):\n%s", string(b))
}

func (l *Loader) applyEnv() {
	envMap := make(map[string]string)
	for _, e := range os.Environ() {
		parts := strings.SplitN(e, "=", 2)
		if len(parts) != 2 {
			continue
		}
		envMap[parts[0]] = parts[1]
	}
	utils.Properties2Object(envMap, &l.RapidConfig, ConfigEnvPrefix)
}

// GetLoader returns the global singleton Loader (created on first call).
func GetLoader() *Loader {
	loaderOnce.Do(func() {
		loader = NewLoader("")
	})
	return loader
}

// LoadFromPath loads config from the given path (recommended entry).
// Empty path uses DefaultConfigPath; supports relative (to CWD) or absolute paths.
func LoadFromPath(path string) RapidConfig {
	return GetLoader().Load(path)
}
