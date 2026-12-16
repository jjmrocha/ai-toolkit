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

func TestReasoningEfforts(t *testing.T) {
	cases := []struct {
		name      string
		reasoning bool
		required  bool
		expected  []Effort
	}{
		{name: "a model that cannot reason has only off", expected: []Effort{EffortOff}},
		{name: "a model that can reason has every effort", reasoning: true, expected: []Effort{EffortOff, EffortLow, EffortMedium, EffortMax}},
		{name: "a model that must reason has no off", reasoning: true, required: true, expected: []Effort{EffortLow, EffortMedium, EffortMax}},
		{name: "required reasoning wins when reasoning is not reported", required: true, expected: []Effort{EffortLow, EffortMedium, EffortMax}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			// when
			result := reasoningEfforts(tc.reasoning, tc.required)
			// then
			assert.Equal(t, tc.expected, result)
		})
	}
}
