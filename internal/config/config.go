package config

import (
	"os"
	"sync"

	"gopkg.in/yaml.v3"
)

type RateLimitConfig struct {
	RPS int64 `yaml:"rps"`
	RPM int64 `yaml:"rpm"`
	RPH int64 `yaml:"rph"`
	RPD int64 `yaml:"rpd"`

	DownloadSpeed int64 `yaml:"download_speed"`
	UploadSpeed   int64 `yaml:"upload_speed"`
	TotalTraffic  int64 `yaml:"total_traffic"`

	MaxConcurrentConns int64 `yaml:"max_concurrent_conns"`
	NewConnsPerSecond  int64 `yaml:"new_conns_per_second"`
}

type Config struct {
	Whitelist     []string        `yaml:"whitelist"`
	Blacklist     []string        `yaml:"blacklist"`
	Graylist      []string        `yaml:"graylist"`
	DefaultPolicy string          `yaml:"default_policy"`
	RateLimit     RateLimitConfig `yaml:"rate_limit"`
	Cache         CacheConfig     `yaml:"cache"` // теперь из этого же пакета
}

var (
	globalConfig *Config
	configMu     sync.RWMutex
)

func Get() *Config {
	configMu.RLock()
	defer configMu.RUnlock()
	return globalConfig
}

func Load(path string) (*Config, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}

	var cfg Config
	if err := yaml.Unmarshal(data, &cfg); err != nil {
		return nil, err
	}

	configMu.Lock()
	globalConfig = &cfg
	configMu.Unlock()

	return &cfg, nil
}

func Reload(path string) error {
	_, err := Load(path)
	return err
}
