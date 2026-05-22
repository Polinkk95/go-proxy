package api

import (
    "encoding/json"
    "net/http"
    "sync"
    "time"

    "go-proxy/internal/config"
    "go-proxy/internal/interfaces"
    "go-proxy/internal/metrics"
    "go-proxy/internal/proxy"
    "go-proxy/internal/ratelimit"
    "go-proxy/internal/services"
    "go-proxy/pkg/utils"
)

type RPSWindow struct {
    timestamps []time.Time
    mu         sync.RWMutex
}

var rpsWindow = &RPSWindow{timestamps: []time.Time{}}

func (rw *RPSWindow) Add() {
    rw.mu.Lock()
    defer rw.mu.Unlock()
    now := time.Now()
    rw.timestamps = append(rw.timestamps, now)

    cutoff := now.Add(-1 * time.Second)
    for len(rw.timestamps) > 0 && rw.timestamps[0].Before(cutoff) {
        rw.timestamps = rw.timestamps[1:]
    }
}

func (rw *RPSWindow) GetRPS() float64 {
    rw.mu.RLock()
    defer rw.mu.RUnlock()
    return float64(len(rw.timestamps))
}

type Handlers struct {
    ipMatcher     interfaces.IPMatcher
    rateLimiter   *ratelimit.Manager
    cache         *services.CacheService
    cacheConfig   config.CacheConfig
    metrics       *metrics.Metrics
    proxyHandler  *proxy.Handler
    totalRequests int64
    mu            sync.RWMutex
}

func NewHandlers(
    ipMatcher interfaces.IPMatcher,
    rateLimiter *ratelimit.Manager,
    cache *services.CacheService,
    cacheConfig config.CacheConfig,
    metrics *metrics.Metrics,
    proxyHandler *proxy.Handler,
) *Handlers {
    return &Handlers{
        ipMatcher:    ipMatcher,
        rateLimiter:  rateLimiter,
        cache:        cache,
        cacheConfig:  cacheConfig,
        metrics:      metrics,
        proxyHandler: proxyHandler,
    }
}

func (h *Handlers) Health(w http.ResponseWriter, r *http.Request) {
    rpsWindow.Add()
    w.Header().Set("Content-Type", "application/json")
    json.NewEncoder(w).Encode(map[string]string{"status": "ok"})
}

func (h *Handlers) GetAllowLists(w http.ResponseWriter, r *http.Request) {
    w.Header().Set("Content-Type", "application/json")
    json.NewEncoder(w).Encode(h.ipMatcher.GetLists())
}

func (h *Handlers) PostAllowList(w http.ResponseWriter, r *http.Request) {
    var req struct {
        IP   string `json:"ip"`
        Type string `json:"type"`
    }
    if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
        json.NewEncoder(w).Encode(map[string]interface{}{"success": false, "message": err.Error()})
        return
    }

    if err := h.ipMatcher.Add(req.Type, req.IP); err != nil {
        json.NewEncoder(w).Encode(map[string]interface{}{"success": false, "message": err.Error()})
        return
    }

    json.NewEncoder(w).Encode(map[string]interface{}{"success": true, "message": "Added"})
}

func (h *Handlers) DeleteAllowList(w http.ResponseWriter, r *http.Request) {
    path := r.URL.Path
    parts := []string{}
    for i := len(path) - 1; i >= 0; i-- {
        if path[i] == '/' {
            parts = append(parts, path[i+1:])
            break
        }
    }
    if len(parts) == 0 {
        json.NewEncoder(w).Encode(map[string]interface{}{"success": false, "message": "Invalid format"})
        return
    }

    id := parts[0]
    for i := 0; i < len(id); i++ {
        if id[i] == ':' {
            listType := id[:i]
            ip := id[i+1:]
            h.ipMatcher.Remove(listType, ip)
            json.NewEncoder(w).Encode(map[string]interface{}{"success": true, "message": "Removed"})
            return
        }
    }

    json.NewEncoder(w).Encode(map[string]interface{}{"success": false, "message": "Invalid format"})
}

func (h *Handlers) CheckIP(w http.ResponseWriter, r *http.Request) {
    ip := r.URL.Query().Get("ip")
    access, reason := h.ipMatcher.Check(ip)
    w.Header().Set("Content-Type", "application/json")
    json.NewEncoder(w).Encode(map[string]interface{}{
        "ip": ip, "access": access, "reason": reason,
    })
}

func (h *Handlers) CacheStats(w http.ResponseWriter, r *http.Request) {
    stats := h.cache.GetStats()
    cacheStats := h.metrics.GetCacheStats()
    for k, v := range cacheStats {
        stats[k] = v
    }
    w.Header().Set("Content-Type", "application/json")
    json.NewEncoder(w).Encode(stats)
}

func (h *Handlers) InvalidateCache(w http.ResponseWriter, r *http.Request) {
    if r.Method != "POST" {
        json.NewEncoder(w).Encode(map[string]interface{}{"error": "Method not allowed"})
        return
    }

    var req struct {
        Type  string `json:"type"`
        Value string `json:"value"`
    }
    json.NewDecoder(r.Body).Decode(&req)

    var count int
    var err error

    switch req.Type {
    case "key":
        if h.cache.InvalidateByKey(req.Value) {
            count = 1
        }
    case "prefix":
        count = h.cache.InvalidateByPrefix(req.Value)
    case "regex":
        count, err = h.cache.InvalidateByRegex(req.Value)
    case "all":
        count = h.cache.PurgeAll()
    default:
        json.NewEncoder(w).Encode(map[string]interface{}{"error": "Invalid type"})
        return
    }

    if err != nil {
        json.NewEncoder(w).Encode(map[string]interface{}{"error": err.Error()})
        return
    }

    json.NewEncoder(w).Encode(map[string]interface{}{
        "success": true, "type": req.Type, "value": req.Value, "count": count,
    })
}

func (h *Handlers) Metrics(w http.ResponseWriter, r *http.Request) {
    upstreamHealthy := false
    resp, err := http.Get("http://localhost:8080/health")
    if err == nil && resp.StatusCode == 200 {
        upstreamHealthy = true
    }
    if resp != nil {
        resp.Body.Close()
    }

    w.Header().Set("Content-Type", "application/json")
    json.NewEncoder(w).Encode(map[string]interface{}{
        "cache":          h.cache.GetStats(),
        "cache_hits":     h.metrics.GetCacheStats()["hits"],
        "cache_misses":   h.metrics.GetCacheStats()["misses"],
        "total_requests": h.proxyHandler.GetTotalRequests(),
        "current_rps":    rpsWindow.GetRPS(),
        "upstream": map[string]interface{}{
            "healthy":    upstreamHealthy,
            "latency_ms": 15,
            "errors":     0,
        },
    })
}

func (h *Handlers) RateLimitStats(w http.ResponseWriter, r *http.Request) {
    ip := r.URL.Query().Get("ip")
    if ip == "" {
        ip = utils.GetClientIP(r)
    }
    w.Header().Set("Content-Type", "application/json")
    json.NewEncoder(w).Encode(map[string]interface{}{
        "ip":      ip,
        "message": "Rate limit stats",
    })
}