package commitplan

import (
    "context"
    "fmt"
)

// RetryPolicy removed from hot path per optimization; kept types elsewhere if needed.

// adapter is a unified store adapter interface used by Facade.
type adapter interface {
    ID() string
    Count(p *Plan) int
    Apply(ctx context.Context, p *Plan) error
    BeginTx(ctx context.Context) (txGeneric, error)
}

// txGeneric is a unified transaction wrapper.
type txGeneric interface {
    BufferWriteFromAny(items []any) error
    BufferWriteTyped(items any) error
    Commit(ctx context.Context) error
    Rollback(ctx context.Context) error
    Valid() bool
}


// registry maps storeID to an adapter.
type registry struct {
    stores map[string]adapter
    order  []string
    keyToID map[int]string
}

func newRegistry() *registry { return &registry{stores: make(map[string]adapter), order: make([]string, 0, 4), keyToID: make(map[int]string)} }

// (untyped add paths removed; only typed registration is supported)

func (r *registry) idForKey(k int) string { return r.keyToID[k] }

// typed adapter avoids reflection on Apply/Tx paths.
type typedAdapter[M any] struct {
    id    string
    store Store[M]
}

func (a *typedAdapter[M]) ID() string { return a.id }
func (a *typedAdapter[M]) Count(p *Plan) int {
    if t := p.getTyped(a.id); t != nil {
        if muts, ok := t.([]M); ok { return len(muts) }
    }
    return len(p.getBucket(a.id))
}
func (a *typedAdapter[M]) Apply(ctx context.Context, p *Plan) error {
    if t := p.getTyped(a.id); t != nil {
        if muts, ok := t.([]M); ok {
            if len(muts) == 0 { return nil }
            return a.store.Apply(ctx, muts)
        }
    }
    items := p.getBucket(a.id)
    if len(items) == 0 { return nil }
    muts := make([]M, len(items))
    for i, it := range items {
        v, ok := it.(M); if !ok { return fmt.Errorf("store %s: wrong mutation type", a.id) }
        muts[i] = v
    }
    return a.store.Apply(ctx, muts)
}

type typedTx[M any] struct { tx Tx[M] }
func (t typedTx[M]) BufferWriteFromAny(items []any) error {
    muts := make([]M, len(items))
    for i, it := range items {
        v, ok := it.(M); if !ok { return fmt.Errorf("tx buffer: wrong mutation type") }
        muts[i] = v
    }
    return t.tx.BufferWrite(muts)
}
func (t typedTx[M]) BufferWriteTyped(items any) error {
    if items == nil { return nil }
    if muts, ok := items.([]M); ok { return t.tx.BufferWrite(muts) }
    return fmt.Errorf("tx buffer typed: wrong mutation slice type")
}
func (t typedTx[M]) Commit(ctx context.Context) error   { return t.tx.Commit(ctx) }
func (t typedTx[M]) Rollback(ctx context.Context) error { return t.tx.Rollback(ctx) }
func (t typedTx[M]) Valid() bool                        { return t.tx != nil }

func (a *typedAdapter[M]) BeginTx(ctx context.Context) (txGeneric, error) {
    tx, err := a.store.BeginTx(ctx)
    if err != nil { return nil, err }
    if tx == nil { return nil, ErrTxUnsupported }
    return typedTx[M]{tx: tx}, nil
}

// addTypedWithKey is a generic function (not method) to register a typed store.
func addTypedWithKey[M any](r *registry, k int, s Store[M]) error {
    id := s.ID()
    if _, dup := r.stores[id]; dup { return fmt.Errorf("duplicate store id: %s", id) }
    r.stores[id] = &typedAdapter[M]{id: id, store: s}
    r.order = append(r.order, id)
    r.keyToID[k] = id
    return nil
}
