package memory

import (
    "context"
    cp "github.com/MediStatTech/commitplan"
    "sync"
)

// Store is an in-memory store useful for tests.
// M is the mutation type users want to buffer/apply.
type Store[M any] struct {
    id string

    mu     sync.Mutex
    applyF func(ctx context.Context, muts []M) error

    // tx support (optional)
    txSupported bool
}

func NewStore[M any](id string, applyF func(context.Context, []M) error) *Store[M] {
    return &Store[M]{id: id, applyF: applyF}
}

func (s *Store[M]) WithTxSupport() *Store[M] { s.txSupported = true; return s }

func (s *Store[M]) ID() string { return s.id }

func (s *Store[M]) Apply(ctx context.Context, muts []M) error {
    s.mu.Lock()
    defer s.mu.Unlock()
    if s.applyF != nil {
        return s.applyF(ctx, muts)
    }
    return nil
}

// Tx implements cp.Tx[M]. It buffers writes until Commit.
type Tx[M any] struct {
    parent *Store[M]
    muts   []M
    mu     sync.Mutex
}

func (t *Tx[M]) BufferWrite(muts []M) error {
    if len(muts) == 0 { return nil }
    t.mu.Lock(); defer t.mu.Unlock()
    t.muts = append(t.muts, muts...)
    return nil
}
func (t *Tx[M]) Commit(ctx context.Context) error {
    t.mu.Lock(); muts := append([]M(nil), t.muts...); t.mu.Unlock()
    return t.parent.Apply(ctx, muts)
}
func (t *Tx[M]) Rollback(ctx context.Context) error { //nolint:revive
    t.mu.Lock(); t.muts = nil; t.mu.Unlock(); return nil
}

func (s *Store[M]) BeginTx(ctx context.Context) (cp.Tx[M], error) { //nolint:revive
    if !s.txSupported {
        return nil, cp.ErrTxUnsupported
    }
    return &Tx[M]{parent: s, muts: make([]M, 0, 4)}, nil
}

