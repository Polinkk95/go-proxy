package proxy

import (
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"

	"go-proxy/internal/config"
	"go-proxy/internal/interfaces"
	"go-proxy/internal/logger"
	"go-proxy/internal/metrics"
	"go-proxy/internal/ratelimit"
	"go-proxy/internal/services"
	"go-proxy/pkg/utils"
)

type Handler struct {
	ipMatcher     interfaces.IPMatcher
	rateLimiter   *ratelimit.Manager
	cache         *services.CacheService
	cacheConfig   config.CacheConfig
	metrics       *metrics.Metrics
	backendURL    string
	totalRequests int64
	mu            sync.RWMutex
}

func NewHandler(
	ipMatcher interfaces.IPMatcher,
	rateLimiter *ratelimit.Manager,
	cache *services.CacheService,
	cacheConfig config.CacheConfig,
	metrics *metrics.Metrics,
	backendURL string,
) *Handler {
	return &Handler{
		ipMatcher:   ipMatcher,
		rateLimiter: rateLimiter,
		cache:       cache,
		cacheConfig: cacheConfig,
		metrics:     metrics,
		backendURL:  backendURL,
	}
}

func (h *Handler) IncrementTotalRequests() {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.totalRequests++
}

func (h *Handler) GetTotalRequests() int64 {
	h.mu.RLock()
	defer h.mu.RUnlock()
	return h.totalRequests
}

func (h *Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	clientIP := utils.GetClientIP(r)
	start := time.Now()

	h.IncrementTotalRequests()

	access, reason := h.ipMatcher.Check(clientIP)
	if access != "allowed" && access != "gray" {
		logger.Warn("Access denied", map[string]interface{}{
			"ip": clientIP, "path": r.URL.Path, "reason": reason,
		})
		http.Error(w, "Access denied", http.StatusForbidden)
		return
	}

	if access == "gray" {
		logger.Warn("Graylisted IP", map[string]interface{}{"ip": clientIP})
		w.Header().Set("X-Captcha-Required", "true")
		http.Error(w, "CAPTCHA required", http.StatusForbidden)
		return
	}

	if allowed, limitReason := h.rateLimiter.CheckRateLimit(clientIP, true); !allowed {
		logger.Warn("Rate limit exceeded", map[string]interface{}{
			"ip": clientIP, "reason": limitReason,
		})
		http.Error(w, "Rate limit exceeded", http.StatusTooManyRequests)
		return
	}
	defer h.rateLimiter.ReleaseConnection(clientIP)

	// Cache
	cacheKey := ""
	if r.Method == "GET" && h.cacheConfig.Enabled {
		cacheKey = h.cache.GenerateKey(r)
		if cached := h.cache.Get(cacheKey); cached != nil {
			h.metrics.RecordCacheHit()
			for k, v := range cached.Headers {
				w.Header()[k] = v
			}
			w.Header().Set("X-Cache", "HIT")
			w.WriteHeader(cached.StatusCode)
			w.Write(cached.Value)

			logger.Info("Cache HIT", map[string]interface{}{
				"ip": clientIP, "path": r.URL.Path,
				"duration_ms": time.Since(start).Milliseconds(),
			})
			return
		}
		h.metrics.RecordCacheMiss()
	}

	// Proxy to Java
	proxyURL := fmt.Sprintf("%s%s", h.backendURL, r.URL.Path)
	if r.URL.RawQuery != "" {
		proxyURL += "?" + r.URL.RawQuery
	}

	proxyReq, err := http.NewRequest(r.Method, proxyURL, r.Body)
	if err != nil {
		logger.Error("Failed to create proxy request", map[string]interface{}{"error": err.Error()})
		http.Error(w, "Internal error", http.StatusInternalServerError)
		return
	}
	proxyReq.Header = r.Header.Clone()

	client := &http.Client{Timeout: 30 * time.Second}
	resp, err := client.Do(proxyReq)
	if err != nil {
		logger.Error("Upstream error", map[string]interface{}{"error": err.Error()})
		http.Error(w, "Upstream error", http.StatusBadGateway)
		return
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		logger.Error("Failed to read response", map[string]interface{}{"error": err.Error()})
		http.Error(w, "Upstream error", http.StatusBadGateway)
		return
	}

	// Save to cache
	if r.Method == "GET" && h.cacheConfig.Enabled && shouldCache(r, resp, body, h.cacheConfig) {
		ttl := h.cacheConfig.DefaultTTL
		if resp.StatusCode >= 400 && h.cacheConfig.CacheErrors {
			ttl = h.cacheConfig.ErrorTTL
		}

		h.cache.Set(cacheKey, body, resp.StatusCode, resp.Header, int64(ttl.Seconds()))

		logger.Info("Cached response", map[string]interface{}{
			"path": r.URL.Path, "status": resp.StatusCode, "size": len(body),
		})
	}

	for k, v := range resp.Header {
		w.Header()[k] = v
	}
	w.Header().Set("X-Cache", "MISS")
	w.WriteHeader(resp.StatusCode)
	w.Write(body)

	logger.Info("Request completed", map[string]interface{}{
		"ip": clientIP, "method": r.Method, "path": r.URL.Path,
		"status": resp.StatusCode, "duration_ms": time.Since(start).Milliseconds(),
	})
}

// shouldCache определяет, нужно ли кэшировать ответ
func shouldCache(r *http.Request, resp *http.Response, body []byte, config config.CacheConfig) bool {
	if r.Method != "GET" {
		return false
	}

	if len(config.CachePaths) > 0 {
		matched := false
		for _, pattern := range config.CachePaths {
			if matchPath(r.URL.Path, pattern) {
				matched = true
				break
			}
		}
		if !matched {
			return false
		}
	}

	for _, pattern := range config.ExcludePaths {
		if matchPath(r.URL.Path, pattern) {
			return false
		}
	}

	if config.ExcludeSensitive {
		sensitivePaths := []string{"/login", "/auth", "/api/auth", "/admin", "/profile"}
		for _, sp := range sensitivePaths {
			if strings.Contains(r.URL.Path, sp) {
				return false
			}
		}
	}

	if resp.StatusCode >= 200 && resp.StatusCode < 300 {
		return true
	}

	if config.Cache3xx && resp.StatusCode >= 300 && resp.StatusCode < 400 {
		return true
	}

	if config.CacheErrors && resp.StatusCode >= 400 {
		return true
	}

	cacheControl := resp.Header.Get("Cache-Control")
	if strings.Contains(cacheControl, "no-cache") || strings.Contains(cacheControl, "no-store") {
		return false
	}

	bodySize := len(body)
	if config.MaxBodySizeKB > 0 && bodySize > config.MaxBodySizeKB*1024 {
		return false
	}
	if config.MinBodySizeKB > 0 && bodySize < config.MinBodySizeKB*1024 {
		return false
	}

	return false
}

func matchPath(path, pattern string) bool {
	if pattern == "*" {
		return true
	}
	if strings.Contains(pattern, "*") {
		prefix := strings.TrimSuffix(pattern, "*")
		return strings.HasPrefix(path, prefix)
	}
	return path == pattern
}
