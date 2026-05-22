package cache

// ReloadConfig обновляет конфигурацию кэша, вызывается автоматически
func (c *Cache) ReloadConfig(config Config) {
    c.mu.Lock()
    defer c.mu.Unlock()
    
    // Обновляем конфигурацию
    c.capacity = config.Capacity
    c.maxSize = config.MaxSizeMB * 1024 * 1024
    c.ttl = config.DefaultTTL
}