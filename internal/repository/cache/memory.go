package cache

import (
    "container/list"
    "crypto/md5"
    "encoding/hex"
    "fmt"
    "net/http"
    "regexp"
    "strings"
    "sync"
    "time"

    "go-proxy/internal/config"
)

type MemoryCacheRepository struct {
    items       map[string]*CacheEntry
    capacity    int
    maxSize     int64
    currentSize int64
    ttl         time.Duration
    mu          sync.RWMutex
    lru         *list.List
    lruMap      map[string]*list.Element
}

func NewMemoryCacheRepository(cfg config.CacheConfig) *MemoryCacheRepository {
    maxSize := cfg.MaxSizeMB * 1024 * 1024
    return &MemoryCacheRepository{
        items:      make(map[string]*CacheEntry),
        capacity:   cfg.Capacity,
        maxSize:    maxSize,
        ttl:        cfg.DefaultTTL,
        lru:        list.New(),
        lruMap:     make(map[string]*list.Element),
    }
}

func (r *MemoryCacheRepository) GenerateKey(rq *http.Request) string {
    data := fmt.Sprintf("%s:%s:%s", rq.Method, rq.URL.Path, rq.URL.RawQuery)
    hash := md5.Sum([]byte(data))
    return hex.EncodeToString(hash[:])
}

func (r *MemoryCacheRepository) Get(key string) *CacheEntry {
    r.mu.Lock()
    defer r.mu.Unlock()

    entry, exists := r.items[key]
    if !exists {
        return nil
    }

    if time.Now().After(entry.ExpiresAt) {
        delete(r.items, key)
        if elem, ok := r.lruMap[key]; ok {
            r.lru.Remove(elem)
            delete(r.lruMap, key)
        }
        r.currentSize -= int64(len(entry.Value))
        return nil
    }

    if elem, ok := r.lruMap[key]; ok {
        r.lru.MoveToFront(elem)
    }

    return entry
}

func (r *MemoryCacheRepository) Set(entry *CacheEntry) {
    r.mu.Lock()
    defer r.mu.Unlock()

    entrySize := int64(len(entry.Value))

    if old, exists := r.items[entry.Key]; exists {
        r.currentSize -= int64(len(old.Value))
        if elem, ok := r.lruMap[entry.Key]; ok {
            r.lru.Remove(elem)
            delete(r.lruMap, entry.Key)
        }
    }

    for r.currentSize+entrySize > r.maxSize && r.lru.Len() > 0 {
        oldest := r.lru.Back()
        if oldest != nil {
            oldestKey := oldest.Value.(string)
            if oldestEntry, ok := r.items[oldestKey]; ok {
                r.currentSize -= int64(len(oldestEntry.Value))
                delete(r.items, oldestKey)
                delete(r.lruMap, oldestKey)
            }
            r.lru.Remove(oldest)
        }
    }

    for len(r.items) >= r.capacity && r.lru.Len() > 0 {
        oldest := r.lru.Back()
        if oldest != nil {
            oldestKey := oldest.Value.(string)
            if oldestEntry, ok := r.items[oldestKey]; ok {
                r.currentSize -= int64(len(oldestEntry.Value))
                delete(r.items, oldestKey)
                delete(r.lruMap, oldestKey)
            }
            r.lru.Remove(oldest)
        }
    }

    r.items[entry.Key] = entry
    r.currentSize += entrySize
    elem := r.lru.PushFront(entry.Key)
    r.lruMap[entry.Key] = elem
}

func (r *MemoryCacheRepository) Delete(key string) bool {
    r.mu.Lock()
    defer r.mu.Unlock()

    if entry, exists := r.items[key]; exists {
        r.currentSize -= int64(len(entry.Value))
        delete(r.items, key)
        if elem, ok := r.lruMap[key]; ok {
            r.lru.Remove(elem)
            delete(r.lruMap, key)
        }
        return true
    }
    return false
}

func (r *MemoryCacheRepository) InvalidateByKey(key string) bool {
    return r.Delete(key)
}

func (r *MemoryCacheRepository) InvalidateByPrefix(prefix string) int {
    r.mu.Lock()
    defer r.mu.Unlock()

    count := 0
    for key, entry := range r.items {
        if strings.HasPrefix(key, prefix) {
            r.currentSize -= int64(len(entry.Value))
            delete(r.items, key)
            if elem, ok := r.lruMap[key]; ok {
                r.lru.Remove(elem)
                delete(r.lruMap, key)
            }
            count++
        }
    }
    return count
}

func (r *MemoryCacheRepository) InvalidateByRegex(pattern string) (int, error) {
    r.mu.Lock()
    defer r.mu.Unlock()

    regex, err := regexp.Compile(pattern)
    if err != nil {
        return 0, err
    }

    count := 0
    for key, entry := range r.items {
        if regex.MatchString(key) {
            r.currentSize -= int64(len(entry.Value))
            delete(r.items, key)
            if elem, ok := r.lruMap[key]; ok {
                r.lru.Remove(elem)
                delete(r.lruMap, key)
            }
            count++
        }
    }
    return count, nil
}

func (r *MemoryCacheRepository) PurgeAll() int {
    r.mu.Lock()
    defer r.mu.Unlock()

    count := len(r.items)
    r.items = make(map[string]*CacheEntry)
    r.lru = list.New()
    r.lruMap = make(map[string]*list.Element)
    r.currentSize = 0
    return count
}

func (r *MemoryCacheRepository) GetStats() map[string]interface{} {
    r.mu.RLock()
    defer r.mu.RUnlock()

    return map[string]interface{}{
        "size":               len(r.items),
        "current_size_bytes": r.currentSize,
        "capacity":           r.capacity,
        "max_size_bytes":     r.maxSize,
        "ttl_seconds":        r.ttl.Seconds(),
    }
}