package llm

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestToAnthropicSystemBlocks(t *testing.T) {
	t.Run("returns nil when there are no system messages", func(t *testing.T) {
		// given
		messages := []Message{UserMessage{Content: "Hi"}}
		// when
		result := toAnthropicSystemBlocks(messages)
		// then
		assert.Nil(t, result)
	})

	t.Run("wraps the system prompt in a cached text block", func(t *testing.T) {
		// given
		messages := []Message{SystemMessage{Content: "Be brief"}}
		// when
		result := toAnthropicSystemBlocks(messages)
		// then
		expected := []anthropicSystemBlock{{
			Type:         "text",
			Text:         "Be brief",
			CacheControl: &anthropicCacheControl{Type: "ephemeral"},
		}}
		assert.Equal(t, expected, result)
	})

	t.Run("joins multiple system messages with a blank line", func(t *testing.T) {
		// given
		messages := []Message{SystemMessage{Content: "Be brief"}, UserMessage{Content: "Hi"}, SystemMessage{Content: "Be kind"}}
		// when
		result := toAnthropicSystemBlocks(messages)
		// then
		require.Len(t, result, 1)
		assert.Equal(t, "Be brief\n\nBe kind", result[0].Text)
	})
}

func TestToAnthropicMessages(t *testing.T) {
	t.Run("skips system messages", func(t *testing.T) {
		// given
		messages := []Message{SystemMessage{Content: "Be brief"}, UserMessage{Content: "Hi"}}
		// when
		result := toAnthropicMessages(messages)
		// then
		expected := []anthropicMessage{{Role: "user", Content: []anthropicContentBlock{{Type: "text", Text: "Hi"}}}}
		assert.Equal(t, expected, result)
	})

	t.Run("maps an assistant message with content and tool calls", func(t *testing.T) {
		// given
		messages := []Message{AssistantMessage{
			Content:   "Looking it up",
			ToolCalls: []ToolCall{{ID: "toolu_1", Name: "get_weather", Arguments: map[string]any{"city": "Lisbon"}}},
		}}
		// when
		result := toAnthropicMessages(messages)
		// then
		expected := []anthropicMessage{{Role: "assistant", Content: []anthropicContentBlock{
			{Type: "text", Text: "Looking it up"},
			{Type: "tool_use", ID: "toolu_1", Name: "get_weather", Input: map[string]any{"city": "Lisbon"}},
		}}}
		assert.Equal(t, expected, result)
	})

	t.Run("replays the raw content blocks when present", func(t *testing.T) {
		// given
		raw := []anthropicContentBlock{
			{Type: "tool_use", ID: "toolu_1", Name: "get_weather", Input: map[string]any{"city": "Lisbon"}},
			{Type: "text", Text: "Looking it up"},
		}
		messages := []Message{AssistantMessage{
			Content:   "Looking it up",
			ToolCalls: []ToolCall{{ID: "toolu_1", Name: "get_weather", Arguments: map[string]any{"city": "Lisbon"}}},
			raw:       raw,
		}}
		// when
		result := toAnthropicMessages(messages)
		// then
		expected := []anthropicMessage{{Role: "assistant", Content: raw}}
		assert.Equal(t, expected, result)
	})

	t.Run("omits the text block when the assistant content is empty", func(t *testing.T) {
		// given
		messages := []Message{AssistantMessage{ToolCalls: []ToolCall{{ID: "toolu_1", Name: "ping"}}}}
		// when
		result := toAnthropicMessages(messages)
		// then
		expected := []anthropicMessage{{Role: "assistant", Content: []anthropicContentBlock{
			{Type: "tool_use", ID: "toolu_1", Name: "ping", Input: map[string]any{}},
		}}}
		assert.Equal(t, expected, result)
	})

	emptyReplies := []struct {
		name  string
		reply AssistantMessage
	}{
		{name: "leaves out an empty reply from the API", reply: AssistantMessage{raw: []anthropicContentBlock(nil)}},
		{name: "leaves out an empty reply without raw blocks", reply: AssistantMessage{}},
	}

	for _, tc := range emptyReplies {
		t.Run(tc.name, func(t *testing.T) {
			// given
			messages := []Message{UserMessage{Content: "Hi"}, tc.reply, UserMessage{Content: "Are you there?"}}
			// when
			result := toAnthropicMessages(messages)
			// then
			expected := []anthropicMessage{{Role: "user", Content: []anthropicContentBlock{
				{Type: "text", Text: "Hi"},
				{Type: "text", Text: "Are you there?"},
			}}}
			assert.Equal(t, expected, result)
		})
	}

	t.Run("maps a tool message onto a tool_result block in a user message", func(t *testing.T) {
		// given
		messages := []Message{ToolMessage{ToolCallID: "toolu_1", Content: "sunny"}}
		// when
		result := toAnthropicMessages(messages)
		// then
		expected := []anthropicMessage{{Role: "user", Content: []anthropicContentBlock{
			{Type: "tool_result", ToolUseID: "toolu_1", Content: "sunny"},
		}}}
		assert.Equal(t, expected, result)
	})

	t.Run("merges consecutive tool results into a single user message", func(t *testing.T) {
		// given
		messages := []Message{
			ToolMessage{ToolCallID: "toolu_1", Content: "sunny"},
			ToolMessage{ToolCallID: "toolu_2", Content: "warm"},
		}
		// when
		result := toAnthropicMessages(messages)
		// then
		expected := []anthropicMessage{{Role: "user", Content: []anthropicContentBlock{
			{Type: "tool_result", ToolUseID: "toolu_1", Content: "sunny"},
			{Type: "tool_result", ToolUseID: "toolu_2", Content: "warm"},
		}}}
		assert.Equal(t, expected, result)
	})

	t.Run("keeps alternating turns as separate messages", func(t *testing.T) {
		// given
		messages := []Message{
			UserMessage{Content: "Hi"},
			AssistantMessage{Content: "Hello"},
			UserMessage{Content: "Bye"},
		}
		// when
		result := toAnthropicMessages(messages)
		// then
		require.Len(t, result, 3)
		assert.Equal(t, "user", result[0].Role)
		assert.Equal(t, "assistant", result[1].Role)
		assert.Equal(t, "user", result[2].Role)
	})

	t.Run("maps pointer messages like their value forms", func(t *testing.T) {
		// given
		messages := []Message{
			&SystemMessage{Content: "Be brief"},
			&UserMessage{Content: "Hi"},
			&AssistantMessage{Content: "Hello"},
			&ToolMessage{ToolCallID: "toolu_1", Content: "sunny"},
		}
		// when
		system := toAnthropicSystemBlocks(messages)
		result := toAnthropicMessages(messages)
		// then
		require.Len(t, system, 1)
		assert.Equal(t, "Be brief", system[0].Text)
		expected := []anthropicMessage{
			{Role: "user", Content: []anthropicContentBlock{{Type: "text", Text: "Hi"}}},
			{Role: "assistant", Content: []anthropicContentBlock{{Type: "text", Text: "Hello"}}},
			{Role: "user", Content: []anthropicContentBlock{{Type: "tool_result", ToolUseID: "toolu_1", Content: "sunny"}}},
		}
		assert.Equal(t, expected, result)
	})

	t.Run("empty input yields no messages", func(t *testing.T) {
		// when
		result := toAnthropicMessages(nil)
		// then
		assert.Empty(t, result)
	})

	t.Run("sends a tool call without arguments as an empty JSON object", func(t *testing.T) {
		// given
		messages := []Message{AssistantMessage{ToolCalls: []ToolCall{{ID: "toolu_1", Name: "ping"}}}}
		// when
		result, err := json.Marshal(toAnthropicMessages(messages))
		// then
		require.NoError(t, err)
		assert.Contains(t, string(result), `"input":{}`)
	})

	t.Run("replays a redacted thinking block with its data intact", func(t *testing.T) {
		// given
		resp := anthropicChatResponse{Content: []anthropicContentBlock{
			{Type: "redacted_thinking", Data: "opaque"},
			{Type: "text", Text: "Hello"},
		}}
		messages := []Message{*fromAnthropicToAssistantMessage(resp)}
		// when
		result, err := json.Marshal(toAnthropicMessages(messages))
		// then
		require.NoError(t, err)
		assert.Contains(t, string(result), `"data":"opaque"`)
	})
}

func TestToAnthropicOutputConfig(t *testing.T) {
	tests := []struct {
		name     string
		input    Effort
		expected *anthropicOutputConfig
	}{
		{
			name:     "off asks for the lowest effort",
			input:    EffortOff,
			expected: &anthropicOutputConfig{Effort: "low"},
		},
		{
			name:     "low asks for low effort",
			input:    EffortLow,
			expected: &anthropicOutputConfig{Effort: "low"},
		},
		{
			name:     "medium asks for medium effort",
			input:    EffortMedium,
			expected: &anthropicOutputConfig{Effort: "medium"},
		},
		{
			name:     "max asks for max effort",
			input:    EffortMax,
			expected: &anthropicOutputConfig{Effort: "max"},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			// when
			result := toAnthropicOutputConfig(tc.input)
			// then
			assert.Equal(t, tc.expected, result)
		})
	}
}

func TestToAnthropicTools(t *testing.T) {
	t.Run("nil tools yields nil", func(t *testing.T) {
		// when
		result := toAnthropicTools(nil)
		// then
		assert.Nil(t, result)
	})

	t.Run("empty tools yields nil", func(t *testing.T) {
		// when
		result := toAnthropicTools([]Tool{})
		// then
		assert.Nil(t, result)
	})

	t.Run("maps a tool onto an Anthropic tool definition", func(t *testing.T) {
		// given
		schema := map[string]any{"type": "object"}
		tools := []Tool{{Name: "get_weather", Description: "Get the weather", Schema: schema}}
		// when
		result := toAnthropicTools(tools)
		// then
		expected := []anthropicTool{{
			Name:         "get_weather",
			Description:  "Get the weather",
			InputSchema:  schema,
			CacheControl: &anthropicCacheControl{Type: "ephemeral"},
		}}
		assert.Equal(t, expected, result)
	})

	t.Run("maps every tool in order", func(t *testing.T) {
		// given
		tools := []Tool{{Name: "a"}, {Name: "b"}}
		// when
		result := toAnthropicTools(tools)
		// then
		require.Len(t, result, 2)
		assert.Equal(t, "a", result[0].Name)
		assert.Equal(t, "b", result[1].Name)
	})

	t.Run("marks only the last tool as the cache breakpoint", func(t *testing.T) {
		// given
		tools := []Tool{{Name: "a"}, {Name: "b"}}
		// when
		result := toAnthropicTools(tools)
		// then
		require.Len(t, result, 2)
		assert.Nil(t, result[0].CacheControl)
		assert.Equal(t, &anthropicCacheControl{Type: "ephemeral"}, result[1].CacheControl)
	})
}

func TestFromAnthropicToAssistantMessage(t *testing.T) {
	t.Run("concatenates text blocks and maps usage stats", func(t *testing.T) {
		// given
		resp := anthropicChatResponse{
			Content: []anthropicContentBlock{{Type: "text", Text: "Hello "}, {Type: "text", Text: "there"}},
			Usage:   anthropicUsage{InputTokens: 10, OutputTokens: 5},
		}
		// when
		result := fromAnthropicToAssistantMessage(resp)
		// then
		assert.Equal(t, "Hello there", result.Content)
		assert.Equal(t, Stats{PromptTokens: 10, OutputTokens: 5, TotalTokens: 15}, result.Stats)
	})

	t.Run("maps tool_use blocks onto tool calls", func(t *testing.T) {
		// given
		resp := anthropicChatResponse{Content: []anthropicContentBlock{
			{Type: "tool_use", ID: "toolu_1", Name: "get_weather", Input: map[string]any{"city": "Lisbon"}},
		}}
		// when
		result := fromAnthropicToAssistantMessage(resp)
		// then
		expected := ToolCall{ID: "toolu_1", Name: "get_weather", Arguments: map[string]any{"city": "Lisbon"}}
		require.Len(t, result.ToolCalls, 1)
		assert.Equal(t, expected, result.ToolCalls[0])
	})

	t.Run("leaves tool calls empty when the response has none", func(t *testing.T) {
		// given
		resp := anthropicChatResponse{Content: []anthropicContentBlock{{Type: "text", Text: "ok"}}}
		// when
		result := fromAnthropicToAssistantMessage(resp)
		// then
		assert.Empty(t, result.ToolCalls)
	})

	t.Run("maps the stop reason", func(t *testing.T) {
		// given
		resp := anthropicChatResponse{StopReason: "max_tokens"}
		// when
		result := fromAnthropicToAssistantMessage(resp)
		// then
		assert.Equal(t, "max_tokens", result.StopReason)
	})

	t.Run("includes cache tokens in the prompt and total counts", func(t *testing.T) {
		// given
		resp := anthropicChatResponse{Usage: anthropicUsage{
			InputTokens:              10,
			CacheCreationInputTokens: 3,
			CacheReadInputTokens:     7,
			OutputTokens:             5,
		}}
		// when
		result := fromAnthropicToAssistantMessage(resp)
		// then
		expected := Stats{PromptTokens: 20, OutputTokens: 5, TotalTokens: 25, CacheWriteTokens: 3, CacheReadTokens: 7}
		assert.Equal(t, expected, result.Stats)
	})

	t.Run("preserves the raw content blocks for replay", func(t *testing.T) {
		// given
		resp := anthropicChatResponse{Content: []anthropicContentBlock{{Type: "text", Text: "ok"}}}
		// when
		result := fromAnthropicToAssistantMessage(resp)
		// then
		assert.Equal(t, resp.Content, result.raw)
	})
}

func TestFromAnthropicToModelInfo(t *testing.T) {
	t.Run("maps the requested id as the name and the context size", func(t *testing.T) {
		// given
		model := anthropicModel{MaxInputTokens: 1000000}
		// when
		result, err := fromAnthropicToModelInfo(model, "claude-opus-4-8")
		// then
		require.NoError(t, err)
		assert.Equal(t, "claude-opus-4-8", result.Name)
		assert.Equal(t, 1000000, result.ContextSize)
	})

	t.Run("reports image input as images", func(t *testing.T) {
		// given
		expected := &ModelInfo{
			Provider:     ProviderAnthropic,
			Name:         "claude-opus-4-8",
			ContextSize:  1000000,
			Capabilities: Capabilities{Tools: true, Efforts: []Effort{EffortLow, EffortMedium, EffortMax}, Images: true},
		}
		model := anthropicModel{
			MaxInputTokens: 1000000,
			Capabilities: anthropicModelCapabilities{
				ImageInput: anthropicSupport{Supported: true},
			},
		}
		// when
		result, err := fromAnthropicToModelInfo(model, "claude-opus-4-8")
		// then
		require.NoError(t, err)
		assert.Equal(t, expected, result)
	})

	t.Run("reports only tools and the required reasoning when image input is not supported", func(t *testing.T) {
		// given
		expected := Capabilities{Tools: true, Efforts: []Effort{EffortLow, EffortMedium, EffortMax}}
		model := anthropicModel{MaxInputTokens: 1000000}
		// when
		result, err := fromAnthropicToModelInfo(model, "claude-opus-4-8")
		// then
		require.NoError(t, err)
		assert.Equal(t, expected, result.Capabilities)
	})

	t.Run("returns ErrMissingContextLength when no context size is reported", func(t *testing.T) {
		// given
		model := anthropicModel{}
		// when
		result, err := fromAnthropicToModelInfo(model, "claude-opus-4-8")
		// then
		assert.Nil(t, result)
		assert.ErrorIs(t, err, ErrMissingContextLength)
	})
}
