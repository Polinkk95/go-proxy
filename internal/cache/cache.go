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
)

type Entry struct {
    Key          string
    Value        []byte
    StatusCode   int
    Headers      map[string][]string
    CreatedAt    time.Time
    ExpiresAt    time.Time//когда истекает 
    ContentLength int
}

type Cache struct {
    items       map[string]*Entry
    capacity    int
    maxSize     int64
    currentSize int64
    ttl         time.Duration
    mu          sync.RWMutex
    lru         *list.List //двусвязный список
    lruMap      map[string]*list.Element //ищет элемент в списке за O(1)
}

type Config struct {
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

func New(config Config) *Cache {
    maxSize := config.MaxSizeMB * 1024 * 1024
    return &Cache{
        items:      make(map[string]*Entry),
        capacity:   config.Capacity,
        maxSize:    maxSize,
        ttl:        config.DefaultTTL,
        lru:        list.New(),
        lruMap:     make(map[string]*list.Element),
    }
}

func (c *Cache) GenerateKey(r *http.Request) string {
    data := fmt.Sprintf("%s:%s:%s", r.Method, r.URL.Path, r.URL.RawQuery)
    hash := md5.Sum([]byte(data))
    return hex.EncodeToString(hash[:])
}

//нужно ли кэшировать?
func (c *Cache) ShouldCache(r *http.Request, resp *http.Response, body []byte, config Config) bool {
    if r.Method != "GET" {
        return false
    }

    //подходит ли URL под один из шаблонов CachePaths
    if len(config.CachePaths) > 0 {
        matched := false
        for _, pattern := range config.CachePaths {//перебирает шаблоны
            if matchPath(r.URL.Path, pattern) {
                matched = true
                break
            }
        }
        if !matched {
            return false
        }
    }

    //подходит ли под исключающий шаблон
    for _, pattern := range config.ExcludePaths {
        if matchPath(r.URL.Path, pattern) {
            return false
        }
    }

    //не содержит ли искл слова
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

    //не запрещает ли нам джава
    cacheControl := resp.Header.Get("Cache-Control")
    if strings.Contains(cacheControl, "no-cache") || strings.Contains(cacheControl, "no-store") {
        return false
    }

    //не кэшируем слишком большие
    bodySize := len(body)
    if config.MaxBodySizeKB > 0 && bodySize > config.MaxBodySizeKB*1024 {
        return false
    }
    //и слишком маленькие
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

func (c *Cache) Set(entry *Entry) {
    c.mu.Lock()
    defer c.mu.Unlock()

    entrySize := int64(len(entry.Value))

    if old, exists := c.items[entry.Key]; exists {
        c.currentSize -= int64(len(old.Value))
        if elem, ok := c.lruMap[entry.Key]; ok {
            c.lru.Remove(elem)
            delete(c.lruMap, entry.Key)
        }
    }

    //берет самую старую запись и удаляет
    for c.currentSize+entrySize > c.maxSize && c.lru.Len() > 0 {
        oldest := c.lru.Back()
        if oldest != nil {
            oldestKey := oldest.Value.(string)
            if oldestEntry, ok := c.items[oldestKey]; ok {
                c.currentSize -= int64(len(oldestEntry.Value))
                delete(c.items, oldestKey)
                delete(c.lruMap, oldestKey)
            }
            c.lru.Remove(oldest)
        }
    }
    // Удаление старых записей по количеству
    for len(c.items) >= c.capacity && c.lru.Len() > 0 {
        oldest := c.lru.Back()
        if oldest != nil {
            oldestKey := oldest.Value.(string)
            if oldestEntry, ok := c.items[oldestKey]; ok {
                c.currentSize -= int64(len(oldestEntry.Value))
                delete(c.items, oldestKey)
                delete(c.lruMap, oldestKey)
            }
            c.lru.Remove(oldest)
        }
    }

    //Сохранение новой записи
    c.items[entry.Key] = entry
    c.currentSize += entrySize
    elem := c.lru.PushFront(entry.Key)
    c.lruMap[entry.Key] = elem
}

//пытается найти запись по ключу
func (c *Cache) Get(key string) *Entry {
    c.mu.Lock()
    defer c.mu.Unlock()

    entry, exists := c.items[key]
    if !exists {
        return nil
    }

    if time.Now().After(entry.ExpiresAt) {
        delete(c.items, key)//удаляет из основного хранилища
        if elem, ok := c.lruMap[key]; ok {
            c.lru.Remove(elem)//удаляет из списка популярности
            delete(c.lruMap, key) //удаляет из списка поиска
        }
        c.currentSize -= int64(len(entry.Value))
        return nil
    }

    if elem, ok := c.lruMap[key]; ok {
        c.lru.MoveToFront(elem)//перемещает запись в начало списка
    }

    return entry
}

func (c *Cache) InvalidateByKey(key string) bool {
    c.mu.Lock()
    defer c.mu.Unlock()

    if entry, exists := c.items[key]; exists {
        c.currentSize -= int64(len(entry.Value))
        delete(c.items, key)
        if elem, ok := c.lruMap[key]; ok {
            c.lru.Remove(elem)
            delete(c.lruMap, key)
        }
        return true
    }
    return false
}

func (c *Cache) InvalidateByPrefix(prefix string) int {//чьи ключи начинаются с определенного префикса
    c.mu.Lock()
    defer c.mu.Unlock()

    count := 0
    for key, entry := range c.items {
        if strings.HasPrefix(key, prefix) {
            c.currentSize -= int64(len(entry.Value))
            delete(c.items, key)
            if elem, ok := c.lruMap[key]; ok {
                c.lru.Remove(elem)
                delete(c.lruMap, key)
            }
            count++
        }
    }
    return count
}

func (c *Cache) InvalidateByRegex(pattern string) (int, error) {
    c.mu.Lock()
    defer c.mu.Unlock()

    regex, err := regexp.Compile(pattern)//превращ строку в регул выражение
    if err != nil {
        return 0, err
    }

    count := 0 //сколько удаленр    
    for key, entry := range c.items {
        if regex.MatchString(key) {
            c.currentSize -= int64(len(entry.Value))
            delete(c.items, key)
            if elem, ok := c.lruMap[key]; ok {
                c.lru.Remove(elem)
                delete(c.lruMap, key)
            }
            count++
        }
    }
    return count, nil
}
//полностью очищает кэш
func (c *Cache) PurgeAll() int {
    c.mu.Lock()
    defer c.mu.Unlock()

    count := len(c.items)
    c.items = make(map[string]*Entry)
    c.lru = list.New()
    c.lruMap = make(map[string]*list.Element)
    c.currentSize = 0
    return count
}

func (c *Cache) GetStats() map[string]interface{} {
    c.mu.RLock()
    defer c.mu.RUnlock()

    return map[string]interface{}{
        "size":                len(c.items),
        "current_size_bytes": c.currentSize,
        "capacity":           c.capacity,
        "max_size_bytes":     c.maxSize,
        "ttl_seconds":        c.ttl.Seconds(),
    }
}
