package commitplan

// Handle is a typed helper that appends mutations for a given store.
// Create via HandleFor(store) and use Handle.Add(p, muts...).
type Handle[M any] struct{ store Store[M] }

// HandleFor constructs a typed handle for a specific store.
func HandleFor[M any](store Store[M]) Handle[M] { return Handle[M]{store: store} }

// Add appends mutations to the plan for the handle's store.
func (h Handle[M]) Add(p PlanLike, muts ...M) { BucketFor[M](p.Base(), h.store).Add(muts...) }

// AddFn returns a friendly function that appends mutations for a specific store
// into the given plan using type-safe buckets under the hood.
func AddFn[M any](store Store[M]) func(p PlanLike, muts ...M) {
    return func(p PlanLike, muts ...M) { BucketFor[M](p.Base(), store).Add(muts...) }
}

// BucketFn returns a helper to get a typed bucket for a specific store.
func BucketFn[M any](store Store[M]) func(p PlanLike) *Bucket[M] {
    return func(p PlanLike) *Bucket[M] { return BucketFor[M](p.Base(), store) }
}

// IDHandle is a typed helper that appends mutations by store ID (no store instance).
// Useful for store-agnostic plans; the Facade registry routes by ID at apply time.
type IDHandle[M any] struct{ storeID string }

// HandleByID constructs a typed handle bound to a store ID.
func HandleByID[M any](storeID string) IDHandle[M] { return IDHandle[M]{storeID: storeID} }

// Add appends mutations to the plan for the handle's store ID.
func (h IDHandle[M]) Add(p PlanLike, muts ...M) { BucketByID[M](p.Base(), h.storeID).Add(muts...) }

// KeyHandle is a typed helper that appends mutations by integer store key.
// Requires a key resolver to be set on the plan via Plan.SetKeyResolver.
type KeyHandle[M any] struct{ key int }

// HandleByKey constructs a key-based handle.
func HandleByKey[M any](key int) KeyHandle[M] { return KeyHandle[M]{key: key} }

// Add appends mutations by resolving the integer key to a store ID via the
// global resolver configured at committer construction time.
func (h KeyHandle[M]) Add(p PlanLike, muts ...M) {
    id := resolveKey(h.key)
    BucketByID[M](p.Base(), id).Add(muts...)
}
