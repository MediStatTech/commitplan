package commitplan

import (
    "context"
    "sync"
)

// Store carries its mutation type M.
type Store[M any] interface {
    ID() string
    Apply(ctx context.Context, muts []M) error
    BeginTx(ctx context.Context) (Tx[M], error) // optional; return (nil, ErrTxUnsupported)
}

// Tx is a per-store transaction with the same mutation type.
type Tx[M any] interface {
    BufferWrite(muts []M) error
    Commit(ctx context.Context) error
    Rollback(ctx context.Context) error
}

// Plan holds per-store buckets and effects. It is concurrency-safe.
type Plan struct {
    mu      sync.Mutex
    buckets map[string][]any
    tb      map[string]any // typed buckets: concrete []M per store

    pre  []Effect
    post []Effect
    fin  []Effect

    notes []any
}

// PlanLike is a minimal interface exposing the underlying base plan pointer.
// Custom plan types can implement this to interoperate with commitplan helpers.
type PlanLike interface {
    Base() *Plan
}

// CommitPlan is a higher-level interface for plan operations.
// Custom plan types can implement this (often by embedding *Plan) to extend
// with domain-friendly helpers while remaining compatible with commitplan APIs.
type CommitPlan interface {
    PlanLike
    AddEffects(effects ...Effect)
    AddEffect(phase Phase, name string, fn func(ctx context.Context) error)
    Merge(plans ...CommitPlan) CommitPlan
    IsEmpty() bool
    Len() int
}

// Bucket is a typed handle to put mutations for a specific store.
type Bucket[M any] struct {
    p      *Plan
    storeID string
}

// BucketFor returns a typed bucket for a registered store.
// Note: Methods cannot have type parameters, so this is a generic function.
func BucketFor[M any](p *Plan, store Store[M]) *Bucket[M] {
    p.mu.Lock()
    if p.buckets == nil {
        p.buckets = make(map[string][]any, 4)
    }
    if _, ok := p.buckets[store.ID()]; !ok {
        p.buckets[store.ID()] = make([]any, 0, 4)
    }
    if p.tb == nil { p.tb = make(map[string]any, 4) }
    if _, ok := p.tb[store.ID()]; !ok {
        p.tb[store.ID()] = make([]M, 0, 4)
    }
    p.mu.Unlock()
    return &Bucket[M]{p: p, storeID: store.ID()}
}

// BucketByID returns a typed bucket for a store identified by its ID.
// Use this when you want plans to remain store-agnostic (no client refs),
// and coordinate routing via store IDs configured in the Facade.
func BucketByID[M any](p *Plan, storeID string) *Bucket[M] {
    p.mu.Lock()
    if p.buckets == nil {
        p.buckets = make(map[string][]any, 4)
    }
    if _, ok := p.buckets[storeID]; !ok {
        p.buckets[storeID] = make([]any, 0, 4)
    }
    if p.tb == nil { p.tb = make(map[string]any, 4) }
    if _, ok := p.tb[storeID]; !ok {
        p.tb[storeID] = make([]M, 0, 4)
    }
    p.mu.Unlock()
    return &Bucket[M]{p: p, storeID: storeID}
}

// (BucketByKey and SetKeyResolver removed; use ID or driver-specific int handles.)

// Add appends mutations into the bucket efficiently.
func (b *Bucket[M]) Add(muts ...M) {
    if len(muts) == 0 || b == nil || b.p == nil {
        return
    }
    b.p.mu.Lock()
    defer b.p.mu.Unlock()
    // append to typed bucket if present
    if b.p.tb != nil {
        if t, ok := b.p.tb[b.storeID].([]M); ok {
            t = append(t, muts...)
            b.p.tb[b.storeID] = t
        }
    }
    // also track in generic bucket for compatibility with untyped paths
    bucket := b.p.buckets[b.storeID]
    for i := range muts { bucket = append(bucket, muts[i]) }
    b.p.buckets[b.storeID] = bucket
}

// Merge appends all content from the provided plans into p in a concurrency-safe manner.
// It merges per-store buckets and effects by phase. Nil plans are ignored.
func (p *Plan) Merge(plans ...CommitPlan) CommitPlan {
    if len(plans) == 0 {
        return p
    }
    p.mu.Lock()
    if p.buckets == nil {
        p.buckets = make(map[string][]any, 4)
    }
    // Merge one by one to avoid deadlocks; lock source briefly during copy.
    for _, src := range plans {
        if src == nil {
            continue
        }
        bs := src.Base()
        bs.mu.Lock()
        // merge buckets
        for id, items := range bs.buckets {
            if len(items) == 0 {
                continue
            }
            dst := p.buckets[id]
            dst = append(dst, items...)
            p.buckets[id] = dst
        }
        // merge effects
        if len(bs.pre) > 0 {
            p.pre = append(p.pre, bs.pre...)
        }
        if len(bs.post) > 0 {
            p.post = append(p.post, bs.post...)
        }
        if len(bs.fin) > 0 {
            p.fin = append(p.fin, bs.fin...)
        }
        bs.mu.Unlock()
    }
    p.mu.Unlock()
    return p
}

// Base returns the underlying base plan pointer; satisfies PlanLike.
func (p *Plan) Base() *Plan { return p }

// IsEmpty returns true if no mutations or effects are present.
func (p *Plan) IsEmpty() bool {
    p.mu.Lock()
    defer p.mu.Unlock()
    if len(p.pre) > 0 || len(p.post) > 0 || len(p.fin) > 0 {
        return false
    }
    for _, v := range p.buckets {
        if len(v) > 0 {
            return false
        }
    }
    return true
}

// Len returns total mutations across all buckets + effect count.
func (p *Plan) Len() int {
    p.mu.Lock()
    defer p.mu.Unlock()
    n := len(p.pre) + len(p.post) + len(p.fin)
    for _, v := range p.buckets {
        n += len(v)
    }
    return n
}

// AddEffects appends effects to the plan in their respective phases.
func (p *Plan) AddEffects(effects ...Effect) {
    if len(effects) == 0 {
        return
    }
    p.mu.Lock()
    defer p.mu.Unlock()
    for _, e := range effects {
        if e == nil {
            continue
        }
        switch e.Phase() {
        case PreWrite:
            p.pre = append(p.pre, e)
        case PostWrite:
            p.post = append(p.post, e)
        default:
            p.fin = append(p.fin, e)
        }
    }
}

// AddEffect is a convenience wrapper for adding an inline effect.
func (p *Plan) AddEffect(phase Phase, name string, fn func(ctx context.Context) error) {
    p.AddEffects(NewEffect(name, phase, fn))
}

// AddNotes appends note items to be applied by a configured NotesApplier
// on the Facade during Apply/PostWrite. Items are untyped to allow
// driver-/app-specific schemas; use typed helpers in driver subpackages.
func (p *Plan) AddNotes(items ...any) {
    if len(items) == 0 {
        return
    }
    p.mu.Lock()
    p.notes = append(p.notes, items...)
    p.mu.Unlock()
}

// drainBuckets resets per-store buckets and notes to reduce allocations after
// a successful apply. Existing effects remain.
func (p *Plan) drainBuckets() {
    p.mu.Lock()
    for k, v := range p.buckets {
        if v != nil {
            p.buckets[k] = p.buckets[k][:0]
        }
    }
    if p.notes != nil { p.notes = p.notes[:0] }
    p.mu.Unlock()
}

// drainEffects clears effects slices.
func (p *Plan) drainEffects() {
    p.mu.Lock()
    if p.pre != nil { p.pre = p.pre[:0] }
    if p.post != nil { p.post = p.post[:0] }
    if p.fin != nil { p.fin = p.fin[:0] }
    p.mu.Unlock()
}

// internal helpers (used by registry/adapters)
func (p *Plan) getBucket(id string) []any {
    p.mu.Lock()
    defer p.mu.Unlock()
    if p.buckets == nil {
        return nil
    }
    // Return a copy to avoid data races on consumption paths.
    src := p.buckets[id]
    if len(src) == 0 {
        return nil
    }
    out := make([]any, len(src))
    copy(out, src)
    return out
}

func (p *Plan) getEffects(ph Phase) []Effect {
    p.mu.Lock()
    defer p.mu.Unlock()
    var src []Effect
    switch ph {
    case PreWrite:
        src = p.pre
    case PostWrite:
        src = p.post
    default:
        src = p.fin
    }
    if len(src) == 0 {
        return nil
    }
    out := make([]Effect, len(src))
    copy(out, src)
    return out
}

func (p *Plan) getNotes() []any {
    p.mu.Lock()
    defer p.mu.Unlock()
    if len(p.notes) == 0 {
        return nil
    }
    out := make([]any, len(p.notes))
    copy(out, p.notes)
    return out
}

// getTyped returns the typed bucket slice (as any) if present.
func (p *Plan) getTyped(id string) any {
    p.mu.Lock()
    defer p.mu.Unlock()
    if p.tb == nil { return nil }
    return p.tb[id]
}
