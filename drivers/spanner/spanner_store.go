package spanner

import (
    "context"
    "fmt"
    "strconv"
    cp "github.com/MediStatTech/commitplan"
    "cloud.google.com/go/spanner"
)

type SpannerStore struct {
    key int
    c  *spanner.Client
}

func NewSpannerStore(key int, c *spanner.Client) *SpannerStore { return &SpannerStore{key: key, c: c} }
func (s *SpannerStore) ID() string                              { return strconv.Itoa(s.key) }

func (s *SpannerStore) Apply(ctx context.Context, muts []*spanner.Mutation) error {
    if len(muts) == 0 { return nil }
    if s.c == nil {
        return fmt.Errorf("spanner apply: %w", cp.ErrNonRetryable)
    }
    _, err := s.c.Apply(ctx, muts)
    return err
}

func (s *SpannerStore) BeginTx(ctx context.Context) (cp.Tx[*spanner.Mutation], error) {
    if s.c == nil {
        return nil, cp.ErrTxUnsupported
    }
    return newTx(s.c), nil
}
