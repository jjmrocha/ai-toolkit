package llm

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestEffortNormalize(t *testing.T) {
	for _, effort := range []Effort{EffortOff, EffortLow, EffortMedium, EffortMax} {
		t.Run("keeps "+string(effort), func(t *testing.T) {
			// when
			result, err := effort.Normalize()
			// then
			require.NoError(t, err)
			assert.Equal(t, effort, result)
		})
	}

	t.Run("turns an empty effort into off", func(t *testing.T) {
		// given
		effort := Effort("")
		// when
		result, err := effort.Normalize()
		// then
		require.NoError(t, err)
		assert.Equal(t, EffortOff, result)
	})

	t.Run("rejects an unknown level", func(t *testing.T) {
		// given
		effort := Effort("ultra")
		// when
		_, err := effort.Normalize()
		// then
		assert.ErrorIs(t, err, ErrInvalidEffort)
	})
}
