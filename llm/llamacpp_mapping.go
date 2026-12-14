package llm

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"github.com/jjmrocha/go-algo/fn"
)

const (
	llamaCppTypeFunction = "function"

	llamaCppEffortNone      = "none"
	llamaCppReasoningSwitch = "enable_thinking"
)

func toLlamaCppMessages(messages []Message) ([]llamaCppMessage, error) {
	convertedMessages := make([]llamaCppMessage, 0, len(messages))

	for _, m := range messages {
		switch m.Role() {
		case SystemRole:
			msg := messageValue[SystemMessage](m)
			llamaCppMsg := llamaCppMessage{
				Role:    string(SystemRole),
				Content: msg.Content,
			}
			convertedMessages = append(convertedMessages, llamaCppMsg)
		case UserRole:
			msg := messageValue[UserMessage](m)
			llamaCppMsg := llamaCppMessage{
				Role:    string(UserRole),
				Content: msg.Content,
			}
			convertedMessages = append(convertedMessages, llamaCppMsg)
		case AssistantRole:
			msg := messageValue[AssistantMessage](m)
			toolCalls, err := toLlamaCppToolCalls(msg.ToolCalls)
			if err != nil {
				return nil, err
			}

			llamaCppMsg := llamaCppMessage{
				Role:      string(AssistantRole),
				Content:   msg.Content,
				ToolCalls: toolCalls,
			}
			convertedMessages = append(convertedMessages, llamaCppMsg)
		case ToolRole:
			msg := messageValue[ToolMessage](m)
			llamaCppMsg := llamaCppMessage{
				Role:       string(ToolRole),
				Content:    msg.Content,
				ToolCallID: msg.ToolCallID,
			}
			convertedMessages = append(convertedMessages, llamaCppMsg)
		}
	}

	return convertedMessages, nil
}

func toLlamaCppToolCalls(calls []ToolCall) ([]llamaCppToolCall, error) {
	var toolCalls []llamaCppToolCall

	for _, call := range calls {
		args, err := json.Marshal(call.Arguments)
		if err != nil {
			return nil, fmt.Errorf("llamacpp: encoding tool call arguments: %w", err)
		}

		toolCall := llamaCppToolCall{
			ID:   call.ID,
			Type: llamaCppTypeFunction,
			Function: llamaCppToolCallFunction{
				Name:      call.Name,
				Arguments: string(args),
			},
		}
		toolCalls = append(toolCalls, toolCall)
	}

	return toolCalls, nil
}

func toLlamaCppTools(tools []Tool) []llamaCppTool {
	if len(tools) == 0 {
		return nil
	}

	return fn.Map(tools, func(t Tool) llamaCppTool {
		return llamaCppTool{
			Type: llamaCppTypeFunction,
			Function: llamaCppToolFunction{
				Name:        t.Name,
				Description: t.Description,
				Parameters:  t.Schema,
			},
		}
	})
}

func toLlamaCppReasoningEffort(e Effort) string {
	if e == EffortOff {
		return llamaCppEffortNone
	}

	return e.reasoningLevel()
}

func fromLlamaCppToAssistantMessage(stream *llamaCppStream) (*AssistantMessage, error) {
	result := AssistantMessage{
		Content:    stream.content.String(),
		StopReason: stream.finishReason,
		Stats: Stats{
			PromptTokens:    stream.usage.PromptTokens,
			OutputTokens:    stream.usage.CompletionTokens,
			TotalTokens:     stream.usage.TotalTokens,
			CacheReadTokens: stream.usage.PromptTokensDetails.CachedTokens,
		},
	}

	for _, call := range stream.toolCalls {
		var args map[string]any

		if call.Function.Arguments != "" {
			byteArgs := []byte(call.Function.Arguments)
			if err := json.Unmarshal(byteArgs, &args); err != nil {
				return nil, fmt.Errorf("llamacpp: decoding tool call arguments: %w", err)
			}
		}

		call := ToolCall{
			ID:        call.ID,
			Name:      call.Function.Name,
			Arguments: args,
		}
		result.ToolCalls = append(result.ToolCalls, call)
	}

	return &result, nil
}

func fromLlamaCppToModelInfo(resp llamaCppPropsResponse, model string) (*ModelInfo, error) {
	contextSize := resp.DefaultGenerationSettings.ContextSize
	if contextSize == 0 {
		return nil, fmt.Errorf("llamacpp: %w: %q", ErrMissingContextLength, model)
	}

	levels := resp.ChatTemplateCaps.ReasoningEffortLevels
	hasLevels := len(levels) > 0
	hasSwitch := strings.Contains(resp.ChatTemplate, llamaCppReasoningSwitch)

	return &ModelInfo{
		Provider:    ProviderLlamaCpp,
		Name:        model,
		ContextSize: contextSize,
		Capabilities: Capabilities{
			Tools:             resp.ChatTemplateCaps.SupportsTools,
			Reasoning:         hasLevels || hasSwitch,
			ReasoningRequired: hasLevels && !hasSwitch && !slices.Contains(levels, llamaCppEffortNone),
			Images:            resp.Modalities.Vision,
		},
	}, nil
}
