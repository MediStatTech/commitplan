package spanner

import (
    "context"
    "cloud.google.com/go/spanner"
)

type tx struct {
    c    *spanner.Client
    muts []*spanner.Mutation
}

func newTx(c *spanner.Client) *tx { return &tx{c: c, muts: make([]*spanner.Mutation, 0, 4)} }

func (t *tx) BufferWrite(muts []*spanner.Mutation) error {
    if len(muts) == 0 { return nil }
    t.muts = append(t.muts, muts...)
    return nil
}

func (t *tx) Commit(ctx context.Context) error {
    muts := t.muts
    if len(muts) == 0 { return nil }
    // Run a read-write transaction applying buffered mutations.
    _, err := t.c.ReadWriteTransaction(ctx, func(ctx context.Context, txn *spanner.ReadWriteTransaction) error {
        return txn.BufferWrite(muts)
    })
    return err
}

func (t *tx) Rollback(ctx context.Context) error { //nolint:revive
    // No explicit rollback in Cloud Spanner client; dropping buffered muts is enough.
    t.muts = nil
    return nil
}

