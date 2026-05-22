package interfaces

import "net"

type IPRepository interface {
    IsWhitelisted(ip string) bool
    IsBlacklisted(ip string) bool
    IsGraylisted(ip string) bool
    IsInWhitelistCIDR(ip net.IP) bool
    IsInBlacklistCIDR(ip net.IP) bool
    IsInWhitelistRange(ipUint uint32) bool
    IsInBlacklistRange(ipUint uint32) bool

    AddToWhitelist(ip string)
    AddToBlacklist(ip string)
    AddToGraylist(ip string)
    AddWhitelistCIDR(cidr string, ipnet *net.IPNet)
    AddBlacklistCIDR(cidr string, ipnet *net.IPNet)
    AddWhitelistRange(start, end uint32)
    AddBlacklistRange(start, end uint32)

    RemoveFromWhitelist(ip string)
    RemoveFromBlacklist(ip string)
    RemoveFromGraylist(ip string)
    RemoveWhitelistCIDR(cidr string)
    RemoveBlacklistCIDR(cidr string)
    RemoveWhitelistRange(start, end uint32)
    RemoveBlacklistRange(start, end uint32)

    GetAllWhitelist() []string
    GetAllBlacklist() []string
    GetAllGraylist() []string

    ClearAll()
}