package repository

import (
    "net"
    "sync"

    "go-proxy/internal/interfaces"
)

type IPRange struct {
    Start uint32
    End   uint32
}

type MemoryIPRepository struct {
    whitelistCIDR   map[string]*net.IPNet
    whitelistRanges []IPRange
    whitelistSingle map[string]bool
    blacklistCIDR   map[string]*net.IPNet
    blacklistRanges []IPRange
    blacklistSingle map[string]bool
    graylistSingle  map[string]bool
    mu              sync.RWMutex
}

func NewMemoryIPRepository() interfaces.IPRepository {
    return &MemoryIPRepository{
        whitelistCIDR:   make(map[string]*net.IPNet),
        whitelistRanges: []IPRange{},
        whitelistSingle: make(map[string]bool),
        blacklistCIDR:   make(map[string]*net.IPNet),
        blacklistRanges: []IPRange{},
        blacklistSingle: make(map[string]bool),
        graylistSingle:  make(map[string]bool),
    }
}

func (r *MemoryIPRepository) IsWhitelisted(ip string) bool {
    r.mu.RLock()
    defer r.mu.RUnlock()
    return r.whitelistSingle[ip]
}

func (r *MemoryIPRepository) IsBlacklisted(ip string) bool {
    r.mu.RLock()
    defer r.mu.RUnlock()
    return r.blacklistSingle[ip]
}

func (r *MemoryIPRepository) IsGraylisted(ip string) bool {
    r.mu.RLock()
    defer r.mu.RUnlock()
    return r.graylistSingle[ip]
}

func (r *MemoryIPRepository) IsInWhitelistCIDR(ip net.IP) bool {
    r.mu.RLock()
    defer r.mu.RUnlock()
    for _, cidr := range r.whitelistCIDR {
        if cidr.Contains(ip) {
            return true
        }
    }
    return false
}

func (r *MemoryIPRepository) IsInBlacklistCIDR(ip net.IP) bool {
    r.mu.RLock()
    defer r.mu.RUnlock()
    for _, cidr := range r.blacklistCIDR {
        if cidr.Contains(ip) {
            return true
        }
    }
    return false
}

func (r *MemoryIPRepository) IsInWhitelistRange(ipUint uint32) bool {
    r.mu.RLock()
    defer r.mu.RUnlock()
    for _, rng := range r.whitelistRanges {
        if ipUint >= rng.Start && ipUint <= rng.End {
            return true
        }
    }
    return false
}

func (r *MemoryIPRepository) IsInBlacklistRange(ipUint uint32) bool {
    r.mu.RLock()
    defer r.mu.RUnlock()
    for _, rng := range r.blacklistRanges {
        if ipUint >= rng.Start && ipUint <= rng.End {
            return true
        }
    }
    return false
}

func (r *MemoryIPRepository) AddToWhitelist(ip string) {
    r.mu.Lock()
    defer r.mu.Unlock()
    r.whitelistSingle[ip] = true
}

func (r *MemoryIPRepository) AddToBlacklist(ip string) {
    r.mu.Lock()
    defer r.mu.Unlock()
    r.blacklistSingle[ip] = true
}

func (r *MemoryIPRepository) AddToGraylist(ip string) {
    r.mu.Lock()
    defer r.mu.Unlock()
    r.graylistSingle[ip] = true
}

func (r *MemoryIPRepository) AddWhitelistCIDR(cidr string, ipnet *net.IPNet) {
    r.mu.Lock()
    defer r.mu.Unlock()
    r.whitelistCIDR[cidr] = ipnet
}

func (r *MemoryIPRepository) AddBlacklistCIDR(cidr string, ipnet *net.IPNet) {
    r.mu.Lock()
    defer r.mu.Unlock()
    r.blacklistCIDR[cidr] = ipnet
}

func (r *MemoryIPRepository) AddWhitelistRange(start, end uint32) {
    r.mu.Lock()
    defer r.mu.Unlock()
    r.whitelistRanges = append(r.whitelistRanges, IPRange{Start: start, End: end})
}

func (r *MemoryIPRepository) AddBlacklistRange(start, end uint32) {
    r.mu.Lock()
    defer r.mu.Unlock()
    r.blacklistRanges = append(r.blacklistRanges, IPRange{Start: start, End: end})
}

func (r *MemoryIPRepository) RemoveFromWhitelist(ip string) {
    r.mu.Lock()
    defer r.mu.Unlock()
    delete(r.whitelistSingle, ip)
}

func (r *MemoryIPRepository) RemoveFromBlacklist(ip string) {
    r.mu.Lock()
    defer r.mu.Unlock()
    delete(r.blacklistSingle, ip)
}

func (r *MemoryIPRepository) RemoveFromGraylist(ip string) {
    r.mu.Lock()
    defer r.mu.Unlock()
    delete(r.graylistSingle, ip)
}

func (r *MemoryIPRepository) RemoveWhitelistCIDR(cidr string) {
    r.mu.Lock()
    defer r.mu.Unlock()
    delete(r.whitelistCIDR, cidr)
}

func (r *MemoryIPRepository) RemoveBlacklistCIDR(cidr string) {
    r.mu.Lock()
    defer r.mu.Unlock()
    delete(r.blacklistCIDR, cidr)
}

func (r *MemoryIPRepository) RemoveWhitelistRange(start, end uint32) {
    r.mu.Lock()
    defer r.mu.Unlock()
    newRanges := []IPRange{}
    for _, rng := range r.whitelistRanges {
        if rng.Start != start || rng.End != end {
            newRanges = append(newRanges, rng)
        }
    }
    r.whitelistRanges = newRanges
}

func (r *MemoryIPRepository) RemoveBlacklistRange(start, end uint32) {
    r.mu.Lock()
    defer r.mu.Unlock()
    newRanges := []IPRange{}
    for _, rng := range r.blacklistRanges {
        if rng.Start != start || rng.End != end {
            newRanges = append(newRanges, rng)
        }
    }
    r.blacklistRanges = newRanges
}

func (r *MemoryIPRepository) GetAllWhitelist() []string {
    r.mu.RLock()
    defer r.mu.RUnlock()
    result := make([]string, 0)
    for ip := range r.whitelistSingle {
        result = append(result, ip)
    }
    for cidr := range r.whitelistCIDR {
        result = append(result, cidr)
    }
    return result
}

func (r *MemoryIPRepository) GetAllBlacklist() []string {
    r.mu.RLock()
    defer r.mu.RUnlock()
    result := make([]string, 0)
    for ip := range r.blacklistSingle {
        result = append(result, ip)
    }
    for cidr := range r.blacklistCIDR {
        result = append(result, cidr)
    }
    return result
}

func (r *MemoryIPRepository) GetAllGraylist() []string {
    r.mu.RLock()
    defer r.mu.RUnlock()
    result := make([]string, 0)
    for ip := range r.graylistSingle {
        result = append(result, ip)
    }
    return result
}

func (r *MemoryIPRepository) ClearAll() {
    r.mu.Lock()
    defer r.mu.Unlock()
    r.whitelistCIDR = make(map[string]*net.IPNet)
    r.whitelistRanges = []IPRange{}
    r.whitelistSingle = make(map[string]bool)
    r.blacklistCIDR = make(map[string]*net.IPNet)
    r.blacklistRanges = []IPRange{}
    r.blacklistSingle = make(map[string]bool)
    r.graylistSingle = make(map[string]bool)
}