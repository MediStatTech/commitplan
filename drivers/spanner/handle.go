package spanner

import (
    cp "github.com/MediStatTech/commitplan"
    "cloud.google.com/go/spanner"
)

// HandleSpanner is a typed alias for an ID-based handle for Spanner mutations.
// Prefer int-keyed handle for iota-friendly usage.
type HandleSpanner = cp.KeyHandle[*spanner.Mutation]

// HandleByID constructs a Spanner handle bound to a store ID.
func HandleByID(id string) cp.IDHandle[*spanner.Mutation] { return cp.HandleByID[*spanner.Mutation](id) }

// HandleFor constructs a Spanner handle for a given store instance.
func HandleFor(s *SpannerStore) cp.IDHandle[*spanner.Mutation] { return cp.HandleByID[*spanner.Mutation](s.ID()) }

// HandleByKey constructs a Spanner handle bound to an integer store key.
// Plan.SetKeyResolver must be set to map this key to the registered store ID.
func HandleByKey(key int) HandleSpanner { return cp.HandleByKey[*spanner.Mutation](key) }
