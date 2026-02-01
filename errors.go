package commitplan

import "errors"

// Sentinel errors used across the package for control flow.
var (
    ErrTxUnsupported = errors.New("commitplan: tx unsupported")
    ErrNonRetryable  = errors.New("commitplan: non-retryable")
)

