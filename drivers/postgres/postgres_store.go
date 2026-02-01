package postgres

import (
	"context"
	"database/sql"
	"fmt"
	"strconv"

	cp "github.com/MediStatTech/commitplan"
)

// DB is a minimal interface for database operations.
// Satisfied by *sql.DB, *sql.Conn, or *sqlx.DB.
type DB interface {
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
	BeginTx(ctx context.Context, opts *sql.TxOptions) (*sql.Tx, error)
}

// PostgresStore adapts a PostgreSQL connection to commitplan.Store[*Mutation].
type PostgresStore struct {
	key int
	db  DB
}

// NewPostgresStore creates a new PostgreSQL store.
// key is used as the store identifier (useful for multiple databases).
func NewPostgresStore(key int, db DB) *PostgresStore {
	return &PostgresStore{
		key: key,
		db:  db,
	}
}

// ID returns the store identifier as a string.
func (s *PostgresStore) ID() string {
	return strconv.Itoa(s.key)
}

// Apply executes all mutations sequentially in non-transactional mode.
// Use ApplyTx on the Facade for transactional execution.
func (s *PostgresStore) Apply(ctx context.Context, muts []*Mutation) error {
	if len(muts) == 0 {
		return nil
	}
	if s.db == nil {
		return fmt.Errorf("postgres apply: %w", cp.ErrNonRetryable)
	}

	for i, mut := range muts {
		if mut == nil || mut.SQL == "" {
			continue
		}
		if _, err := s.db.ExecContext(ctx, mut.SQL, mut.Args...); err != nil {
			return fmt.Errorf("postgres apply mutation %d: %w", i, err)
		}
	}

	return nil
}

// BeginTx starts a new transaction for this store.
func (s *PostgresStore) BeginTx(ctx context.Context) (cp.Tx[*Mutation], error) {
	if s.db == nil {
		return nil, cp.ErrTxUnsupported
	}

	sqlTx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, fmt.Errorf("postgres begin tx: %w", err)
	}

	return newTx(sqlTx), nil
}
