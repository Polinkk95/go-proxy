package cache

import (
    "net/http"
    "time"
)

type CacheEntry struct {
    Key        string
    Value      []byte
    StatusCode int
    Headers    map[string][]string
    ExpiresAt  time.Time
}

type CacheRepository interface {
    Get(key string) *CacheEntry
    Set(entry *CacheEntry)
    Delete(key string) bool
    InvalidateByKey(key string) bool
    InvalidateByPrefix(prefix string) int
    InvalidateByRegex(pattern string) (int, error)
    PurgeAll() int
    GenerateKey(r *http.Request) string
    GetStats() map[string]interface{}
}