package llm

import (
	"encoding/json"
	"slices"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestToOllamaMessages(t *testing.T) {
	tests := []struct {
		name     string
		input    []Message
		expected []ollamaMessage
	}{
		{
			name:     "system message",
			input:    []Message{SystemMessage{Content: "Be brief"}},
			expected: []ollamaMessage{{Role: "system", Content: "Be brief"}},
		},
		{
			name:     "user message",
			input:    []Message{UserMessage{Content: "Hi"}},
			expected: []ollamaMessage{{Role: "user", Content: "Hi"}},
		},
		{
			name:     "tool message correlates by tool name, not call id",
			input:    []Message{ToolMessage{ToolCallID: "ignored", ToolName: "get_weather", Content: "sunny"}},
			expected: []ollamaMessage{{Role: "tool", Content: "sunny", ToolName: "get_weather"}},
		},
		{
			name: "assistant tool call keeps arguments as an object and drops the id",
			input: []Message{AssistantMessage{ToolCalls: []ToolCall{
				{ID: "call_1", Name: "get_weather", Arguments: map[string]any{"city": "Tokyo"}},
			}}},
			expected: []ollamaMessage{{
				Role: "assistant",
				ToolCalls: []ollamaToolCall{{
					Function: ollamaToolCallFunction{Name: "get_weather", Arguments: map[string]any{"city": "Tokyo"}},
				}},
			}},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			// when
			result := toOllamaMessages(tc.input)
			// then
			assert.Equal(t, tc.expected, result)
		})
	}

	t.Run("empty input yields no messages", func(t *testing.T) {
		// when
		result := toOllamaMessages(nil)
		// then
		assert.Empty(t, result)
	})

	t.Run("maps pointer messages like their value forms", func(t *testing.T) {
		// given
		messages := []Message{
			&SystemMessage{Content: "Be brief"},
			&UserMessage{Content: "Hi"},
			&AssistantMessage{Content: "Hello"},
			&ToolMessage{ToolName: "get_weather", Content: "sunny"},
		}
		// when
		result := toOllamaMessages(messages)
		// then
		expected := []ollamaMessage{
			{Role: "system", Content: "Be brief"},
			{Role: "user", Content: "Hi"},
			{Role: "assistant", Content: "Hello", ToolCalls: []ollamaToolCall{}},
			{Role: "tool", Content: "sunny", ToolName: "get_weather"},
		}
		assert.Equal(t, expected, result)
	})
}

func TestToOllamaThink(t *testing.T) {
	tests := []struct {
		name     string
		input    Effort
		expected any
	}{
		{name: "off disables thinking", input: EffortOff, expected: false},
		{name: "low maps to the low level", input: EffortLow, expected: "low"},
		{name: "medium maps to the medium level", input: EffortMedium, expected: "medium"},
		{name: "max maps to high, the strongest level Ollama accepts", input: EffortMax, expected: "high"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			// when
			result := toOllamaThink(tc.input)
			// then
			assert.Equal(t, tc.expected, result)
		})
	}
}

func TestToOllamaTools(t *testing.T) {
	t.Run("nil tools yields nil", func(t *testing.T) {
		// when
		result := toOllamaTools(nil)
		// then
		assert.Nil(t, result)
	})

	t.Run("maps a tool onto a function definition", func(t *testing.T) {
		// given
		schema := map[string]any{"type": "object"}
		tools := []Tool{{Name: "get_weather", Description: "Get the weather", Schema: schema}}
		// when
		result := toOllamaTools(tools)
		// then
		expected := []ollamaTool{{
			Type:     "function",
			Function: ollamaToolFunction{Name: "get_weather", Description: "Get the weather", Parameters: schema},
		}}
		assert.Equal(t, expected, result)
	})
}

func TestFromOllamaToAssistantMessage(t *testing.T) {
	t.Run("maps content and sums prompt and eval token counts", func(t *testing.T) {
		// given
		resp := ollamaChatResponse{
			Message:         ollamaResponseMessage{Content: "Hello there"},
			PromptEvalCount: 10,
			EvalCount:       5,
		}
		// when
		result := fromOllamaToAssistantMessage(resp)
		// then
		assert.Equal(t, "Hello there", result.Content)
		assert.Equal(t, Stats{PromptTokens: 10, OutputTokens: 5, TotalTokens: 15}, result.Stats)
	})

	t.Run("maps cached prompt tokens to cache reads", func(t *testing.T) {
		// given
		resp := ollamaChatResponse{
			PromptEvalCount:       10,
			PromptEvalCachedCount: 6,
			EvalCount:             5,
		}
		expected := Stats{PromptTokens: 10, OutputTokens: 5, TotalTokens: 15, CacheReadTokens: 6}
		// when
		result := fromOllamaToAssistantMessage(resp)
		// then
		assert.Equal(t, expected, result.Stats)
	})

	t.Run("maps the done reason", func(t *testing.T) {
		// given
		resp := ollamaChatResponse{Message: ollamaResponseMessage{Content: "x"}, DoneReason: "length"}
		// when
		result := fromOllamaToAssistantMessage(resp)
		// then
		assert.Equal(t, "length", result.StopReason)
	})

	t.Run("maps tool calls with object arguments and gives them an id", func(t *testing.T) {
		// given
		resp := ollamaChatResponse{Message: ollamaResponseMessage{ToolCalls: []ollamaToolCall{{
			Function: ollamaToolCallFunction{Name: "get_weather", Arguments: map[string]any{"city": "Tokyo"}},
		}}}}
		// when
		result := fromOllamaToAssistantMessage(resp)
		// then
		require.Len(t, result.ToolCalls, 1)
		assert.NotEmpty(t, result.ToolCalls[0].ID)
		assert.Equal(t, "get_weather", result.ToolCalls[0].Name)
		assert.Equal(t, map[string]any{"city": "Tokyo"}, result.ToolCalls[0].Arguments)
	})

	t.Run("gives each tool call its own id", func(t *testing.T) {
		// given
		resp := ollamaChatResponse{Message: ollamaResponseMessage{ToolCalls: []ollamaToolCall{
			{Function: ollamaToolCallFunction{Name: "read_file", Arguments: map[string]any{"path": "go.mod"}}},
			{Function: ollamaToolCallFunction{Name: "read_file", Arguments: map[string]any{"path": "README.md"}}},
		}}}
		// when
		result := fromOllamaToAssistantMessage(resp)
		// then
		require.Len(t, result.ToolCalls, 2)
		assert.NotEmpty(t, result.ToolCalls[0].ID)
		assert.NotEmpty(t, result.ToolCalls[1].ID)
		assert.NotEqual(t, result.ToolCalls[0].ID, result.ToolCalls[1].ID)
	})
}

func TestFromOllamaToModelInfo(t *testing.T) {
	t.Run("reads the architecture-prefixed context length", func(t *testing.T) {
		// given
		resp := ollamaShowResponse{ModelInfo: map[string]any{
			"general.architecture": "llama",
			"llama.context_length": float64(8192),
		}}
		// when
		result, err := fromOllamaToModelInfo(resp, "llama3.2")
		// then
		require.NoError(t, err)
		assert.Equal(t, &ModelInfo{Provider: ProviderOllama, Name: "llama3.2", ContextSize: 8192, Capabilities: Capabilities{Efforts: []Effort{EffortOff}}}, result)
	})

	t.Run("reports the window Ollama serves the model with", func(t *testing.T) {
		tests := []struct {
			name     string
			serving  string
			expected int
		}{
			{name: "smaller than the model's maximum", serving: `,"serving_context_length":4096`, expected: 4096},
			{name: "not reported", serving: ``, expected: 131072},
			{name: "above the model's maximum", serving: `,"serving_context_length":262144`, expected: 131072},
		}

		for _, tc := range tests {
			t.Run(tc.name, func(t *testing.T) {
				// given
				body := `{"model_info":{"general.architecture":"phi3","phi3.context_length":131072,"phi3.rope.scaling.original_context_length":4096}` + tc.serving + `}`

				var resp ollamaShowResponse
				require.NoError(t, json.Unmarshal([]byte(body), &resp))
				// when
				result, err := fromOllamaToModelInfo(resp, "phi4-mini:3.8B-4k")
				// then
				require.NoError(t, err)
				assert.Equal(t, tc.expected, result.ContextSize)
			})
		}
	})

	t.Run("requires reasoning when the listed thinking values have no false", func(t *testing.T) {
		tests := []struct {
			name     string
			thinking string
			expected bool
		}{
			{name: "only named levels", thinking: `{"values":["low","medium","high"],"default":"medium"}`, expected: true},
			{name: "only true", thinking: `{"values":[true],"default":true}`, expected: true},
			{name: "on and off", thinking: `{"values":[true,false],"default":true}`, expected: false},
			{name: "no thinking support", thinking: `{"values":[false],"default":false}`, expected: false},
			{name: "not reported", thinking: `null`, expected: false},
		}

		for _, tc := range tests {
			t.Run(tc.name, func(t *testing.T) {
				// given
				body := `{"model_info":{"general.architecture":"gptoss","gptoss.context_length":131072},"thinking":` + tc.thinking + `}`

				var resp ollamaShowResponse
				require.NoError(t, json.Unmarshal([]byte(body), &resp))
				// when
				result, err := fromOllamaToModelInfo(resp, "gpt-oss")
				// then
				require.NoError(t, err)
				assert.Equal(t, tc.expected, !slices.Contains(result.Capabilities.Efforts, EffortOff))
			})
		}
	})

	t.Run("maps the tools, thinking and vision capabilities", func(t *testing.T) {
		// given
		expected := Capabilities{Tools: true, Efforts: []Effort{EffortOff, EffortLow, EffortMedium, EffortMax}, Images: true}
		resp := ollamaShowResponse{
			ModelInfo: map[string]any{
				"general.architecture":  "qwen35",
				"qwen35.context_length": float64(262144),
			},
			Capabilities: []string{"completion", "vision", "tools", "thinking"},
		}
		// when
		result, err := fromOllamaToModelInfo(resp, "qwen3.5:9b")
		// then
		require.NoError(t, err)
		assert.Equal(t, expected, result.Capabilities)
	})

	t.Run("does not report images for a model that only generates them", func(t *testing.T) {
		// given
		resp := ollamaShowResponse{
			ModelInfo: map[string]any{
				"general.architecture": "flux",
				"flux.context_length":  float64(512),
			},
			Capabilities: []string{"image"},
		}
		// when
		result, err := fromOllamaToModelInfo(resp, "flux")
		// then
		require.NoError(t, err)
		assert.False(t, result.Capabilities.Images)
	})

	t.Run("returns an error when the context length key is absent", func(t *testing.T) {
		// given
		resp := ollamaShowResponse{ModelInfo: map[string]any{"general.architecture": "llama"}}
		// when
		_, err := fromOllamaToModelInfo(resp, "llama3.2")
		// then
		assert.ErrorIs(t, err, ErrMissingContextLength)
	})

	t.Run("returns an error when the architecture key is absent", func(t *testing.T) {
		// given
		resp := ollamaShowResponse{ModelInfo: map[string]any{}}
		// when
		_, err := fromOllamaToModelInfo(resp, "llama3.2")
		// then
		assert.ErrorIs(t, err, ErrMissingContextLength)
	})

	t.Run("returns an error when the context length is zero", func(t *testing.T) {
		// given
		resp := ollamaShowResponse{ModelInfo: map[string]any{
			"general.architecture": "llama",
			"llama.context_length": float64(0),
		}}
		// when
		_, err := fromOllamaToModelInfo(resp, "llama3.2")
		// then
		assert.ErrorIs(t, err, ErrMissingContextLength)
	})
}
