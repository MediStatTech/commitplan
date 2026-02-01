package commitplan

import (
    "context"
    "errors"
    "fmt"
    "time"
    "sync"
)

// Options configure the Facade.
type Options struct {
    Log    Logger
    Hooks  Hooks
    Idem   IdempotencyProvider
    Notes  NotesApplier // optional notes applier invoked after store writes
    // internal: typed registration fns
    regFns []func(*registry) error
    // performance/config
    Par      int  // max parallel stores; 0 defaults to number of stores
    Drain    bool // drain buckets after successful Apply/ApplyTx
    DrainEff bool // drain effects after successful Apply/ApplyTx
}

// Option is a functional option to build Options fluently.
type Option func(*Options)

// NewCommitter constructs a Facade (committer) from functional options.
// Friendly, canonical constructor.
func NewCommitter(opts ...Option) *Facade {
    var o Options
    for _, fn := range opts { fn(&o) }
    return New(o)
}

// NewComitter is a typo-tolerant alias kept for convenience.
func NewComitter(opts ...Option) *Facade { return NewCommitter(opts...) }

// NewCommitterOpts is kept for backward compatibility.
// Deprecated: use NewCommitter(opts...).
func NewCommitterOpts(opts ...Option) *Facade { return NewCommitter(opts...) }

// WithLogger sets the logger on Options.
func WithLogger(l Logger) Option { return func(o *Options) { o.Log = l } }

// WithHooks sets hooks on Options.
func WithHooks(h Hooks) Option { return func(o *Options) { o.Hooks = h } }

// WithIdempotency sets the idempotency provider on Options.
func WithIdempotency(i IdempotencyProvider) Option { return func(o *Options) { o.Idem = i } }

// (no Options-level retry configuration; use Apply option WithRetryPolicy)

// WithNotesApplier sets the notes applier on Options.
func WithNotesApplier(n NotesApplier) Option { return func(o *Options) { o.Notes = n } }

// WithUnkeyedStore appends a store (unordered) to Options.Stores (deprecated).
// WithUnkeyedStore is a no-op kept for source compatibility. Use WithStoreTyped.
func WithUnkeyedStore(store any) Option { return func(o *Options) { _ = store } }

// WithStore registers a store under an int key in Options.StoresByKey (preferred).
// WithStore is a no-op kept for source compatibility. Use WithStoreTyped.
func WithStore(key int, store any) Option { return func(o *Options) { _, _ = key, store } }

// WithStoreKey is kept for backward compatibility; prefer WithStore.
func WithStoreKey(key int, store any) Option { return WithStore(key, store) }

// WithStoreTyped registers a typed store under an int key (zero-reflection path).
func WithStoreTyped[M any](key int, s Store[M]) Option {
    return func(o *Options) { o.regFns = append(o.regFns, func(r *registry) error { return addTypedWithKey[M](r, key, s) }) }
}

// WithParallelism bounds per-store concurrency. 0 means "number of stores".
func WithParallelism(n int) Option { return func(o *Options) { o.Par = n } }

// WithDrainAfterApply drains buckets after successful Apply/ApplyTx to reduce allocations.
func WithDrainAfterApply() Option { return func(o *Options) { o.Drain = true } }

// WithDrainEffectsAfterApply drains effects slices after successful Apply/ApplyTx.
func WithDrainEffectsAfterApply() Option { return func(o *Options) { o.DrainEff = true } }

// Facade orchestrates applying plans across multiple stores with effects.
type Facade struct {
    log   Logger
    hooks Hooks
    idem  IdempotencyProvider

    reg   *registry
    notes NotesApplier
    // perf/config
    par      int
    drain    bool
    drainEff bool
}

// New constructs a Facade with a registry built from Options.Stores.
func New(o Options) *Facade {
    f := &Facade{
        log:   o.Log,
        hooks: o.Hooks,
        idem:  o.Idem,
        // retry removed; no-op
        reg:   newRegistry(),
        notes: o.Notes,
        par:   o.Par,
        drain: o.Drain,
        drainEff: o.DrainEff,
    }
    if f.log == nil {
        f.log = noopLogger{}
    }
    // no retry setup
    // Typed registration first (preferred)
    if len(o.regFns) > 0 {
        for _, fn := range o.regFns {
            if err := fn(f.reg); err != nil {
                panic(fmt.Sprintf("commitplan: invalid typed store: %v", err))
            }
        }
        // Set global resolver based on explicit typed keys
        setGlobalKeyResolver(func(k int) string { return f.reg.idForKey(k) })
    }
    // legacy registration removed
    return f
}

// NewFromOptions constructs a Facade from a fully-built Options struct.
// Prefer NewCommitter(opts...). Kept for advanced use cases/tests.
func NewFromOptions(o Options) *Facade { return New(o) }

// legacy helpers removed

type applyConfig struct {
    key   IdempotencyKey
    retry RetryPolicy
}

// ApplyOption customizes apply behavior.
type ApplyOption func(*applyConfig)

func WithIdempotencyKey(k IdempotencyKey) ApplyOption { return func(c *applyConfig) { c.key = k } }
func WithRetryPolicy(r RetryPolicy) ApplyOption        { return func(c *applyConfig) { c.retry = r } }

// runEffects executes effects for a phase with hooks.
func (f *Facade) runEffects(ctx context.Context, phase Phase, p *Plan) error {
    var name string
    switch phase {
    case PreWrite:
        name = "prewrite"
    case PostWrite:
        name = "postwrite"
    default:
        name = "finalize"
    }
    effs := p.getEffects(phase)
    if len(effs) == 0 {
        return nil
    }
    if f.hooks.OnStart != nil {
        f.hooks.OnStart(ctx, HookContext{Phase: name, Count: len(effs)})
    }
    start := time.Now()
    var runErr error
    for _, e := range effs {
        if err := e.Run(ctx); err != nil {
            runErr = fmt.Errorf("effect %s failed: %w", e.Name(), err)
            break
        }
    }
    if f.hooks.OnFinish != nil {
        f.hooks.OnFinish(ctx, HookContext{Phase: name, Count: len(effs), Duration: time.Since(start), Err: runErr})
    }
    return runErr
}

// applyWithRetry applies mutations for a store using the provided retry policy.
// If policy is nil, a default policy is used. Honors context cancellation and
// stops on ErrNonRetryable.
func (f *Facade) applyWithRetry(ctx context.Context, a adapter, p *Plan, policy RetryPolicy) error {
    if policy == nil {
        policy = defaultRetry{}
    }
    attempt := 0
    for {
        if err := a.Apply(ctx, p); err != nil {
            if errors.Is(err, ErrNonRetryable) {
                return err
            }
            backoff, again := policy.NextBackoff(attempt, err)
            if !again {
                return err
            }
            if backoff > 0 {
                t := time.NewTimer(backoff)
                select {
                case <-ctx.Done():
                    t.Stop()
                    return ctx.Err()
                case <-t.C:
                }
            } else {
                select {
                case <-ctx.Done():
                    return ctx.Err()
                default:
                }
            }
            attempt++
            continue
        }
        return nil
    }
}

// Apply performs non-transactional per-store apply with retries.
// Order:
// 1) PreWrite effects
// 2) Per-store Apply (with retries)
// 3) PostWrite effects
// 4) Finalize effects (always)
// 5) Idempotency mark success if configured
func (f *Facade) Apply(ctx context.Context, p PlanLike, opts ...ApplyOption) error {
    pb := p.Base()
    var cfg applyConfig
    // no retry
    for _, o := range opts {
        o(&cfg)
    }
    // no retry

    if f.idem != nil && cfg.key != "" {
        seen, err := f.idem.Seen(ctx, cfg.key)
        if err != nil {
            return fmt.Errorf("idempotency seen: %w", err)
        }
        if seen {
            return nil
        }
    }

    if err := f.runEffects(ctx, PreWrite, pb); err != nil {
        // Finalize always runs.
        _ = f.runEffects(ctx, Finalize, pb)
        return err
    }

    // Apply per store in parallel (bounded by number of stores)
    type res struct{ id string; err error; dur time.Duration; count int }
    results := make(chan res, len(f.reg.order))
    var wg sync.WaitGroup
    par := f.par
    if par <= 0 || par > len(f.reg.order) { par = len(f.reg.order) }
    sem := make(chan struct{}, par)
    policy := cfg.retry
    for _, id := range f.reg.order {
        a := f.reg.stores[id]
        cnt := a.Count(pb)
        if cnt == 0 { continue }
        wg.Add(1)
        go func(id string, a adapter, cnt int) {
            defer wg.Done()
            sem <- struct{}{}
            defer func(){ <-sem }()
            if f.hooks.OnStart != nil {
                f.hooks.OnStart(ctx, HookContext{StoreID: id, Phase: "apply", Count: cnt})
            }
            start := time.Now()
            err := f.applyWithRetry(ctx, a, pb, policy)
            d := time.Since(start)
            if f.hooks.OnFinish != nil {
                f.hooks.OnFinish(ctx, HookContext{StoreID: id, Phase: "apply", Count: cnt, Duration: d, Err: err})
            }
            results <- res{id: id, err: err, dur: d, count: cnt}
        }(id, a, cnt)
    }
    wg.Wait()
    close(results)
    for r := range results {
        if r.err != nil {
            _ = f.runEffects(ctx, Finalize, pb)
            return r.err
        }
    }

    // Notes applier between writes and postwrite effects
    if f.notes != nil {
        if notes := pb.getNotes(); len(notes) > 0 {
            if err := f.notes(ctx, notes); err != nil {
                _ = f.runEffects(ctx, Finalize, pb)
                return fmt.Errorf("notes apply failed: %w", err)
            }
        }
    }

    if err := f.runEffects(ctx, PostWrite, pb); err != nil {
        _ = f.runEffects(ctx, Finalize, pb)
        return err
    }

    // Mark idempotency
    if f.idem != nil && cfg.key != "" {
        if err := f.idem.Mark(ctx, cfg.key); err != nil {
            _ = f.runEffects(ctx, Finalize, pb)
            return fmt.Errorf("idempotency mark: %w", err)
        }
    }

    // Finalize last.
    if err := f.runEffects(ctx, Finalize, pb); err != nil { return err }
    if f.drain { pb.drainBuckets() }
    if f.drainEff { pb.drainEffects() }
    return nil
}

// ApplyTx orchestrates per-store transactions where supported.
// 1) Begin tx for stores that support it; others fall back to non-tx Apply
// 2) BufferWrite per store
// 3) Commit tx stores
// 4) PostWrite effects
// 5) Finalize effects
func (f *Facade) ApplyTx(ctx context.Context, p PlanLike, opts ...ApplyOption) error {
    pb := p.Base()
    var cfg applyConfig
    // no retry
    for _, o := range opts {
        o(&cfg)
    }
    // no retry

    if f.idem != nil && cfg.key != "" {
        seen, err := f.idem.Seen(ctx, cfg.key)
        if err != nil {
            return fmt.Errorf("idempotency seen: %w", err)
        }
        if seen {
            return nil
        }
    }

    if err := f.runEffects(ctx, PreWrite, pb); err != nil {
        _ = f.runEffects(ctx, Finalize, pb)
        return err
    }

    policy := cfg.retry
    type txEntry struct {
        id string
        a  adapter
        tx txGeneric
    }
    txs := make([]txEntry, 0, len(f.reg.stores))

    // Phase 1: Begin (parallel, bounded)
    var wgBegin sync.WaitGroup
    beginErr := make(chan error, len(f.reg.order))
    parTx := f.par; if parTx <= 0 || parTx > len(f.reg.order) { parTx = len(f.reg.order) }
    semBegin := make(chan struct{}, parTx)
    var mxBegin sync.Mutex
    for _, id := range f.reg.order {
        a := f.reg.stores[id]
        if a.Count(pb) == 0 { continue }
        wgBegin.Add(1)
        go func(id string, a adapter) {
            defer wgBegin.Done()
            semBegin <- struct{}{}; defer func(){ <-semBegin }()
            tx, err := a.BeginTx(ctx)
            if err != nil {
                if errors.Is(err, ErrTxUnsupported) { mxBegin.Lock(); txs = append(txs, txEntry{id: id, a: a}); mxBegin.Unlock(); return }
                beginErr <- fmt.Errorf("store %s begin tx: %w", id, err); return
            }
            mxBegin.Lock(); txs = append(txs, txEntry{id: id, a: a, tx: tx}); mxBegin.Unlock()
        }(id, a)
    }
    wgBegin.Wait()
    close(beginErr)
    for err := range beginErr { _ = f.runEffects(ctx, Finalize, pb); return err }

    // Phase 2: Buffer or Apply for non-tx (parallel, bounded)
    var wgBuf sync.WaitGroup
    errsBuf := make(chan error, len(txs))
    semBuf := make(chan struct{}, parTx)
    for _, e := range txs {
        cnt := e.a.Count(pb)
        if cnt == 0 { continue }
        wgBuf.Add(1)
        go func(e txEntry, cnt int) {
            defer wgBuf.Done()
            semBuf <- struct{}{}; defer func(){ <-semBuf }()
            if f.hooks.OnStart != nil { f.hooks.OnStart(ctx, HookContext{StoreID: e.id, Phase: "applytx", Count: cnt}) }
            start := time.Now()
            var err error
            if e.tx == nil || !e.tx.Valid() {
                err = f.applyWithRetry(ctx, e.a, pb, policy)
            } else {
                if typed := pb.getTyped(e.id); typed != nil { err = e.tx.BufferWriteTyped(typed) } else { err = e.tx.BufferWriteFromAny(pb.getBucket(e.id)) }
            }
            if f.hooks.OnFinish != nil { f.hooks.OnFinish(ctx, HookContext{StoreID: e.id, Phase: "applytx", Count: cnt, Duration: time.Since(start), Err: err}) }
            if err != nil { errsBuf <- fmt.Errorf("store %s buffer/apply failed: %w", e.id, err) }
        }(e, cnt)
    }
    wgBuf.Wait()
    close(errsBuf)
    for err := range errsBuf { for _, t := range txs { if t.tx != nil && t.tx.Valid() { _ = t.tx.Rollback(ctx) } }; _ = f.runEffects(ctx, Finalize, pb); return err }

    // Phase 3: Commit tx stores (parallel, bounded)
    var wgCom sync.WaitGroup
    semCom := make(chan struct{}, parTx)
    errsCom := make(chan error, len(txs))
    for _, e := range txs {
        if e.tx == nil || !e.tx.Valid() { continue }
        wgCom.Add(1)
        go func(e txEntry) {
            defer wgCom.Done()
            semCom <- struct{}{}; defer func(){ <-semCom }()
            if err := e.tx.Commit(ctx); err != nil { errsCom <- fmt.Errorf("store %s commit failed: %w", e.id, err) }
        }(e)
    }
    wgCom.Wait()
    close(errsCom)
    for err := range errsCom { for _, t := range txs { if t.tx != nil && t.tx.Valid() { _ = t.tx.Rollback(ctx) } }; _ = f.runEffects(ctx, Finalize, pb); return err }

    // Notes applier between commits and postwrite effects
    if f.notes != nil {
        if notes := pb.getNotes(); len(notes) > 0 {
            if err := f.notes(ctx, notes); err != nil {
                _ = f.runEffects(ctx, Finalize, pb)
                return fmt.Errorf("notes apply failed: %w", err)
            }
        }
    }

    if err := f.runEffects(ctx, PostWrite, pb); err != nil {
        _ = f.runEffects(ctx, Finalize, pb)
        return err
    }

    if f.idem != nil && cfg.key != "" {
        if err := f.idem.Mark(ctx, cfg.key); err != nil {
            _ = f.runEffects(ctx, Finalize, pb)
            return fmt.Errorf("idempotency mark: %w", err)
        }
    }

    if err := f.runEffects(ctx, Finalize, pb); err != nil { return err }
    if f.drain { pb.drainBuckets() }
    if f.drainEff { pb.drainEffects() }
    return nil
}

// (reflection helpers removed; package is reflection-free in library code)

// Handle provides a typed convenience wrapper for adding mutations for a given store.
// Example:
//   h := f.Handle(store)
//   h.Add(plan, mut1, mut2)
// Note: Generic helpers for friendly adders are defined as package-level
// functions in helpers.go to avoid generic methods on types.
