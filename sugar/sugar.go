package sugar

import cp "github.com/MediStatTech/commitplan"

// AddFn returns a friendly function that appends mutations for a specific store
// into the given plan using type-safe buckets under the hood.
// Example:
//   AddTender := sugar.AddFn(tenderStore)
//   AddTender(plan, mut1, mut2)
func AddFn[M any](store cp.Store[M]) func(p cp.PlanLike, muts ...M) {
    return func(p cp.PlanLike, muts ...M) { cp.BucketFor[M](p.Base(), store).Add(muts...) }
}

// BucketFn returns a helper to get a typed bucket for a specific store.
func BucketFn[M any](store cp.Store[M]) func(p cp.PlanLike) *cp.Bucket[M] {
    return func(p cp.PlanLike) *cp.Bucket[M] { return cp.BucketFor[M](p.Base(), store) }
}
