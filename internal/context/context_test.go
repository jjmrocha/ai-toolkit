package context

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestWithDefaultTimeout(t *testing.T) {
	t.Run("bounds a context that carries no deadline", func(t *testing.T) {
		// given
		ctx := t.Context()
		// when
		result, cancel := WithDefaultTimeout(ctx, time.Minute)
		defer cancel()
		// then
		deadline, ok := result.Deadline()
		require.True(t, ok)
		assert.WithinDuration(t, time.Now().Add(time.Minute), deadline, time.Second)
	})

	t.Run("leaves a shorter deadline alone", func(t *testing.T) {
		// given
		ctx, stop := context.WithTimeout(t.Context(), time.Second)
		defer stop()
		expected, _ := ctx.Deadline()
		// when
		result, cancel := WithDefaultTimeout(ctx, time.Minute)
		defer cancel()
		// then
		deadline, ok := result.Deadline()
		require.True(t, ok)
		assert.Equal(t, expected, deadline)
	})

	t.Run("leaves a longer deadline alone", func(t *testing.T) {
		// given
		ctx, stop := context.WithTimeout(t.Context(), time.Hour)
		defer stop()
		expected, _ := ctx.Deadline()
		// when
		result, cancel := WithDefaultTimeout(ctx, time.Minute)
		defer cancel()
		// then
		deadline, ok := result.Deadline()
		require.True(t, ok)
		assert.Equal(t, expected, deadline)
	})

	t.Run("cancels a context it bounded", func(t *testing.T) {
		// given
		result, cancel := WithDefaultTimeout(t.Context(), time.Minute)
		// when
		cancel()
		// then
		assert.ErrorIs(t, result.Err(), context.Canceled)
	})

	t.Run("does not cancel a context it left alone", func(t *testing.T) {
		// given
		ctx, stop := context.WithTimeout(t.Context(), time.Minute)
		defer stop()
		result, cancel := WithDefaultTimeout(ctx, time.Second)
		// when
		cancel()
		// then
		assert.NoError(t, result.Err())
	})
}
