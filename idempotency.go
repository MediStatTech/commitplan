package commitplan

import "context"

// IdempotencyKey uniquely identifies a plan application attempt.
type IdempotencyKey string

// IdempotencyProvider tracks seen/successfully-applied keys.
type IdempotencyProvider interface {
    Seen(ctx context.Context, key IdempotencyKey) (bool, error)
    Mark(ctx context.Context, key IdempotencyKey) error
}

