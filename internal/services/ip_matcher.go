package services

import (
    "net"
    "strings"

    "go-proxy/internal/interfaces"
)

type IPMatcher struct {
    repo          interfaces.IPRepository
    defaultPolicy string
}

func NewIPMatcher(repo interfaces.IPRepository) interfaces.IPMatcher {
    return &IPMatcher{
        repo:          repo,
        defaultPolicy: "allow",
    }
}

func (s *IPMatcher) SetDefaultPolicy(policy string) {
    s.defaultPolicy = policy
}

func ipToUint32(ip net.IP) uint32 {
    ip = ip.To4()
    if ip == nil {
        return 0
    }
    return uint32(ip[0])<<24 | uint32(ip[1])<<16 | uint32(ip[2])<<8 | uint32(ip[3])
}

func (s *IPMatcher) Check(ip string) (access, reason string) {
    parsedIP := net.ParseIP(ip)
    if parsedIP == nil {
        return "denied", "invalid_ip"
    }
    ipUint := ipToUint32(parsedIP)

    if s.repo.IsBlacklisted(ip) {
        return "denied", "blacklist"
    }
    if s.repo.IsInBlacklistCIDR(parsedIP) {
        return "denied", "blacklist_cidr"
    }
    if s.repo.IsInBlacklistRange(ipUint) {
        return "denied", "blacklist_range"
    }

    if s.repo.IsWhitelisted(ip) {
        return "allowed", "whitelist"
    }
    if s.repo.IsInWhitelistCIDR(parsedIP) {
        return "allowed", "whitelist_cidr"
    }
    if s.repo.IsInWhitelistRange(ipUint) {
        return "allowed", "whitelist_range"
    }

    if s.repo.IsGraylisted(ip) {
        return "gray", "graylist"
    }

    if s.defaultPolicy == "allow" {
        return "allowed", "default_allow"
    }
    return "denied", "default_deny"
}

func (s *IPMatcher) Add(listType, ip string) error {
    if strings.Contains(ip, "-") {
        return nil
    }
    if strings.Contains(ip, "/") {
        _, cidr, err := net.ParseCIDR(ip)
        if err != nil {
            return err
        }
        switch listType {
        case "whitelist":
            s.repo.AddWhitelistCIDR(ip, cidr)
        case "blacklist":
            s.repo.AddBlacklistCIDR(ip, cidr)
        }
        return nil
    }

    if net.ParseIP(ip) == nil {
        return nil
    }

    switch listType {
    case "whitelist":
        s.repo.AddToWhitelist(ip)
    case "blacklist":
        s.repo.AddToBlacklist(ip)
    case "graylist":
        s.repo.AddToGraylist(ip)
    }
    return nil
}

func (s *IPMatcher) Remove(listType, ip string) {
    switch listType {
    case "whitelist":
        s.repo.RemoveFromWhitelist(ip)
    case "blacklist":
        s.repo.RemoveFromBlacklist(ip)
    case "graylist":
        s.repo.RemoveFromGraylist(ip)
    }
}

func (s *IPMatcher) GetLists() map[string]interface{} {
    return map[string]interface{}{
        "whitelist": s.repo.GetAllWhitelist(),
        "blacklist": s.repo.GetAllBlacklist(),
        "graylist":  s.repo.GetAllGraylist(),
    }
}

func (s *IPMatcher) ReloadFromConfig(whitelist, blacklist, graylist []string) {
    s.repo.ClearAll()
    for _, ip := range whitelist {
        s.Add("whitelist", ip)
    }
    for _, ip := range blacklist {
        s.Add("blacklist", ip)
    }
    for _, ip := range graylist {
        s.Add("graylist", ip)
    }
}