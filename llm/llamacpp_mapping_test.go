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

	t.Run("sends a tool call without arguments as an empty object", func(t *testing.T) {
		// given
		messages := []Message{AssistantMessage{ToolCalls: []ToolCall{{ID: "call_1", Name: "current_date"}}}}
		// when
		result, err := toLlamaCppMessages(messages)
		// then
		require.NoError(t, err)
		expected := "{}"
		assert.Equal(t, expected, result[0].ToolCalls[0].Function.Arguments)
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
	qwenLevels := []string{"low", "high", "xhigh"}
	cases := []struct {
		name     string
		effort   Effort
		levels   []string
		expected string
	}{
		{name: "sends none for off", effort: EffortOff, levels: qwenLevels, expected: "none"},
		{name: "sends the lowest level for low", effort: EffortLow, levels: qwenLevels, expected: "low"},
		{name: "sends the middle level for medium", effort: EffortMedium, levels: qwenLevels, expected: "high"},
		{name: "sends the highest level for max", effort: EffortMax, levels: qwenLevels, expected: "xhigh"},
		{
			name:     "skips the none level when choosing by position",
			effort:   EffortLow,
			levels:   []string{"none", "minimal", "low", "medium", "high", "max"},
			expected: "minimal",
		},
		{
			name:     "takes the lower middle level for medium when the count is even",
			effort:   EffortMedium,
			levels:   []string{"none", "low", "medium", "high", "xhigh"},
			expected: "medium",
		},
		{name: "sends the lowest of two levels for medium", effort: EffortMedium, levels: []string{"low", "high"}, expected: "low"},
		{name: "sends no level when the template has none", effort: EffortMax, levels: nil, expected: ""},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			// when
			result := toLlamaCppReasoningEffort(tc.effort, tc.levels)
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
			name: "lists off and max for a template with a switch and no levels",
			resp: llamaCppPropsResponse{
				ChatTemplate:     "{%- set enable_thinking = enable_thinking | default(false) -%}",
				ChatTemplateCaps: llamaCppChatTemplateCaps{SupportsTools: true},
				Modalities:       llamaCppModalities{Vision: true},
			},
			expected: Capabilities{Tools: true, Efforts: []Effort{EffortOff, EffortMax}, Images: true},
		},
		{
			name: "lists every effort for a template with a none level and three or more other levels",
			resp: llamaCppPropsResponse{
				ChatTemplate: "{{- 'Thinking effort level: ' ~ effort_map[reasoning_effort] -}}",
				ChatTemplateCaps: llamaCppChatTemplateCaps{
					SupportsTools:         true,
					ReasoningEffortLevels: []string{"none", "minimal", "low", "medium", "high", "max"},
				},
			},
			expected: Capabilities{Tools: true, Efforts: []Effort{EffortOff, EffortLow, EffortMedium, EffortMax}},
		},
		{
			name: "lists no off for a template with levels, no none level and no switch",
			resp: llamaCppPropsResponse{
				ChatTemplate:     "{{- 'Reasoning: ' + reasoning_effort -}}",
				ChatTemplateCaps: llamaCppChatTemplateCaps{ReasoningEffortLevels: []string{"low", "medium", "high"}},
			},
			expected: Capabilities{Efforts: []Effort{EffortLow, EffortMedium, EffortMax}},
		},
		{
			name: "lists off, low and max for a template with a switch and two levels",
			resp: llamaCppPropsResponse{
				ChatTemplate:     "{%- if enable_thinking -%}{{- reasoning_effort -}}{%- endif -%}",
				ChatTemplateCaps: llamaCppChatTemplateCaps{ReasoningEffortLevels: []string{"low", "high"}},
			},
			expected: Capabilities{Efforts: []Effort{EffortOff, EffortLow, EffortMax}},
		},
		{
			name: "lists only max for a template with one level, no none level and no switch",
			resp: llamaCppPropsResponse{
				ChatTemplate:     "{{- 'Reasoning: ' + reasoning_effort -}}",
				ChatTemplateCaps: llamaCppChatTemplateCaps{ReasoningEffortLevels: []string{"high"}},
			},
			expected: Capabilities{Efforts: []Effort{EffortMax}},
		},
		{
			name: "lists off and max for a template whose only level is none",
			resp: llamaCppPropsResponse{
				ChatTemplate:     "{%- if reasoning_effort != 'none' -%}<think>{%- endif -%}",
				ChatTemplateCaps: llamaCppChatTemplateCaps{ReasoningEffortLevels: []string{"none"}},
			},
			expected: Capabilities{Efforts: []Effort{EffortOff, EffortMax}},
		},
		{
			name:     "lists only off when the template has no levels and no switch",
			resp:     llamaCppPropsResponse{ChatTemplate: "{{- messages[0].content -}}"},
			expected: Capabilities{Efforts: []Effort{EffortOff}},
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
