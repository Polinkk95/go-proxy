package metrics

import (
    "sync"
)

type Metrics struct {
    CacheHits   int64
    CacheMisses int64
    mu          sync.RWMutex
}

func New() *Metrics {
    return &Metrics{}
}

func (m *Metrics) RecordCacheHit() {
    m.mu.Lock()
    defer m.mu.Unlock()
    m.CacheHits++
}

func (m *Metrics) RecordCacheMiss() {
    m.mu.Lock()
    defer m.mu.Unlock()
    m.CacheMisses++
}

func (m *Metrics) GetCacheStats() map[string]interface{} {
    m.mu.RLock()
    defer m.mu.RUnlock()
    return map[string]interface{}{
        "hits":   m.CacheHits,
        "misses": m.CacheMisses,
    }
}
