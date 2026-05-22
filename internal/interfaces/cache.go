package interfaces

import (
    "net/http"
    "time"
)

type CacheEntry interface {
    GetKey() string
    GetValue() []byte
    GetStatusCode() int
    GetHeaders() map[string][]string
    GetExpiresAt() time.Time
}

type Cache interface {
    Get(key string) CacheEntry
    Set(entry CacheEntry)
    GenerateKey(r *http.Request) string
    ShouldCache(r *http.Request, statusCode int, body []byte) bool
    InvalidateByKey(key string) bool
    InvalidateByPrefix(prefix string) int
    InvalidateByRegex(pattern string) (int, error)
    PurgeAll() int
    GetStats() map[string]interface{}
    ReloadConfig(config interface{})
}