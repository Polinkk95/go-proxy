package ratelimit

import (
    "sync"
    "time"
)

type TokenBucket struct {
    tokens     float64
    maxTokens  float64
    refillRate float64//скорочть пополнения
    lastUpdate time.Time
    mu         sync.Mutex
}

func NewTokenBucket(maxTokens float64, refillRate float64) *TokenBucket {
    return &TokenBucket{
        tokens:     maxTokens,
        maxTokens:  maxTokens,
        refillRate: refillRate,
        lastUpdate: time.Now(),
    }
}

func (tb *TokenBucket) Allow() bool {
    tb.mu.Lock()
    defer tb.mu.Unlock()

    now := time.Now()
    elapsed := now.Sub(tb.lastUpdate).Seconds()//сколько времени прошло с посленего пополнения
    tb.tokens += elapsed * tb.refillRate
    if tb.tokens > tb.maxTokens {
        tb.tokens = tb.maxTokens
    }
    tb.lastUpdate = now

    if tb.tokens >= 1 {
        tb.tokens--
        return true
    }
    return false
}

type ConnectionLimiter struct {
    activeConns int64
    maxConns    int64
    mu          sync.Mutex
}

func NewConnectionLimiter(maxConns int64) *ConnectionLimiter {
    return &ConnectionLimiter{maxConns: maxConns}
}
//смотрит есть ли свободные места для соединения
func (cl *ConnectionLimiter) Acquire() bool {
    cl.mu.Lock()
    defer cl.mu.Unlock()
    if cl.activeConns < cl.maxConns {
        cl.activeConns++
        return true
    }
    return false
}
//уменьшает счетчик активных соединений на 1
func (cl *ConnectionLimiter) Release() {
    cl.mu.Lock()
    defer cl.mu.Unlock()
    if cl.activeConns > 0 {
        cl.activeConns--
    }
}

type TrafficCounter struct {
    downloaded int64
    uploaded   int64
    mu         sync.Mutex
}

func NewTrafficCounter() *TrafficCounter {
    return &TrafficCounter{}
}

func (tc *TrafficCounter) AddDownload(bytes int64) {
    tc.mu.Lock()
    defer tc.mu.Unlock()
    tc.downloaded += bytes
}

func (tc *TrafficCounter) AddUpload(bytes int64) {
    tc.mu.Lock()
    defer tc.mu.Unlock()
    tc.uploaded += bytes
}
//личный счётчик ограничений для одного конкретного IP
type ClientLimiter struct {
    IP          string
    RPSBucket   *TokenBucket
    RPMBucket   *TokenBucket
    RPHBucket   *TokenBucket
    RPDBucket   *TokenBucket
    Traffic     *TrafficCounter
    Connections *ConnectionLimiter
    NewConns    *TokenBucket
}
//выдает CLientLimiter для каждого ip
type Manager struct {
    clients map[string]*ClientLimiter
    config  *Config
    mu      sync.RWMutex
}

type Config struct {
    RPS  int64
    RPM  int64
    RPH  int64
    RPD  int64

    DownloadSpeed int64
    UploadSpeed   int64
    TotalTraffic  int64

    MaxConcurrentConns int64
    NewConnsPerSecond  int64
}

func NewManager(config *Config) *Manager {
    return &Manager{
        clients: make(map[string]*ClientLimiter),
        config:  config,
    }
}

func (m *Manager) getOrCreate(ip string) *ClientLimiter {
    m.mu.Lock()
    defer m.mu.Unlock()

    if client, exists := m.clients[ip]; exists {
        return client
    }

    //либо карточка ограничений создается впервые
    client := &ClientLimiter{
        IP:          ip,
        RPSBucket:   NewTokenBucket(float64(m.config.RPS), float64(m.config.RPS)),
        RPMBucket:   NewTokenBucket(float64(m.config.RPM), float64(m.config.RPM)/60.0),
        RPHBucket:   NewTokenBucket(float64(m.config.RPH), float64(m.config.RPH)/3600.0),
        RPDBucket:   NewTokenBucket(float64(m.config.RPD), float64(m.config.RPD)/86400.0),
        Traffic:     NewTrafficCounter(),
        Connections: NewConnectionLimiter(m.config.MaxConcurrentConns),
        NewConns:    NewTokenBucket(float64(m.config.NewConnsPerSecond), float64(m.config.NewConnsPerSecond)),
    }
    m.clients[ip] = client
    return client
}

func (m *Manager) CheckRateLimit(ip string, isNewConnection bool) (bool, string) {
    client := m.getOrCreate(ip)

    if isNewConnection {
        if !client.Connections.Acquire() {
            return false, "max_concurrent_connections_exceeded"
        }
        if !client.NewConns.Allow() {
            client.Connections.Release()
            return false, "new_connections_per_second_exceeded"
        }
    }

    if !client.RPSBucket.Allow() {
        return false, "rps_limit_exceeded"
    }
    if !client.RPMBucket.Allow() {
        return false, "rpm_limit_exceeded"
    }
    if !client.RPHBucket.Allow() {
        return false, "rph_limit_exceeded"
    }
    if !client.RPDBucket.Allow() {
        return false, "rpd_limit_exceeded"
    }

    return true, ""
}

func (m *Manager) ReleaseConnection(ip string) {
    m.mu.RLock()
    defer m.mu.RUnlock()
    if client, exists := m.clients[ip]; exists {
        client.Connections.Release()
    }
}
