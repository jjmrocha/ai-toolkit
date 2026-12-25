package llm

import (
	"slices"
	"strconv"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestToORMessages(t *testing.T) {
	tests := []struct {
		name     string
		input    []Message
		expected []orMessage
	}{
		{
			name:     "system message",
			input:    []Message{SystemMessage{Content: "Be brief"}},
			expected: []orMessage{{Role: "system", Content: "Be brief"}},
		},
		{
			name:     "user message",
			input:    []Message{UserMessage{Content: "Hi"}},
			expected: []orMessage{{Role: "user", Content: "Hi"}},
		},
		{
			name:     "tool message",
			input:    []Message{ToolMessage{ToolCallID: "call_1", Content: "sunny"}},
			expected: []orMessage{{Role: "tool", Content: "sunny", ToolCallID: "call_1"}},
		},
		{
			name:     "assistant message without tool calls",
			input:    []Message{AssistantMessage{Content: "done"}},
			expected: []orMessage{{Role: "assistant", Content: "done"}},
		},
		{
			name: "assistant message with tool calls serializes arguments as a JSON string",
			input: []Message{AssistantMessage{ToolCalls: []ToolCall{
				{ID: "call_1", Name: "get_weather", Arguments: map[string]any{"city": "Lisbon"}},
			}}},
			expected: []orMessage{{
				Role: "assistant",
				ToolCalls: []orToolCall{{
					ID:       "call_1",
					Type:     "function",
					Function: orToolCallFunction{Name: "get_weather", Arguments: `{"city":"Lisbon"}`},
				}},
			}},
		},
		{
			name: "preserves order across multiple messages",
			input: []Message{
				SystemMessage{Content: "Be brief"},
				UserMessage{Content: "Hi"},
			},
			expected: []orMessage{
				{Role: "system", Content: "Be brief"},
				{Role: "user", Content: "Hi"},
			},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			// given
			input := tc.input
			// when
			result, err := toORMessages(input)
			// then
			require.NoError(t, err)
			assert.Equal(t, tc.expected, result)
		})
	}

	t.Run("empty input yields no messages", func(t *testing.T) {
		// when
		result, err := toORMessages(nil)
		// then
		require.NoError(t, err)
		assert.Empty(t, result)
	})

	t.Run("maps pointer messages like their value forms", func(t *testing.T) {
		// given
		messages := []Message{
			&SystemMessage{Content: "Be brief"},
			&UserMessage{Content: "Hi"},
			&AssistantMessage{Content: "Hello"},
			&ToolMessage{ToolCallID: "call_1", Content: "sunny"},
		}
		// when
		result, err := toORMessages(messages)
		// then
		require.NoError(t, err)
		expected := []orMessage{
			{Role: "system", Content: "Be brief"},
			{Role: "user", Content: "Hi"},
			{Role: "assistant", Content: "Hello"},
			{Role: "tool", Content: "sunny", ToolCallID: "call_1"},
		}
		assert.Equal(t, expected, result)
	})

	t.Run("sends a tool call without arguments as an empty object", func(t *testing.T) {
		// given
		messages := []Message{AssistantMessage{ToolCalls: []ToolCall{{ID: "call_1", Name: "current_date"}}}}
		// when
		result, err := toORMessages(messages)
		// then
		require.NoError(t, err)
		expected := "{}"
		assert.Equal(t, expected, result[0].ToolCalls[0].Function.Arguments)
	})
}

func TestToORReasoning(t *testing.T) {
	t.Run("off disables reasoning explicitly", func(t *testing.T) {
		// when
		result := toORReasoning(EffortOff)
		// then
		require.NotNil(t, result)
		require.NotNil(t, result.Enabled)
		assert.False(t, *result.Enabled)
		assert.Empty(t, result.Effort)
	})

	tests := []struct {
		name     string
		input    Effort
		expected string
	}{
		{name: "low maps to minimal, which OpenRouter moves to the model's lowest level", input: EffortLow, expected: "minimal"},
		{name: "medium maps to the medium effort", input: EffortMedium, expected: "medium"},
		{name: "max maps to max, which OpenRouter moves to the model's highest level", input: EffortMax, expected: "max"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			// when
			result := toORReasoning(tc.input)
			// then
			assert.Equal(t, &orReasoning{Effort: tc.expected}, result)
		})
	}
}

func TestToORTools(t *testing.T) {
	t.Run("nil tools yields nil", func(t *testing.T) {
		// when
		result := toORTools(nil)
		// then
		assert.Nil(t, result)
	})

	t.Run("empty tools yields nil", func(t *testing.T) {
		// when
		result := toORTools([]Tool{})
		// then
		assert.Nil(t, result)
	})

	t.Run("maps a tool onto an OpenAI function definition", func(t *testing.T) {
		// given
		schema := map[string]any{"type": "object"}
		tools := []Tool{{Name: "get_weather", Description: "Get the weather", Schema: schema}}
		// when
		result := toORTools(tools)
		// then
		expected := []orTool{{
			Type:     "function",
			Function: orToolFunction{Name: "get_weather", Description: "Get the weather", Parameters: schema},
		}}
		assert.Equal(t, expected, result)
	})

	t.Run("maps every tool in order", func(t *testing.T) {
		// given
		tools := []Tool{{Name: "a"}, {Name: "b"}}
		// when
		result := toORTools(tools)
		// then
		require.Len(t, result, 2)
		assert.Equal(t, "a", result[0].Function.Name)
		assert.Equal(t, "b", result[1].Function.Name)
	})
}

func TestFromORToAssistantMessage(t *testing.T) {
	t.Run("maps content and usage stats", func(t *testing.T) {
		// given
		stream := &orStream{usage: orUsage{
			PromptTokens:        10,
			CompletionTokens:    5,
			TotalTokens:         15,
			PromptTokensDetails: orPromptTokensDetails{CachedTokens: 6, CacheWriteTokens: 3},
		}}
		stream.content.WriteString("Hello there")
		expected := Stats{PromptTokens: 10, OutputTokens: 5, TotalTokens: 15, CacheReadTokens: 6, CacheWriteTokens: 3}
		// when
		result, err := fromORToAssistantMessage(stream)
		// then
		require.NoError(t, err)
		assert.Equal(t, "Hello there", result.Content)
		assert.Equal(t, expected, result.Stats)
	})

	t.Run("maps the finish reason", func(t *testing.T) {
		// given
		stream := &orStream{finishReason: "length"}
		// when
		result, err := fromORToAssistantMessage(stream)
		// then
		require.NoError(t, err)
		assert.Equal(t, "length", result.StopReason)
	})

	t.Run("decodes tool call arguments from a JSON string", func(t *testing.T) {
		// given
		stream := &orStream{toolCalls: []orToolCall{{
			ID:       "call_1",
			Function: orToolCallFunction{Name: "get_weather", Arguments: `{"city":"Lisbon"}`},
		}}}
		// when
		result, err := fromORToAssistantMessage(stream)
		// then
		require.NoError(t, err)
		expected := ToolCall{ID: "call_1", Name: "get_weather", Arguments: map[string]any{"city": "Lisbon"}}
		assert.Equal(t, expected, result.ToolCalls[0])
	})

	t.Run("leaves arguments nil when the tool call has none", func(t *testing.T) {
		// given
		stream := &orStream{toolCalls: []orToolCall{{
			ID:       "call_1",
			Function: orToolCallFunction{Name: "ping", Arguments: ""},
		}}}
		// when
		result, err := fromORToAssistantMessage(stream)
		// then
		require.NoError(t, err)
		assert.Nil(t, result.ToolCalls[0].Arguments)
	})

	t.Run("returns an error when tool call arguments are malformed", func(t *testing.T) {
		// given
		stream := &orStream{toolCalls: []orToolCall{{
			ID:       "call_1",
			Function: orToolCallFunction{Name: "get_weather", Arguments: "{not json"},
		}}}
		// when
		result, err := fromORToAssistantMessage(stream)
		// then
		assert.Nil(t, result)
		assert.ErrorContains(t, err, "decoding tool call arguments")
	})
}

func TestFromORToModelInfo(t *testing.T) {
	models := []orModel{
		{ID: "anthropic/claude-3", ContextLength: 200000},
		{ID: "openai/gpt-4o", ContextLength: 128000},
	}

	t.Run("maps the matching model", func(t *testing.T) {
		// when
		result, err := fromORToModelInfo(models, "openai/gpt-4o")
		// then
		require.NoError(t, err)
		assert.Equal(t, &ModelInfo{Provider: ProviderOpenRouter, Name: "openai/gpt-4o", ContextSize: 128000, Capabilities: Capabilities{Efforts: []Effort{EffortOff}}}, result)
	})

	t.Run("maps tools, reasoning and image input", func(t *testing.T) {
		// given
		expected := Capabilities{Tools: true, Efforts: []Effort{EffortOff, EffortLow, EffortMedium, EffortMax}, Images: true}
		capable := []orModel{{
			ID:                  "moonshotai/kimi-k3",
			ContextLength:       1048576,
			SupportedParameters: []string{"max_tokens", "reasoning", "tools"},
			Architecture:        orArchitecture{InputModalities: []string{"text", "image", "video"}},
			Reasoning:           orModelReasoning{SupportedEfforts: []string{"high", "medium", "low", "none"}},
		}}
		// when
		result, err := fromORToModelInfo(capable, "moonshotai/kimi-k3")
		// then
		require.NoError(t, err)
		assert.Equal(t, expected, result.Capabilities)
	})

	effortCases := []struct {
		name      string
		reasoning orModelReasoning
		expected  []Effort
	}{
		{name: "lists off and max when the model offers no levels", expected: []Effort{EffortOff, EffortMax}},
		{name: "lists only max for one level when reasoning is mandatory", reasoning: orModelReasoning{SupportedEfforts: []string{"high"}, Mandatory: true}, expected: []Effort{EffortMax}},
		{name: "lists off and max for one level besides none", reasoning: orModelReasoning{SupportedEfforts: []string{"high", "none"}}, expected: []Effort{EffortOff, EffortMax}},
		{name: "lists off, low and max for two levels besides none", reasoning: orModelReasoning{SupportedEfforts: []string{"high", "low", "none"}}, expected: []Effort{EffortOff, EffortLow, EffortMax}},
		{name: "lists low and max for two levels without none", reasoning: orModelReasoning{SupportedEfforts: []string{"max", "low"}, Mandatory: true}, expected: []Effort{EffortLow, EffortMax}},
		{name: "lists low, medium and max for three or more levels when reasoning is mandatory", reasoning: orModelReasoning{SupportedEfforts: []string{"max", "xhigh", "high", "medium", "low"}, Mandatory: true}, expected: []Effort{EffortLow, EffortMedium, EffortMax}},
	}

	for _, tc := range effortCases {
		t.Run(tc.name, func(t *testing.T) {
			// given
			listed := []orModel{{ID: "z-ai/glm-5.4", ContextLength: 200000, SupportedParameters: []string{"reasoning"}, Reasoning: tc.reasoning}}
			// when
			result, err := fromORToModelInfo(listed, "z-ai/glm-5.4")
			// then
			require.NoError(t, err)
			assert.Equal(t, tc.expected, result.Capabilities.Efforts)
		})
	}

	t.Run("reports whether the model must reason", func(t *testing.T) {
		for _, expected := range []bool{true, false} {
			t.Run(strconv.FormatBool(expected), func(t *testing.T) {
				// given
				listed := []orModel{{ID: "thinkingmachines/inkling-2-small", ContextLength: 1048576, Reasoning: orModelReasoning{Mandatory: expected}}}
				// when
				result, err := fromORToModelInfo(listed, "thinkingmachines/inkling-2-small")
				// then
				require.NoError(t, err)
				assert.Equal(t, expected, !slices.Contains(result.Capabilities.Efforts, EffortOff))
			})
		}
	})

	t.Run("reports no capabilities when the model lists none", func(t *testing.T) {
		// given
		expected := Capabilities{Efforts: []Effort{EffortOff}}
		plain := []orModel{{
			ID:                  "some/text-model",
			ContextLength:       8192,
			SupportedParameters: []string{"max_tokens", "temperature"},
			Architecture:        orArchitecture{InputModalities: []string{"text"}},
		}}
		// when
		result, err := fromORToModelInfo(plain, "some/text-model")
		// then
		require.NoError(t, err)
		assert.Equal(t, expected, result.Capabilities)
	})

	t.Run("returns ErrModelNotFound when the id is absent", func(t *testing.T) {
		// when
		result, err := fromORToModelInfo(models, "missing/model")
		// then
		assert.Nil(t, result)
		assert.ErrorIs(t, err, ErrModelNotFound)
	})

	t.Run("returns ErrModelNotFound for an empty list", func(t *testing.T) {
		// when
		result, err := fromORToModelInfo(nil, "openai/gpt-4o")
		// then
		assert.Nil(t, result)
		assert.ErrorIs(t, err, ErrModelNotFound)
	})

	t.Run("returns ErrMissingContextLength when the context length is zero", func(t *testing.T) {
		// given
		zero := []orModel{{ID: "openai/gpt-4o", ContextLength: 0}}
		// when
		result, err := fromORToModelInfo(zero, "openai/gpt-4o")
		// then
		assert.Nil(t, result)
		assert.ErrorIs(t, err, ErrMissingContextLength)
	})
}
