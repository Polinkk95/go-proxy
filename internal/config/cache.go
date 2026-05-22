package config

import "time"

type CacheConfig struct {
    Enabled          bool          `yaml:"enabled"`
    Capacity         int           `yaml:"capacity"`
    MaxSizeMB        int64         `yaml:"max_size_mb"`
    DefaultTTL       time.Duration `yaml:"default_ttl"`
    Cache3xx         bool          `yaml:"cache_3xx"`
    CacheErrors      bool          `yaml:"cache_errors"`
    ErrorTTL         time.Duration `yaml:"error_ttl"`
    MaxBodySizeKB    int           `yaml:"max_body_size_kb"`
    MinBodySizeKB    int           `yaml:"min_body_size_kb"`
    CachePaths       []string      `yaml:"cache_paths"`
    ExcludePaths     []string      `yaml:"exclude_paths"`
    ExcludeSensitive bool          `yaml:"exclude_sensitive"`
}