package main

import (
    "fmt"
    "log"
    "net"
    "net/http"
    "time"

    "go-proxy/internal/api"
    "go-proxy/internal/config"
    "go-proxy/internal/interfaces"
    "go-proxy/internal/logger"
    "go-proxy/internal/metrics"
    "go-proxy/internal/proxy"
    "go-proxy/internal/ratelimit"
    "go-proxy/internal/repository"
    repoCache "go-proxy/internal/repository/cache"
    "go-proxy/internal/services"
)

func findFreePort() int {
    listener, err := net.Listen("tcp", ":0")
    if err != nil {
        return 8890
    }
    defer listener.Close()
    return listener.Addr().(*net.TCPAddr).Port
}

func main() {
    logger.Init("info", "stdout")
    logger.Info("Starting Go Proxy with clean architecture", nil)

    configPath := "configs/ip-lists.yaml"

    cfg, err := config.Load(configPath)
    if err != nil {
        logger.Warn("Could not load config, using defaults", map[string]interface{}{"error": err.Error()})
        cfg = &config.Config{
            Whitelist:     []string{"127.0.0.1", "::1"},
            DefaultPolicy: "allow",
            RateLimit: config.RateLimitConfig{
                RPS: 10, RPM: 100, RPH: 1000, RPD: 10000,
                DownloadSpeed: 1048576, UploadSpeed: 524288, TotalTraffic: 104857600,
                MaxConcurrentConns: 100, NewConnsPerSecond: 20,
            },
            Cache: config.CacheConfig{
                Enabled:          true,
                Capacity:         1000,
                MaxSizeMB:        100,
                DefaultTTL:       300 * time.Second,
                Cache3xx:         true,
                CacheErrors:      false,
                ErrorTTL:         60 * time.Second,
                MaxBodySizeKB:    1024,
                MinBodySizeKB:    1,
                CachePaths:       []string{"/api/*", "/public/*"},
                ExcludePaths:     []string{"/api/auth/*", "/api/admin/*"},
                ExcludeSensitive: true,
            },
        }
    }

    // ========== IP MATCHER (Repository + Service) ==========
    ipRepo := repository.NewMemoryIPRepository()
    var ipMatcher interfaces.IPMatcher = services.NewIPMatcher(ipRepo)
    ipMatcher.SetDefaultPolicy(cfg.DefaultPolicy)

    for _, ip := range cfg.Whitelist {
        ipMatcher.Add("whitelist", ip)
    }
    for _, ip := range cfg.Blacklist {
        ipMatcher.Add("blacklist", ip)
    }
    for _, ip := range cfg.Graylist {
        ipMatcher.Add("graylist", ip)
    }

    // ========== RATE LIMITER ==========
    rateLimitConfig := &ratelimit.Config{
        RPS:                cfg.RateLimit.RPS,
        RPM:                cfg.RateLimit.RPM,
        RPH:                cfg.RateLimit.RPH,
        RPD:                cfg.RateLimit.RPD,
        DownloadSpeed:      cfg.RateLimit.DownloadSpeed,
        UploadSpeed:        cfg.RateLimit.UploadSpeed,
        TotalTraffic:       cfg.RateLimit.TotalTraffic,
        MaxConcurrentConns: cfg.RateLimit.MaxConcurrentConns,
        NewConnsPerSecond:  cfg.RateLimit.NewConnsPerSecond,
    }
    rateLimiterManager := ratelimit.NewManager(rateLimitConfig)

    // ========== CACHE (Repository + Service) ==========
    cacheRepo := repoCache.NewMemoryCacheRepository(cfg.Cache)
    cacheService := services.NewCacheService(cacheRepo, cfg.Cache)

    // ========== METRICS ==========
    metricsInstance := metrics.New()

    // ========== HANDLERS ==========
    proxyHandler := proxy.NewHandler(ipMatcher, rateLimiterManager, cacheService, cfg.Cache, metricsInstance, "http://localhost:8080")
    apiHandlers := api.NewHandlers(ipMatcher, rateLimiterManager, cacheService, cfg.Cache, metricsInstance, proxyHandler)

    // ========== WATCHER ==========
    watcher, err := config.NewWatcher(configPath, func(newConfig *config.Config) {
        logger.Info("Reloading configuration...", nil)

        ipMatcher.ReloadFromConfig(newConfig.Whitelist, newConfig.Blacklist, newConfig.Graylist)

        newRateConfig := &ratelimit.Config{
            RPS:                newConfig.RateLimit.RPS,
            RPM:                newConfig.RateLimit.RPM,
            RPH:                newConfig.RateLimit.RPH,
            RPD:                newConfig.RateLimit.RPD,
            DownloadSpeed:      newConfig.RateLimit.DownloadSpeed,
            UploadSpeed:        newConfig.RateLimit.UploadSpeed,
            TotalTraffic:       newConfig.RateLimit.TotalTraffic,
            MaxConcurrentConns: newConfig.RateLimit.MaxConcurrentConns,
            NewConnsPerSecond:  newConfig.RateLimit.NewConnsPerSecond,
        }
        rateLimiterManager.ReloadConfig(newRateConfig)
        cacheService.ReloadConfig(newConfig.Cache)

        logger.Info("Configuration reloaded successfully", map[string]interface{}{
            "whitelist_count": len(newConfig.Whitelist),
            "blacklist_count": len(newConfig.Blacklist),
            "graylist_count":  len(newConfig.Graylist),
        })
    })
    if err != nil {
        logger.Warn("Could not start config watcher", map[string]interface{}{"error": err.Error()})
    } else {
        watcher.Start()
        defer watcher.Stop()
        logger.Info("Config watcher started", map[string]interface{}{"path": configPath})
    }

    // ========== РЕГИСТРАЦИЯ МАРШРУТОВ ==========
    http.HandleFunc("/", proxyHandler.ServeHTTP)
    http.HandleFunc("/health", apiHandlers.Health)
    http.HandleFunc("/api/ip_access/allowlists", func(w http.ResponseWriter, r *http.Request) {
        switch r.Method {
        case "GET":
            apiHandlers.GetAllowLists(w, r)
        case "POST":
            apiHandlers.PostAllowList(w, r)
        case "DELETE":
            apiHandlers.DeleteAllowList(w, r)
        default:
            http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
        }
    })
    http.HandleFunc("/api/ip_access/check", apiHandlers.CheckIP)
    http.HandleFunc("/api/cache/stats", apiHandlers.CacheStats)
    http.HandleFunc("/api/cache/invalidate", apiHandlers.InvalidateCache)
    http.HandleFunc("/api/metrics", apiHandlers.Metrics)
    http.HandleFunc("/api/rate_limit/stats", apiHandlers.RateLimitStats)

    http.HandleFunc("/dashboard", func(w http.ResponseWriter, r *http.Request) {
        http.ServeFile(w, r, "web/dashboard/index.html")
    })

    // Swagger документация
    http.HandleFunc("/swagger/", func(w http.ResponseWriter, r *http.Request) {
        http.ServeFile(w, r, "cmd/proxy/docs/swagger.json")
    })
    http.HandleFunc("/swagger/index.html", func(w http.ResponseWriter, r *http.Request) {
        w.Header().Set("Content-Type", "text/html")
        w.Write([]byte(`<!DOCTYPE html>
<html>
<head>
    <title>Swagger UI</title>
    <link rel="stylesheet" type="text/css" href="https://cdnjs.cloudflare.com/ajax/libs/swagger-ui/5.10.5/swagger-ui.css">
</head>
<body>
    <div id="swagger-ui"></div>
    <script src="https://cdnjs.cloudflare.com/ajax/libs/swagger-ui/5.10.5/swagger-ui-bundle.js"></script>
    <script>
        window.onload = function() {
            SwaggerUIBundle({
                url: "/swagger/doc.json",
                dom_id: "#swagger-ui"
            });
        }
    </script>
</body>
</html>`))
    })

    port := findFreePort()
    addr := fmt.Sprintf(":%d", port)

    // ВЫВОД ССЫЛОК
    fmt.Printf("\n✅ Go Proxy running on http://localhost%s\n", addr)
    fmt.Printf("🎯 Backend: http://localhost:8080\n")
    fmt.Printf("🔄 Config watcher: enabled (auto-reload on config change)\n")
    fmt.Printf("\n📦 Cache: enabled=true, capacity=%d, max_size=%dMB\n", cfg.Cache.Capacity, cfg.Cache.MaxSizeMB)
    fmt.Printf("\n📊 Health: http://localhost%s/health\n", addr)
    fmt.Printf("📈 Metrics: http://localhost%s/api/metrics\n", addr)
    fmt.Printf("🔄 Cache Stats: http://localhost%s/api/cache/stats\n", addr)
    fmt.Printf("🔍 IP Check: http://localhost%s/api/ip_access/check?ip=127.0.0.1\n", addr)
    fmt.Printf("📚 Swagger: http://localhost%s/swagger/index.html\n", addr)
    fmt.Printf("📊 Dashboard: http://localhost%s/dashboard\n\n", addr)

    log.Fatal(http.ListenAndServe(addr, nil))
}