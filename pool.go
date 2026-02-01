package commitplan

import (
	"sync"
)

// planPool provides object pooling for Plan instances to reduce allocations
var planPool = sync.Pool{
	New: func() any {
		return &Plan{
			buckets: make(map[string][]any, 4),
			tb:      make(map[string]any, 4),
			pre:     make([]Effect, 0, 4),
			post:    make([]Effect, 0, 4),
			fin:     make([]Effect, 0, 4),
			notes:   make([]any, 0, 4),
		}
	},
}

// NewPlan returns a new Plan instance from the pool
func NewPlan() *Plan {
	p := planPool.Get().(*Plan)
	// Ensure clean state
	p.mu.Lock()
	if p.buckets == nil {
		p.buckets = make(map[string][]any, 4)
	} else {
		for k := range p.buckets {
			delete(p.buckets, k)
		}
	}
	if p.tb == nil {
		p.tb = make(map[string]any, 4)
	} else {
		for k := range p.tb {
			delete(p.tb, k)
		}
	}
	p.pre = p.pre[:0]
	p.post = p.post[:0]
	p.fin = p.fin[:0]
	p.notes = p.notes[:0]
	p.mu.Unlock()
	return p
}

// ReleasePlan returns a Plan to the pool for reuse
func ReleasePlan(p *Plan) {
	if p == nil {
		return
	}
	p.mu.Lock()
	// Clear but keep capacity
	for k, v := range p.buckets {
		if cap(v) > 1024 { // Don't keep huge slices
			delete(p.buckets, k)
		} else {
			p.buckets[k] = v[:0]
		}
	}
	for k, v := range p.tb {
		// Type-erased check for slice capacity
		if s, ok := v.(interface{ Cap() int }); ok && s.Cap() > 1024 {
			delete(p.tb, k)
		} else {
			p.tb[k] = nil // Will be recreated with proper type
		}
	}
	if cap(p.pre) > 64 {
		p.pre = nil
	} else {
		p.pre = p.pre[:0]
	}
	if cap(p.post) > 64 {
		p.post = nil
	} else {
		p.post = p.post[:0]
	}
	if cap(p.fin) > 64 {
		p.fin = nil
	} else {
		p.fin = p.fin[:0]
	}
	if cap(p.notes) > 1024 {
		p.notes = nil
	} else {
		p.notes = p.notes[:0]
	}
	p.mu.Unlock()
	planPool.Put(p)
}

// slicePool provides pooling for temporary slices used in reflection operations
type slicePool struct {
	pools map[int]*sync.Pool
	mu    sync.RWMutex
}

var anySlicePool = &slicePool{
	pools: make(map[int]*sync.Pool),
}

// getSlice returns a slice with the requested capacity from the pool
func (sp *slicePool) getSlice(size int) []any {
	// Round up to nearest power of 2 for better pooling
	poolSize := 1
	for poolSize < size {
		poolSize <<= 1
	}

	sp.mu.RLock()
	pool, ok := sp.pools[poolSize]
	sp.mu.RUnlock()

	if !ok {
		sp.mu.Lock()
		pool, ok = sp.pools[poolSize]
		if !ok {
			pool = &sync.Pool{
				New: func() any {
					return make([]any, 0, poolSize)
				},
			}
			sp.pools[poolSize] = pool
		}
		sp.mu.Unlock()
	}

	s := pool.Get().([]any)
	return s[:0]
}

// putSlice returns a slice to the pool
func (sp *slicePool) putSlice(s []any) {
	if cap(s) == 0 {
		return
	}

	// Find the pool size
	poolSize := 1
	for poolSize < cap(s) {
		poolSize <<= 1
	}
	if poolSize != cap(s) {
		// Not a power of 2, don't pool
		return
	}

	// Clear the slice
	for i := range s {
		s[i] = nil
	}

	sp.mu.RLock()
	pool, ok := sp.pools[poolSize]
	sp.mu.RUnlock()

	if ok {
		pool.Put(s[:0])
	}
}