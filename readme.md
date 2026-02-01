# commitplan: Generic, multi-DB, strongly-typed Unit of Work

commitplan is a generic, vendor-neutral Unit of Work library for Go (1.22+). It supports multiple stores, typed mutations via generics, optional per-store transactions, composable effects (outbox/notes), observability hooks, and optional idempotency and retries.

## Core ideas

- Strong typing using generics: `Store[M]`, `Tx[M]`, typed `Bucket[M]`.
- Zero reflection in library code: typed adapters only (fast path).
- Multiple stores in a single plan.
- Effects with well-defined phases: PreWrite, PostWrite, Finalize.
- Apply (non-tx) and ApplyTx (per-store tx where supported).
- Observability hooks for metrics/logs.
- Optional idempotency key and retry policy.

## Quick start

```go
import (
    "github.com/MediStatTech/commitplan"
    "github.com/MediStatTech/commitplan/drivers/postgres"
)

// Define store keys
const (
    StoreUsers int = iota
    StoreOrders
)

// Setup database connections
usersDB, _ := sql.Open("postgres", "postgres://localhost/users_db")
ordersDB, _ := sql.Open("postgres", "postgres://localhost/orders_db")

// Create stores
usersStore := postgres.NewPostgresStore(StoreUsers, usersDB)
ordersStore := postgres.NewPostgresStore(StoreOrders, ordersDB)

// Create committer
committer := commitplan.NewCommitter(
    commitplan.WithLogger(logger),
    commitplan.WithStoreTyped(StoreUsers, usersStore),
    commitplan.WithStoreTyped(StoreOrders, ordersStore),
    commitplan.WithParallelism(8),
    commitplan.WithDrainAfterApply(),
)

// Create plan and add mutations
plan := &commitplan.Plan{}

userHandle := postgres.HandleByKey(StoreUsers)
orderHandle := postgres.HandleByKey(StoreOrders)

userHandle.Add(plan, postgres.NewMutation(`INSERT INTO users (name) VALUES ($1)`, "John"))
orderHandle.Add(plan, postgres.NewMutation(`INSERT INTO orders (user_id, amount) VALUES ($1, $2)`, 1, 99.99))

// Apply with transaction and idempotency
if err := committer.ApplyTx(ctx, plan, commitplan.WithIdempotencyKey("session-42")); err != nil {
    logger.Errorf("commitplan apply failed: %v", err)
}
```

See `effects/outbox` and `effects/notes` for simple effect helpers.

## Migration guide (from old API)

1. Register stores via `WithStoreTyped` and construct the committer with `NewCommitterOpts`.
2. Replace getters with typed buckets via `BucketByID` or friendly plan helpers.
3. Collect notes on the plan (typed) and wire `noten.WithNotes(...)` to the committer.
4. Apply with `Apply` or `ApplyTx`.

## Observability & retries

Provide `Hooks` to measure phases `{prewrite, postwrite, finalize, apply, applytx}` and a `RetryPolicy` to control backoff. Use `ErrNonRetryable` to prevent retries.

## Drivers

- **PostgreSQL** adapter in `drivers/postgres`: `Store[*postgres.Mutation]` with full transaction support.
- **Spanner** adapter in `drivers/spanner`: `Store[*spanner.Mutation]` + buffered Tx.
- **Memory** adapter in `drivers/memory`: great for tests, with optional Tx support.

See `drivers/postgres/README.md` for detailed PostgreSQL usage and patterns.

## Notes and Outbox adapters

You can implement typed adapters for notes/outbox by conforming to small interfaces:

```go
// notes adapter
type MyNote struct { Body string }
type MyNotes struct{}
func (MyNotes) BatchCreate(ctx context.Context, notes []MyNote) error { /* ... */ return nil }
p.AddEffects(notes.NewNotesEffectT[MyNote](MyNotes{}, []MyNote{...}))

// outbox adapter
type MyEvent struct{ Name string }
type MyOutbox struct{}
func (MyOutbox) Enqueue(ctx context.Context, events []MyEvent) error { /* ... */ return nil }
p.AddEffects(outbox.NewOutboxEffectT[MyEvent](MyOutbox{}, []MyEvent{...}))
```

## License

MIT (see repository license).
