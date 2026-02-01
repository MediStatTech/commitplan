package commitplan

import "sync/atomic"

var keyResolverGlobal atomic.Value // holds func(int) string

func setGlobalKeyResolver(fn func(int) string) { keyResolverGlobal.Store(fn) }

func resolveKey(k int) string {
    if v := keyResolverGlobal.Load(); v != nil {
        return v.(func(int) string)(k)
    }
    return ""
}

