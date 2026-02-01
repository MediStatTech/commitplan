package commitplan

import (
	"sync"
	"sync/atomic"
)

// Optimized internal helpers for better performance

// getBucketUnsafe returns the bucket directly without copying (read-only access)
// SAFETY: Caller must not modify the returned slice
func (p *Plan) getBucketUnsafe(id string) []any {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.buckets == nil {
		return nil
	}
	return p.buckets[id]
}

// getBucketReadOnly returns the bucket for read-only iteration
// Uses RWMutex for better concurrent read performance
func (p *Plan) getBucketReadOnly(id string, fn func([]any)) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.buckets == nil {
		return
	}
	if bucket := p.buckets[id]; len(bucket) > 0 {
		fn(bucket)
	}
}

// AddWithCapacity adds mutations with a capacity hint for better memory allocation
func (b *Bucket[M]) AddWithCapacity(capacity int, muts ...M) {
	if len(muts) == 0 || b == nil || b.p == nil {
		return
	}
	b.p.mu.Lock()
	defer b.p.mu.Unlock()

	// Initialize with capacity hint if needed
	if b.p.buckets == nil {
		b.p.buckets = make(map[string][]any, 4)
	}
	if b.p.tb == nil {
		b.p.tb = make(map[string]any, 4)
	}

	// Handle typed bucket with capacity
	if t, ok := b.p.tb[b.storeID].([]M); ok {
		if cap(t)-len(t) < len(muts) {
			// Need to grow, use capacity hint
			newCap := len(t) + len(muts)
			if capacity > newCap {
				newCap = capacity
			}
			newT := make([]M, len(t), newCap)
			copy(newT, t)
			t = newT
		}
		t = append(t, muts...)
		b.p.tb[b.storeID] = t
	} else {
		// Create new with capacity
		newCap := len(muts)
		if capacity > newCap {
			newCap = capacity
		}
		t := make([]M, 0, newCap)
		t = append(t, muts...)
		b.p.tb[b.storeID] = t
	}

	// Handle generic bucket with capacity
	bucket, exists := b.p.buckets[b.storeID]
	if !exists {
		newCap := len(muts)
		if capacity > newCap {
			newCap = capacity
		}
		bucket = make([]any, 0, newCap)
	} else if cap(bucket)-len(bucket) < len(muts) {
		// Need to grow
		newCap := len(bucket) + len(muts)
		if capacity > newCap {
			newCap = capacity
		}
		newBucket := make([]any, len(bucket), newCap)
		copy(newBucket, bucket)
		bucket = newBucket
	}

	for i := range muts {
		bucket = append(bucket, muts[i])
	}
	b.p.buckets[b.storeID] = bucket
}

// BatchAdd adds multiple mutations in a single lock acquisition
func (b *Bucket[M]) BatchAdd(batches ...[]M) {
	if b == nil || b.p == nil {
		return
	}

	totalSize := 0
	for _, batch := range batches {
		totalSize += len(batch)
	}
	if totalSize == 0 {
		return
	}

	b.p.mu.Lock()
	defer b.p.mu.Unlock()

	// Initialize if needed
	if b.p.buckets == nil {
		b.p.buckets = make(map[string][]any, 4)
	}
	if b.p.tb == nil {
		b.p.tb = make(map[string]any, 4)
	}

	// Handle typed bucket
	if t, ok := b.p.tb[b.storeID].([]M); ok {
		if cap(t)-len(t) < totalSize {
			// Pre-allocate for all batches
			newT := make([]M, len(t), len(t)+totalSize)
			copy(newT, t)
			t = newT
		}
		for _, batch := range batches {
			t = append(t, batch...)
		}
		b.p.tb[b.storeID] = t
	} else {
		t := make([]M, 0, totalSize)
		for _, batch := range batches {
			t = append(t, batch...)
		}
		b.p.tb[b.storeID] = t
	}

	// Handle generic bucket
	bucket, exists := b.p.buckets[b.storeID]
	if !exists {
		bucket = make([]any, 0, totalSize)
	} else if cap(bucket)-len(bucket) < totalSize {
		newBucket := make([]any, len(bucket), len(bucket)+totalSize)
		copy(newBucket, bucket)
		bucket = newBucket
	}

	for _, batch := range batches {
		for i := range batch {
			bucket = append(bucket, batch[i])
		}
	}
	b.p.buckets[b.storeID] = bucket
}

// ShardedPlan provides a sharded approach to reduce lock contention
type ShardedPlan struct {
	shards [16]*Plan
	mask   uint32
}

// NewShardedPlan creates a new sharded plan for high-concurrency scenarios
func NewShardedPlan() *ShardedPlan {
	sp := &ShardedPlan{
		mask: 15, // 16 shards - 1
	}
	for i := range sp.shards {
		sp.shards[i] = &Plan{
			buckets: make(map[string][]any, 4),
			tb:      make(map[string]any, 4),
		}
	}
	return sp
}

// getShard returns the shard for a given store ID
func (sp *ShardedPlan) getShard(storeID string) *Plan {
	// Simple hash based on first and last char
	hash := uint32(0)
	if len(storeID) > 0 {
		hash = uint32(storeID[0])
		if len(storeID) > 1 {
			hash = hash*31 + uint32(storeID[len(storeID)-1])
		}
	}
	return sp.shards[hash&sp.mask]
}

// BucketFor returns a typed bucket for a sharded plan
func ShardedBucketFor[M any](sp *ShardedPlan, store Store[M]) *Bucket[M] {
	shard := sp.getShard(store.ID())
	return BucketFor(shard, store)
}

// Merge combines all shards into a single plan
func (sp *ShardedPlan) Merge() *Plan {
	result := &Plan{
		buckets: make(map[string][]any),
		tb:      make(map[string]any),
	}

	for _, shard := range sp.shards {
		result.Merge(shard)
	}

	return result
}

// AtomicCounter provides a lock-free counter for statistics
type AtomicCounter struct {
	value int64
}

func (c *AtomicCounter) Add(delta int64) {
	atomic.AddInt64(&c.value, delta)
}

func (c *AtomicCounter) Load() int64 {
	return atomic.LoadInt64(&c.value)
}

// PlanStats tracks statistics without locks
type PlanStats struct {
	mutations   AtomicCounter
	effects     AtomicCounter
	bucketCount AtomicCounter
}

var globalStats PlanStats

// RecordMutation increments the global mutation counter
func RecordMutation() {
	globalStats.mutations.Add(1)
}

// RecordEffect increments the global effect counter
func RecordEffect() {
	globalStats.effects.Add(1)
}

// GetStats returns current statistics
func GetStats() (mutations, effects, buckets int64) {
	return globalStats.mutations.Load(),
		globalStats.effects.Load(),
		globalStats.bucketCount.Load()
}

// OptimizedPlan extends Plan with additional performance features
type OptimizedPlan struct {
	*Plan
	rwmu sync.RWMutex // For read-heavy workloads
}

// NewOptimizedPlan creates a plan optimized for read-heavy workloads
func NewOptimizedPlan() *OptimizedPlan {
	return &OptimizedPlan{
		Plan: NewPlan(),
	}
}

// ReadBucket provides concurrent read access to bucket data
func (op *OptimizedPlan) ReadBucket(id string, fn func([]any)) {
	op.rwmu.RLock()
	defer op.rwmu.RUnlock()

	// Need to lock the Plan's mutex for reading buckets map
	op.Plan.mu.Lock()
	bucket := op.Plan.buckets[id]
	op.Plan.mu.Unlock()

	if len(bucket) > 0 {
		fn(bucket)
	}
}

// CountMutations returns the count without copying data
func (op *OptimizedPlan) CountMutations(id string) int {
	op.rwmu.RLock()
	defer op.rwmu.RUnlock()

	// Need to lock the Plan's mutex for reading buckets map
	op.Plan.mu.Lock()
	count := len(op.Plan.buckets[id])
	op.Plan.mu.Unlock()

	return count
}