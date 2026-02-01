package postgres

import (
	"context"
	"database/sql"
	"fmt"
)

// tx wraps a *sql.Tx and buffers mutations until commit.
type tx struct {
	sqlTx *sql.Tx
	muts  []*Mutation
}

// newTx creates a new transaction wrapper.
func newTx(sqlTx *sql.Tx) *tx {
	return &tx{
		sqlTx: sqlTx,
		muts:  make([]*Mutation, 0, 8),
	}
}

// BufferWrite appends mutations to the transaction buffer.
// They will be executed on Commit().
func (t *tx) BufferWrite(muts []*Mutation) error {
	if len(muts) == 0 {
		return nil
	}
	t.muts = append(t.muts, muts...)
	return nil
}

// Commit executes all buffered mutations within the transaction and commits.
func (t *tx) Commit(ctx context.Context) error {
	if t.sqlTx == nil {
		return fmt.Errorf("postgres commit: transaction is nil")
	}

	// Execute all buffered mutations
	for i, mut := range t.muts {
		if mut == nil || mut.SQL == "" {
			continue
		}
		if _, err := t.sqlTx.ExecContext(ctx, mut.SQL, mut.Args...); err != nil {
			// Try to rollback on error
			_ = t.sqlTx.Rollback()
			return fmt.Errorf("postgres commit mutation %d: %w", i, err)
		}
	}

	// Commit the transaction
	if err := t.sqlTx.Commit(); err != nil {
		return fmt.Errorf("postgres commit: %w", err)
	}

	return nil
}

// Rollback aborts the transaction and clears buffered mutations.
func (t *tx) Rollback(ctx context.Context) error {
	if t.sqlTx == nil {
		return nil
	}

	err := t.sqlTx.Rollback()
	t.muts = nil
	return err
}
