package llm

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestCapabilitiesEfforts(t *testing.T) {
	tests := []struct {
		name         string
		capabilities Capabilities
		expected     []Effort
	}{
		{name: "a model that cannot reason has only off", capabilities: Capabilities{}, expected: []Effort{EffortOff}},
		{name: "a model that can reason has every effort", capabilities: Capabilities{Reasoning: true}, expected: []Effort{EffortOff, EffortLow, EffortMedium, EffortMax}},
		{name: "a model that must reason has no off", capabilities: Capabilities{Reasoning: true, ReasoningRequired: true}, expected: []Effort{EffortLow, EffortMedium, EffortMax}},
		{name: "required reasoning wins when reasoning is not reported", capabilities: Capabilities{ReasoningRequired: true}, expected: []Effort{EffortLow, EffortMedium, EffortMax}},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			// when
			result := tc.capabilities.Efforts()
			// then
			assert.Equal(t, tc.expected, result)
		})
	}
}
