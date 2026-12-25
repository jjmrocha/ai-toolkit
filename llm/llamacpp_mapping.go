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
		arguments := call.Arguments
		if arguments == nil {
			arguments = map[string]any{}
		}

		args, err := json.Marshal(arguments)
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

func toLlamaCppReasoningEffort(e Effort, templateLevels []string) string {
	if e == EffortOff {
		return llamaCppEffortNone
	}

	levels := llamaCppReasoningLevels(templateLevels)
	switch {
	case len(levels) == 0:
		return ""
	case e == EffortLow:
		return levels[0]
	case e == EffortMedium:
		return levels[(len(levels)-1)/2]
	default:
		return levels[len(levels)-1]
	}
}

func toLlamaCppEfforts(templateLevels []string, hasSwitch bool) []Effort {
	if len(templateLevels) == 0 && !hasSwitch {
		return []Effort{EffortOff}
	}

	var efforts []Effort
	if hasSwitch || slices.Contains(templateLevels, llamaCppEffortNone) {
		efforts = append(efforts, EffortOff)
	}

	switch len(llamaCppReasoningLevels(templateLevels)) {
	case 0, 1:
		return append(efforts, EffortMax)
	case 2:
		return append(efforts, EffortLow, EffortMax)
	default:
		return append(efforts, EffortLow, EffortMedium, EffortMax)
	}
}

func llamaCppReasoningLevels(templateLevels []string) []string {
	return fn.Filter(templateLevels, func(level string) bool {
		return level != llamaCppEffortNone
	})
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

	hasSwitch := strings.Contains(resp.ChatTemplate, llamaCppReasoningSwitch)

	return &ModelInfo{
		Provider:    ProviderLlamaCpp,
		Name:        model,
		ContextSize: contextSize,
		Capabilities: Capabilities{
			Tools:   resp.ChatTemplateCaps.SupportsTools,
			Efforts: toLlamaCppEfforts(resp.ChatTemplateCaps.ReasoningEffortLevels, hasSwitch),
			Images:  resp.Modalities.Vision,
		},
	}, nil
}
