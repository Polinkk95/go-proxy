package interfaces

type IPMatcher interface {
    Check(ip string) (access, reason string)
    Add(listType, ip string) error
    Remove(listType, ip string)
    GetLists() map[string]interface{}
    SetDefaultPolicy(policy string)
    ReloadFromConfig(whitelist, blacklist, graylist []string)
}