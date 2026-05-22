package interfaces

type Metrics interface {
    RecordCacheHit()
    RecordCacheMiss()
    GetCacheStats() map[string]interface{}
}