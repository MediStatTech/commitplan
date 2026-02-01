package commitplan

import (
    "context"
    "time"
)

// Logger is a minimal logging interface.
type Logger interface {
    Errorf(string, ...any)
    Warnf(string, ...any)
    Infof(string, ...any)
}

// HookContext carries context for observability hooks.
type HookContext struct {
    StoreID  string
    Phase    string // "prewrite" | "postwrite" | "finalize" | "apply" | "applytx"
    Count    int
    Duration time.Duration
    Err      error
}

// Hooks define optional callbacks for lifecycle events.
type Hooks struct {
    OnStart  func(ctx context.Context, hc HookContext)
    OnFinish func(ctx context.Context, hc HookContext)
}

// noopLogger is used when no logger is provided.
type noopLogger struct{}

func (noopLogger) Errorf(string, ...any) {}
func (noopLogger) Warnf(string, ...any)  {}
func (noopLogger) Infof(string, ...any)  {}

