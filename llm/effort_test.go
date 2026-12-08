package llm

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestEffortValidate(t *testing.T) {
	validCases := []Effort{"", EffortOff, EffortLow, EffortMedium, EffortMax}

	for _, effort := range validCases {
		t.Run("accepts "+string(effort), func(t *testing.T) {
			// when
			err := effort.Validate()
			// then
			assert.NoError(t, err)
		})
	}

	t.Run("rejects an unknown level", func(t *testing.T) {
		// given
		effort := Effort("ultra")
		// when
		err := effort.Validate()
		// then
		assert.ErrorIs(t, err, ErrInvalidEffort)
	})
}
