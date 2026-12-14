package llm

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestToLlamaCppMessages(t *testing.T) {
	expected := []llamaCppMessage{
		{Role: "system", Content: "You are concise."},
		{Role: "user", Content: "What is the capital of Portugal?"},
		{Role: "assistant", Content: "Lisbon."},
	}

	cases := []struct {
		name     string
		messages []Message
	}{
		{
			name: "maps each message to its role, in order",
			messages: []Message{
				SystemMessage{Content: "You are concise."},
				UserMessage{Content: "What is the capital of Portugal?"},
				AssistantMessage{Content: "Lisbon."},
			},
		},
		{
			name: "maps pointer messages like their value forms",
			messages: []Message{
				&SystemMessage{Content: "You are concise."},
				&UserMessage{Content: "What is the capital of Portugal?"},
				&AssistantMessage{Content: "Lisbon."},
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			// when
			result := toLlamaCppMessages(tc.messages)
			// then
			assert.Equal(t, expected, result)
		})
	}

	t.Run("empty input yields an empty list, not nil", func(t *testing.T) {
		// when
		result := toLlamaCppMessages(nil)
		// then
		assert.NotNil(t, result)
		assert.Empty(t, result)
	})
}

func TestToLlamaCppReasoningEffort(t *testing.T) {
	cases := []struct {
		effort   Effort
		expected string
	}{
		{effort: EffortOff, expected: "none"},
		{effort: EffortLow, expected: "low"},
		{effort: EffortMedium, expected: "medium"},
		{effort: EffortMax, expected: "high"},
	}

	for _, tc := range cases {
		t.Run(string(tc.effort), func(t *testing.T) {
			// when
			result := toLlamaCppReasoningEffort(tc.effort)
			// then
			assert.Equal(t, tc.expected, result)
		})
	}
}
