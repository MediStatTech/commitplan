package postgres

import (
	cp "github.com/MediStatTech/commitplan"
)

// HandlePostgres is a typed alias for an int-keyed handle for Postgres mutations.
// Use this with iota-style store keys for convenience.
type HandlePostgres = cp.KeyHandle[*Mutation]

// HandleByID constructs a Postgres handle bound to a store ID string.
func HandleByID(id string) cp.IDHandle[*Mutation] {
	return cp.HandleByID[*Mutation](id)
}

// HandleFor constructs a Postgres handle for a given store instance.
func HandleFor(s *PostgresStore) cp.IDHandle[*Mutation] {
	return cp.HandleByID[*Mutation](s.ID())
}

// HandleByKey constructs a Postgres handle bound to an integer store key.
// This is the recommended approach for type-safe, store-agnostic plans.
func HandleByKey(key int) HandlePostgres {
	return cp.HandleByKey[*Mutation](key)
}
