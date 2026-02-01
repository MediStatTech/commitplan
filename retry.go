package commitplan

import (
    "errors"
    "time"
)

// RetryPolicy controls backoff between attempts. Return (d, true) to retry after d,
// or (_, false) to stop. Implementations should return false for ErrNonRetryable.
type RetryPolicy interface {
    NextBackoff(attempt int, err error) (time.Duration, bool)
}

// defaultRetry retries up to 3 total attempts (0,1,2) with zero backoff.
// It stops on ErrNonRetryable.
type defaultRetry struct{}

func (defaultRetry) NextBackoff(attempt int, err error) (time.Duration, bool) {
    if errors.Is(err, ErrNonRetryable) { return 0, false }
    if attempt >= 2 { return 0, false }
    return 0, true
}
