package ratelimit

// ReloadConfig обновляет конфигурацию rate limiter'а
func (m *Manager) ReloadConfig(config *Config) {
    m.mu.Lock()
    defer m.mu.Unlock()
    
    m.config = config
    

    m.clients = make(map[string]*ClientLimiter)
}