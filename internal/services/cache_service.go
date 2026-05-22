package services

import (
    "net/http"
    "time"

    "go-proxy/internal/config"
    repoCache "go-proxy/internal/repository/cache"
)

type CacheService struct {
    repo   repoCache.CacheRepository
    config config.CacheConfig
}

func NewCacheService(repo repoCache.CacheRepository, cfg config.CacheConfig) *CacheService {
    return &CacheService{
        repo:   repo,
        config: cfg,
    }
}

func (s *CacheService) GenerateKey(r *http.Request) string {
    return s.repo.GenerateKey(r)
}

func (s *CacheService) Get(key string) *repoCache.CacheEntry {
    return s.repo.Get(key)
}

func (s *CacheService) Set(key string, value []byte, statusCode int, headers map[string][]string, ttl int64) {
    entry := &repoCache.CacheEntry{
        Key:        key,
        Value:      value,
        StatusCode: statusCode,
        Headers:    headers,
        ExpiresAt:  time.Now().Add(time.Duration(ttl) * time.Second),
    }
    s.repo.Set(entry)
}

func (s *CacheService) InvalidateByKey(key string) bool {
    return s.repo.InvalidateByKey(key)
}

func (s *CacheService) InvalidateByPrefix(prefix string) int {
    return s.repo.InvalidateByPrefix(prefix)
}

func (s *CacheService) InvalidateByRegex(pattern string) (int, error) {
    return s.repo.InvalidateByRegex(pattern)
}

func (s *CacheService) PurgeAll() int {
    return s.repo.PurgeAll()
}

func (s *CacheService) GetStats() map[string]interface{} {
    return s.repo.GetStats()
}

func (s *CacheService) ReloadConfig(cfg config.CacheConfig) {
    s.config = cfg
}