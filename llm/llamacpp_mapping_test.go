package llm

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestToLlamaCppMessages(t *testing.T) {
	expected := []llamaCppMessage{
		{Role: "system", Content: "You are concise."},
		{Role: "user", Content: "What is the capital of Portugal?"},
		{
			Role: "assistant",
			ToolCalls: []llamaCppToolCall{
				{ID: "call_1", Type: "function", Function: llamaCppToolCallFunction{Name: "get_weather", Arguments: `{"city":"Lisbon"}`}},
			},
		},
		{Role: "tool", Content: "18C, sunny", ToolCallID: "call_1"},
		{Role: "assistant", Content: "Lisbon, and it is sunny."},
	}
	toolCalls := []ToolCall{{ID: "call_1", Name: "get_weather", Arguments: map[string]any{"city": "Lisbon"}}}

	cases := []struct {
		name     string
		messages []Message
	}{
		{
			name: "maps each message to its role, in order",
			messages: []Message{
				SystemMessage{Content: "You are concise."},
				UserMessage{Content: "What is the capital of Portugal?"},
				AssistantMessage{ToolCalls: toolCalls},
				ToolMessage{ToolCallID: "call_1", ToolName: "get_weather", Content: "18C, sunny"},
				AssistantMessage{Content: "Lisbon, and it is sunny."},
			},
		},
		{
			name: "maps pointer messages like their value forms",
			messages: []Message{
				&SystemMessage{Content: "You are concise."},
				&UserMessage{Content: "What is the capital of Portugal?"},
				&AssistantMessage{ToolCalls: toolCalls},
				&ToolMessage{ToolCallID: "call_1", ToolName: "get_weather", Content: "18C, sunny"},
				&AssistantMessage{Content: "Lisbon, and it is sunny."},
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			// when
			result, err := toLlamaCppMessages(tc.messages)
			// then
			require.NoError(t, err)
			assert.Equal(t, expected, result)
		})
	}

	t.Run("empty input yields an empty list, not nil", func(t *testing.T) {
		// when
		result, err := toLlamaCppMessages(nil)
		// then
		require.NoError(t, err)
		assert.NotNil(t, result)
		assert.Empty(t, result)
	})
}

func TestToLlamaCppTools(t *testing.T) {
	t.Run("no tools yields nil", func(t *testing.T) {
		// when
		result := toLlamaCppTools([]Tool{})
		// then
		assert.Nil(t, result)
	})

	t.Run("maps every tool onto a function definition, in order", func(t *testing.T) {
		// given
		schema := map[string]any{"type": "object", "properties": map[string]any{"city": map[string]any{"type": "string"}}}
		tools := []Tool{
			{Name: "get_weather", Description: "Get the weather for a city", Schema: schema},
			{Name: "get_time", Description: "Get the current time"},
		}
		expected := []llamaCppTool{
			{Type: "function", Function: llamaCppToolFunction{Name: "get_weather", Description: "Get the weather for a city", Parameters: schema}},
			{Type: "function", Function: llamaCppToolFunction{Name: "get_time", Description: "Get the current time"}},
		}
		// when
		result := toLlamaCppTools(tools)
		// then
		assert.Equal(t, expected, result)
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

func TestFromLlamaCppToModelInfo(t *testing.T) {
	cases := []struct {
		name     string
		resp     llamaCppPropsResponse
		expected Capabilities
	}{
		{
			name: "reports reasoning that can be turned off for a template with a switch and no levels",
			resp: llamaCppPropsResponse{
				ChatTemplate:     "{%- set enable_thinking = enable_thinking | default(false) -%}",
				ChatTemplateCaps: llamaCppChatTemplateCaps{SupportsTools: true},
				Modalities:       llamaCppModalities{Vision: true},
			},
			expected: Capabilities{Tools: true, Reasoning: true, Images: true},
		},
		{
			name: "reports reasoning that can be turned off for a template with a none level",
			resp: llamaCppPropsResponse{
				ChatTemplate: "{{- 'Thinking effort level: ' ~ effort_map[reasoning_effort] -}}",
				ChatTemplateCaps: llamaCppChatTemplateCaps{
					SupportsTools:         true,
					ReasoningEffortLevels: []string{"none", "minimal", "low", "medium", "high", "max"},
				},
			},
			expected: Capabilities{Tools: true, Reasoning: true},
		},
		{
			name: "reports required reasoning for a template with levels, no none level and no switch",
			resp: llamaCppPropsResponse{
				ChatTemplate:     "{{- 'Reasoning: ' + reasoning_effort -}}",
				ChatTemplateCaps: llamaCppChatTemplateCaps{ReasoningEffortLevels: []string{"low", "medium", "high"}},
			},
			expected: Capabilities{Reasoning: true, ReasoningRequired: true},
		},
		{
			name: "reports reasoning that can be turned off when the switch comes with levels",
			resp: llamaCppPropsResponse{
				ChatTemplate:     "{%- if enable_thinking -%}{{- reasoning_effort -}}{%- endif -%}",
				ChatTemplateCaps: llamaCppChatTemplateCaps{ReasoningEffortLevels: []string{"low", "high"}},
			},
			expected: Capabilities{Reasoning: true},
		},
		{
			name:     "reports no capabilities when the server lists none",
			resp:     llamaCppPropsResponse{ChatTemplate: "{{- messages[0].content -}}"},
			expected: Capabilities{},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			// given
			tc.resp.DefaultGenerationSettings.ContextSize = 16384
			// when
			result, err := fromLlamaCppToModelInfo(tc.resp, "inkling-2-mini")
			// then
			require.NoError(t, err)
			assert.Equal(t, tc.expected, result.Capabilities)
		})
	}
}
