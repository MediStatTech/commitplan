package commitplan

import "context"

// Phase represents when an effect should run relative to store writes.
type Phase int

const (
    // PreWrite runs before any store Apply/Commit.
    PreWrite Phase = iota
    // PostWrite runs after all store writes succeed.
    PostWrite
    // Finalize always runs (best-effort), even if previous steps failed.
    Finalize
)

// Effect runs at a specific Phase with a named operation.
// Implementations keep their own typed payloads.
type Effect interface {
    Phase() Phase
    Run(ctx context.Context) error
    Name() string
}

// effect is an internal helper implementing Effect.
type effect struct {
    name  string
    phase Phase
    fn    func(ctx context.Context) error
}

func (e effect) Phase() Phase                       { return e.phase }
func (e effect) Run(ctx context.Context) error      { return e.fn(ctx) }
func (e effect) Name() string                       { return e.name }

// NewEffect creates a simple Effect from a function.
func NewEffect(name string, phase Phase, fn func(ctx context.Context) error) Effect {
    return effect{name: name, phase: phase, fn: fn}
}

