package context

import (
	"context"
	"time"
)

// WithDefaultTimeout adds timeout to ctx only when ctx has no deadline. A ctx
// with a deadline is returned unchanged. Call the returned [context.CancelFunc]
// in both cases.
func WithDefaultTimeout(ctx context.Context, timeout time.Duration) (context.Context, context.CancelFunc) {
	if _, ok := ctx.Deadline(); ok {
		return ctx, func() {}
	}

	return context.WithTimeout(ctx, timeout)
}
