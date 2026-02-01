package commitplan

import "context"

// NotesApplier applies note items collected on a Plan between store writes and
// PostWrite effects. Return nil to ignore; return error to fail the apply.
// Items are untyped to allow driver-/app-specific schemas.
type NotesApplier func(ctx context.Context, notes []any) error

